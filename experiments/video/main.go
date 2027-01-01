// Command video compares the size, the quality and the cost of H.264 and AV1. It needs
// Docker: the encoders are those of the worker, and VMAF comes from another build of FFmpeg.
//
//	scripts/fetch.sh CLIPS
//	go run . CLIPS
package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	// Built from "apk add ffmpeg" on the image of the worker.
	encoderImage = "lumen-video-probe"
	vmafImage    = "mwader/static-ffmpeg:8.0.1"
	// The worker has four processors on the server.
	cpus = "0-3"
	// VMAF runs on the other processors, so it does not change the times.
	vmafCPUs = "4-9"
)

type codec struct {
	name string
	args []string
	crfs []int
}

func x264(preset string, crfs ...int) codec {
	return codec{"H.264 " + preset, []string{"-c:v", "libx264", "-preset", preset, "-profile:v", "high", "-sc_threshold", "0"}, crfs}
}

func av1(preset int, crfs ...int) codec {
	return codec{fmt.Sprintf("AV1 preset %d", preset), []string{"-c:v", "libsvtav1", "-preset", strconv.Itoa(preset), "-svtav1-params", "lp=4"}, crfs}
}

// The first codec is the one that the platform has now.
var codecs = []codec{
	x264("veryfast", 23),
	x264("medium", 23, 27),
	av1(6, 36, 44, 54),
	av1(8, 36, 44, 54),
	av1(10, 36, 44, 54),
}

var (
	clips     = []string{"talk", "sport", "cartoon", "dark", "text"}
	qualities = []int{1080, 720}
	limits    = map[int]int{1080: 5000, 720: 2800} // kbit/s, as in backend/internal/media
)

type result struct {
	clip    string
	quality int
	codec   string
	crf     int
	kbps    float64
	vmaf    float64
	speed   float64 // seconds of work for a second of video
	memory  float64 // MiB
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: video CLIPS")
		os.Exit(2)
	}
	if err := probe(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "video:", err)
		os.Exit(1)
	}
}

func probe(folder string) error {
	folder, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	var (
		results []result
		failed  error
		mu      sync.Mutex
		scoring sync.WaitGroup
	)
	slots := make(chan struct{}, 2)
	for _, clip := range clips {
		for _, quality := range qualities {
			if clip == "talk" && quality == 1080 {
				continue // the source is 720p
			}
			for _, c := range codecs {
				for _, crf := range c.crfs {
					r := result{clip: clip, quality: quality, codec: c.name, crf: crf}
					file, err := encode(folder, c, &r)
					if err != nil {
						return err
					}
					scoring.Go(func() {
						slots <- struct{}{}
						defer func() { <-slots }()
						err := score(folder, file, &r)
						mu.Lock()
						defer mu.Unlock()
						results, failed = append(results, r), errors.Join(failed, err)
					})
				}
			}
			fmt.Fprintln(os.Stderr, clip, quality)
		}
	}
	scoring.Wait()
	if failed != nil {
		return failed
	}
	print(results)
	return nil
}

func scale(quality int) string {
	return fmt.Sprintf("scale=-2:%d:flags=bicubic,format=yuv420p", quality)
}

var bench = regexp.MustCompile(`rtime=([0-9.]+)s[\s\S]*maxrss=([0-9]+)Ki?B`)

func encode(folder string, c codec, r *result) (string, error) {
	file := fmt.Sprintf("%s-%d-%s-%d.mp4", r.clip, r.quality, strings.ReplaceAll(c.name, " ", "-"), r.crf)
	limit := limits[r.quality]
	args := []string{"run", "--rm", "--cpuset-cpus", cpus, "-v", folder + ":/clips", "-u", strconv.Itoa(os.Getuid()), encoderImage,
		"ffmpeg", "-hide_banner", "-nostdin", "-y", "-benchmark", "-i", "/clips/" + r.clip + ".mkv", "-vf", scale(r.quality), "-an"}
	args = append(args, c.args...)
	args = append(args, "-crf", strconv.Itoa(r.crf), "-maxrate", fmt.Sprintf("%dk", limit), "-bufsize", fmt.Sprintf("%dk", 2*limit),
		"-force_key_frames", "expr:gte(t,n_forced*4)", "/clips/"+file)
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("encode %s: %w: %s", file, err, out)
	}
	found := bench.FindSubmatch(out)
	if found == nil {
		return "", fmt.Errorf("encode %s: no benchmark in %s", file, out)
	}
	seconds, _ := strconv.ParseFloat(string(found[1]), 64)
	kib, _ := strconv.ParseFloat(string(found[2]), 64)
	info, err := os.Stat(filepath.Join(folder, file))
	if err != nil {
		return "", err
	}
	const length = 8
	r.speed, r.memory, r.kbps = seconds/length, kib/1024, float64(info.Size())*8/1000/length
	return file, nil
}

// The containers round the times differently, and by the time VMAF would compare a picture
// with its neighbour.
const byNumber = "settb=1/1000,setpts=N"

var vmafScore = regexp.MustCompile(`VMAF score: ([0-9.]+)`)

func score(folder, file string, r *result) error {
	out, err := exec.Command("docker", "run", "--rm", "--cpuset-cpus", vmafCPUs, "-v", folder+":/clips:ro", vmafImage,
		"-hide_banner", "-nostdin", "-i", "/clips/"+file, "-i", "/clips/"+r.clip+".mkv",
		"-filter_complex", "[0:v]"+byNumber+"[coded];[1:v]"+scale(r.quality)+","+byNumber+"[whole];[coded][whole]libvmaf=n_threads=3", "-f", "null", "-").CombinedOutput()
	if err != nil {
		return fmt.Errorf("score %s: %w: %s", file, err, out)
	}
	found := vmafScore.FindSubmatch(out)
	if found == nil {
		return fmt.Errorf("score %s: no result in %s", file, out)
	}
	r.vmaf, err = strconv.ParseFloat(string(found[1]), 64)
	return err
}

// sameQuality is the bitrate that gives the wanted VMAF, between two measured points. The
// bitrate grows as an exponent, so the line goes through its logarithm.
func sameQuality(points []result, vmaf float64) (kbps float64, isInside bool) {
	points = slices.Clone(points)
	slices.SortFunc(points, func(a, b result) int { return cmp.Compare(a.vmaf, b.vmaf) })
	if len(points) < 2 {
		return points[0].kbps, false
	}
	i := 1
	for i < len(points)-1 && points[i].vmaf < vmaf {
		i++
	}
	a, b := points[i-1], points[i]
	share := (vmaf - a.vmaf) / (b.vmaf - a.vmaf)
	return math.Exp(math.Log(a.kbps) + share*(math.Log(b.kbps)-math.Log(a.kbps))), share >= 0 && share <= 1
}

func print(results []result) {
	slices.SortFunc(results, func(a, b result) int {
		return cmp.Or(cmp.Compare(a.clip, b.clip), cmp.Compare(b.quality, a.quality), cmp.Compare(a.codec, b.codec), cmp.Compare(a.crf, b.crf))
	})
	fmt.Println("clip\tquality\tcodec\tcrf\tkbps\tvmaf\ts/s\tMiB")
	for _, r := range results {
		fmt.Printf("%s\t%d\t%s\t%d\t%.0f\t%.1f\t%.2f\t%.0f\n", r.clip, r.quality, r.codec, r.crf, r.kbps, r.vmaf, r.speed, r.memory)
	}
	fmt.Println("\nSize at the VMAF of H.264 veryfast. A star marks a value outside of the measured points.")
	for _, quality := range qualities {
		for _, c := range codecs[1:] {
			fmt.Printf("%dp\t%s", quality, c.name)
			sum, n := 0.0, 0
			for _, clip := range clips {
				pick := func(codec string) []result {
					return slices.DeleteFunc(slices.Clone(results), func(r result) bool {
						return r.clip != clip || r.quality != quality || r.codec != codec
					})
				}
				base := pick(codecs[0].name)
				if len(base) == 0 {
					fmt.Print("\t-")
					continue
				}
				kbps, isInside := sameQuality(pick(c.name), base[0].vmaf)
				change := 100 * (kbps/base[0].kbps - 1)
				sum, n = sum+change, n+1
				fmt.Printf("\t%+.0f%%", change)
				if !isInside {
					fmt.Print("*")
				}
			}
			fmt.Printf("\t%+.0f%%\n", sum/float64(n))
		}
	}
}
