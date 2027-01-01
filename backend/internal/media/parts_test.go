package media

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// numbered is a video whose brightness tells the number of the picture, modulo 50.
func numbered(rate string, seconds int, filter string) []string {
	return []string{"-f", "lavfi", "-i", fmt.Sprintf("color=black:size=128x72:rate=%s:duration=%d,format=yuv420p,geq=lum='20+4*mod(N,50)':cb=128:cr=128%s", rate, seconds, filter),
		"-preset", "ultrafast", "-crf", "5", "-g", "170", "-fps_mode", "passthrough"}
}

// numbers reads them back.
func numbers(t *testing.T, path string) []int {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:v:0", "-vf", "scale=1:1", "-fps_mode", "passthrough", "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	found := make([]int, len(out))
	for i, light := range out {
		// The conversion to gray stretches 16-235 to 0-255.
		found[i] = int(math.Round((float64(light)*219/255 + 16 - 20) / 4))
	}
	return found
}

func TestPartsJoinWithoutJumps(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	for _, tc := range []struct {
		rate   string
		frames int
	}{{"25", 1125}, {"30000/1001", 1349}, {"12.5", 563}} {
		t.Run(tc.rate, func(t *testing.T) {
			t.Parallel()
			source := generate(t, "source.mp4", numbered(tc.rate, 45, "")...)
			info, err := Probe(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			if info.Parts() != 3 {
				t.Fatalf("parts = %d, want 3", info.Parts())
			}
			stream := convert(t, source, info).Streams[0]
			path := whole(t, stream)
			got := numbers(t, path)
			if len(got) != tc.frames {
				t.Errorf("pictures = %d, want %d", len(got), tc.frames)
			}
			for i, n := range got {
				if n != i%50 {
					t.Fatalf("picture %d has number %d, want %d", i, n, i%50)
				}
			}
			wantEvenSteps(t, path, info.Rate)
			if len(stream.Segments) != 12 {
				t.Errorf("segments = %d, want 12", len(stream.Segments))
			}
		})
	}
}

// wantEvenSteps checks that the pictures follow each other after the same time.
func wantEvenSteps(t *testing.T, path string, rate Rate) {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "frame=pts_time", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	last := math.NaN()
	for line := range strings.Lines(string(out)) {
		var at float64
		if _, err := fmt.Sscanf(line, "%f", &at); err != nil {
			t.Fatal(err)
		}
		if step := at - last; math.Abs(step-1/rate.float()) > 0.0002 {
			t.Errorf("a step of %.4f s at %.3f s", step, at)
		}
		last = at
	}
}

// A record of a screen has no new pictures while nothing changes, also where the parts meet.
func TestStillPictureAtTheBorder(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	source := generate(t, "source.mp4", numbered("25", 30, ",select='lt(n,10)+gte(n,700)'")...)
	info, err := Probe(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	// The average of such a file says little about its pictures.
	info.Rate = Rate{25, 1}
	got := numbers(t, whole(t, convert(t, source, info).Streams[0]))
	if len(got) != 750 {
		t.Fatalf("pictures = %d, want 750", len(got))
	}
	for i, n := range got {
		want := i % 50
		if i >= 10 && i < 700 {
			want = 9
		}
		if n != want {
			t.Fatalf("picture %d has number %d, want %d", i, n, want)
		}
	}
}

func TestSoundStaysWithThePicture(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	// A white picture and a tone in the 31st second, after the border of the parts.
	source := generate(t, "source.mp4",
		"-f", "lavfi", "-i", "color=black:size=128x72:rate=30:duration=45,drawbox=c=white:t=fill:enable='between(t,31,31.99)'",
		"-f", "lavfi", "-i", "sine=duration=45,volume='between(t,31,32)':eval=frame", "-preset", "ultrafast")
	info, err := Probe(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	for i, stream := range convert(t, source, info).Streams {
		path := whole(t, stream)
		light := decode(t, path, "-map", "0:v:0", "-vf", "scale=1:1,fps=100", "-pix_fmt", "gray", "-f", "rawvideo")
		loud := decode(t, path, "-map", "0:a:0", "-ac", "1", "-ar", "8000", "-f", "s16le")
		seen := float64(bytes.IndexFunc(light, func(r rune) bool { return r != 0 && r > 100 })) / 100
		heard := 0
		for heard < len(loud)/2 && math.Abs(float64(int16(binary.LittleEndian.Uint16(loud[2*heard:])))) < 500 { //nolint:gosec // samples have a sign
			heard++
		}
		if difference := float64(heard)/8000 - seen; math.Abs(difference) > 0.05 || math.Abs(seen-31) > 0.05 {
			t.Errorf("stream %d: the picture at %.3f s, the sound %.3f s later", i, seen, difference)
		}
	}
}

func decode(t *testing.T, path string, args ...string) []byte {
	t.Helper()
	out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error", "-i", path}, args...), "-")...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The parts after the end of the picture are empty, and the sound goes on.
func TestSoundLongerThanThePicture(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	source := generate(t, "source.mp4", append(picture("128x72", 2), sound(45)...)...)
	info, err := Probe(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	out := convert(t, source, info)
	if got := len(decode(t, whole(t, out.Streams[0]), "-map", "0:a:0", "-ac", "1", "-ar", "1000", "-f", "u8")); got < 44900 {
		t.Errorf("the sound has %d ms, want 45000", got)
	}
	if got := len(numbers(t, whole(t, out.Streams[0]))); got != 50 {
		t.Errorf("pictures = %d, want 50", got)
	}
}

// The command for old videos changes only the container.
func TestRepackKeepsPackets(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	hashes := func(path string) string {
		return string(decode(t, path, "-map", "0", "-f", "framemd5"))
	}
	for name, args := range map[string][]string{
		"sound":  append(append(picture("128x72", 9), sound(9)...), "-shortest"),
		"silent": picture("128x72", 9),
	} {
		old := generate(t, name+".ts", append(args, "-force_key_frames", "expr:gte(t,n_forced*4)", "-c:v", "libx264", "-c:a", "aac", "-f", "mpegts")...)
		stream, err := Repack(t.Context(), old, filepath.Join(t.TempDir(), "new"))
		if err != nil {
			t.Fatal(err)
		}
		if len(stream.Segments) != 3 || !strings.HasPrefix(stream.Codecs, "avc1.") || strings.Contains(stream.Codecs, "mp4a") != (name == "sound") {
			t.Errorf("%s: %d segments, %s", name, len(stream.Segments), stream.Codecs)
		}
		if before, after := contents(hashes(old)), contents(hashes(whole(t, stream))); before != after {
			t.Errorf("%s: the pictures or the sound have changed", name)
		}
		before, _ := os.Stat(old)
		after, _ := os.Stat(whole(t, stream))
		if after.Size() >= before.Size() {
			t.Errorf("%s: %d bytes, before %d", name, after.Size(), before.Size())
		}
	}
}

// contents leaves the hashes without the times, which may begin with another number.
func contents(list string) string {
	var hashes strings.Builder
	for line := range strings.Lines(list) {
		if !strings.HasPrefix(line, "#") {
			fields := strings.Split(line, ",")
			hashes.WriteString(fields[0] + fields[len(fields)-1])
		}
	}
	return hashes.String()
}

func TestFrameRate(t *testing.T) {
	for _, tc := range []struct{ step, average, want string }{
		{"30000/1001", "30000/1001", "30000/1001"},
		{"25/1", "0/0", "25/1"},
		{"0/0", "24/1", "24/1"},
		{"0/0", "0/0", "30/1"},
		{"120/1", "2997/100", "60/1"}, // a phone with a variable rate
		{"90000/1", "30/1", "30/1"},   // only the clock
		{"1000/1", "240/1", "60/1"},
	} {
		if got := frameRate(tc.step, tc.average).String(); got != tc.want {
			t.Errorf("%s, %s: %s, want %s", tc.step, tc.average, got, tc.want)
		}
	}
}

func TestBounds(t *testing.T) {
	for _, tc := range []struct {
		rate   Rate
		length time.Duration
		parts  int
		last   int64
	}{
		{Rate{25, 1}, time.Second, 1, 50},
		{Rate{25, 1}, 20 * time.Second, 1, 525},
		{Rate{25, 1}, 20*time.Second + time.Millisecond, 2, 526},
		{Rate{30000, 1001}, time.Minute, 3, 1829},
		{Rate{60, 1}, 15 * time.Minute, 45, 54060},
	} {
		info := Info{Rate: tc.rate, Duration: tc.length}
		if info.Parts() != tc.parts {
			t.Errorf("%v at %s: %d parts, want %d", tc.length, tc.rate, info.Parts(), tc.parts)
		}
		at := int64(0)
		for n := range info.Parts() {
			first, end := info.bounds(n)
			if first != at || end <= first {
				t.Errorf("%v at %s: part %d is %d-%d, want it from %d", tc.length, tc.rate, n, first, end, at)
			}
			at = end
		}
		if at != tc.last {
			t.Errorf("%v at %s: the end is %d, want %d", tc.length, tc.rate, at, tc.last)
		}
	}
}
