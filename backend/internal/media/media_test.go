package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func requireFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg must be installed in CI")
		}
		t.Skip("ffmpeg is not installed")
	}
}

// generate makes a test video with FFmpeg.
func generate(t *testing.T, name string, args ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error", "-y"}, args...), path)...).CombinedOutput()
	if err != nil {
		t.Fatalf("generate %s: %v: %s", name, err, out)
	}
	return path
}

func picture(size string, seconds int) []string {
	return []string{"-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=%s:rate=25:duration=%d", size, seconds)}
}

func sound(seconds int) []string {
	return []string{"-f", "lavfi", "-i", fmt.Sprintf("sine=duration=%d", seconds)}
}

type converted struct {
	Renditions []Rendition
	Streams    []Stream
	Frames     []string
	Audio      []Excerpt
}

// convert does the work of the worker without the storage.
func convert(t *testing.T, source string, info Info) converted {
	t.Helper()
	dir := t.TempDir()
	var (
		out   converted
		sound string
		err   error
	)
	if info.HasAudio {
		sound = filepath.Join(dir, "sound.mp4")
		if out.Audio, err = EncodeSound(t.Context(), source, info, sound, t.TempDir()); err != nil {
			t.Fatal(err)
		}
	}
	for i, at := range Samples(info) {
		path := filepath.Join(dir, fmt.Sprintf("%02d.jpg", i))
		if err := Sample(t.Context(), source, at, path); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err == nil {
			out.Frames = append(out.Frames, path)
		}
	}
	for _, stage := range Stages(info) {
		parts := make([][]string, len(stage))
		for n := range info.Parts() {
			paths := make([]string, len(stage))
			for i, r := range stage {
				paths[i] = filepath.Join(dir, fmt.Sprintf("%s-%d.mp4", r.Name(), n))
				parts[i] = append(parts[i], paths[i])
			}
			if err := EncodePart(t.Context(), source, info, n, 2, stage, paths); err != nil {
				t.Fatal(err)
			}
		}
		for i, r := range stage {
			stream, err := Join(t.Context(), info, parts[i], sound, filepath.Join(dir, r.Name()))
			if err != nil {
				t.Fatal(err)
			}
			out.Renditions, out.Streams = append(out.Renditions, r), append(out.Streams, stream)
		}
	}
	return out
}

// whole joins the files of a stream.
func whole(t *testing.T, s Stream) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "whole.mp4")
	var all []byte
	for _, file := range append([]string{s.Init}, s.Segments...) {
		part, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, part...)
	}
	if err := os.WriteFile(path, all, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConvert(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	upright := generate(t, "upright.mp4", picture("640x360", 1)...)
	for _, tc := range []struct {
		name   string
		file   string
		args   []string
		sizes  []string // of the renditions in the order of work
		frames int
		audio  bool
	}{
		{"landscape with sound", "a.mp4", append(append(picture("1280x720", 11), sound(11)...), "-shortest"), []string{"640x360", "1280x720", "854x480", "1280x720 av1", "854x480 av1", "640x360 av1"}, 3, true},
		{"portrait without sound", "b.mkv", picture("720x1280", 2), []string{"360x640", "720x1280", "480x854", "720x1280 av1", "480x854 av1", "360x640 av1"}, 8, false},
		{"smaller than the ladder", "c.webm", append(picture("130x101", 1), "-c:v", "libvpx", "-deadline", "realtime"), []string{"130x100"}, 1, false},
		{"rotated by the phone", "d.mov", []string{"-display_rotation", "90", "-i", upright, "-c", "copy"}, []string{"144x256", "360x640", "240x426"}, 8, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			source := generate(t, tc.file, tc.args...)
			info, err := Probe(ctx, source)
			if err != nil {
				t.Fatal(err)
			}
			// The size of the source is the one that viewers see in the result.
			if (info.Height > info.Width) != (tc.name == "portrait without sound" || tc.name == "rotated by the phone") {
				t.Errorf("size = %dx%d", info.Width, info.Height)
			}
			if info.HasAudio != tc.audio {
				t.Errorf("HasAudio = %v, want %v", info.HasAudio, tc.audio)
			}
			out := convert(t, source, info)
			got := []string{}
			for i, r := range out.Renditions {
				stream := out.Streams[i]
				width, height, err := SegmentSize(ctx, whole(t, stream))
				if err != nil {
					t.Fatal(err)
				}
				name := fmt.Sprintf("%dx%d", width, height)
				codecs := `^avc1\.6400[0-9a-f]{2}`
				if r.Codec == AV1 {
					name += " av1"
					codecs = `^av01\.0\.\d\dM\.08`
				}
				if tc.audio {
					codecs += `,mp4a\.40\.2`
				}
				got = append(got, name)
				if !regexp.MustCompile(codecs + "$").MatchString(stream.Codecs) {
					t.Errorf("%s: codecs = %s", name, stream.Codecs)
				}
				playlist, err := os.ReadFile(stream.Playlist)
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{"#EXT-X-ENDLIST", "#EXT-X-INDEPENDENT-SEGMENTS", `#EXT-X-MAP:URI="init.mp4"`, "\n0000.m4s\n", "#EXT-X-TARGETDURATION:"} {
					if !strings.Contains(string(playlist), want) {
						t.Errorf("playlist has no %q:\n%s", want, playlist)
					}
				}
				if segments := int(info.Duration+segmentSeconds*time.Second-1) / int(segmentSeconds*time.Second); len(stream.Segments) != segments {
					t.Errorf("segments = %d, want %d", len(stream.Segments), segments)
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.sizes) {
				t.Errorf("sizes = %v, want %v", got, tc.sizes)
			}
			if len(out.Frames) != tc.frames {
				t.Errorf("frames = %d, want %d", len(out.Frames), tc.frames)
			}
			if (len(out.Audio) == 1) != tc.audio {
				t.Errorf("excerpts of sound = %v", out.Audio)
			}
		})
	}
}

// The segments of old videos give the same excerpts as the source.
func TestSoundOfSegments(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	source := generate(t, "a.mp4", append(append(picture("640x360", 6), sound(6)...), "-shortest")...)
	silent := generate(t, "b.mp4", picture("640x360", 6)...)
	for name, source := range map[string]string{"sound": source, "silent": silent} {
		info, err := Probe(t.Context(), source)
		if err != nil {
			t.Fatal(err)
		}
		out := convert(t, source, info)
		got, err := Sound(t.Context(), whole(t, out.Streams[0]), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(out.Audio) {
			t.Fatalf("%s: excerpts = %d, want %d", name, len(got), len(out.Audio))
		}
		for i, e := range got {
			file, err := os.Stat(e.Path)
			if err != nil {
				t.Fatal(err)
			}
			if seconds := float64(file.Size()) / audioRate / sampleSize; e.Start != out.Audio[i].Start || math.Abs(seconds-6) > 0.2 {
				t.Errorf("%s: excerpt %d from %v has %.2f s", name, i, e.Start, seconds)
			}
		}
	}
}

// A file can say that it is short and hold hours of video.
func TestConvertStopsAtDeclaredLength(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	source := generate(t, "long.mkv", picture("128x72", 60)...)
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	// The element Duration of Matroska: its identifier, the size of 8 bytes, a float in milliseconds.
	field := []byte{0x44, 0x89, 0x88}
	at := bytes.Index(raw, field)
	if at < 0 {
		t.Fatal("the file has no duration")
	}
	binary.BigEndian.PutUint64(raw[at+len(field):], math.Float64bits(2000))
	if err := os.WriteFile(source, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := Probe(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	if info.Duration != 2*time.Second {
		t.Fatalf("declared length = %v, want 2s", info.Duration)
	}
	if got := len(convert(t, source, info).Streams[0].Segments); got != 1 {
		t.Errorf("the result has %d segments of %d seconds, want 1", got, segmentSeconds)
	}
}

func TestProbeRejects(t *testing.T) {
	requireFFmpeg(t)
	ctx := context.Background()
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	secret := generate(t, "secret.mp4", picture("320x240", 1)...)

	for _, tc := range []struct {
		name string
		path string
		want error
	}{
		{"text", write("text.mp4", "hello"), ErrNotVideo},
		{"empty", write("empty.mp4", ""), ErrNotVideo},
		{"sound only", generate(t, "sound.mp4", sound(1)...), ErrNotVideo},
		{"playlist that opens another file", write("list.mp4", "#EXTM3U\n#EXTINF:1,\nfile://"+secret+"\n#EXT-X-ENDLIST\n"), ErrNotVideo},
		{"concat script", write("concat.mp4", "ffconcat version 1.0\nfile '"+secret+"'\n"), ErrNotVideo},
		{"too small", generate(t, "small.mp4", picture("32x32", 1)...), ErrResolution},
	} {
		if _, err := Probe(ctx, tc.path); !errors.Is(err, tc.want) {
			t.Errorf("%s: error = %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestRenditions(t *testing.T) {
	for side, want := range map[int]string{
		2160: "1080 720 480", 1080: "1080 720 480", 1000: "720 480 360", 480: "480 360 240", 200: "144", 101: "100",
	} {
		got := []string{}
		for _, r := range renditions(Info{Width: side * 2, Height: side}) {
			got = append(got, fmt.Sprint(r.Quality))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%dp: %v, want %s", side, got, want)
		}
	}
}

func TestProbeTurnsThePicture(t *testing.T) {
	requireFFmpeg(t)
	t.Parallel()
	lying := generate(t, "lying.mp4", picture("1920x1080", 1)...)
	for _, tc := range []struct {
		rotation string
		want     string
		isShort  bool
	}{
		{"0", "1920x1080", false}, {"90", "1080x1920", true}, {"-90", "1080x1920", true}, {"180", "1920x1080", false},
	} {
		info, err := Probe(t.Context(), generate(t, "phone.mp4", "-display_rotation", tc.rotation, "-i", lying, "-c", "copy"))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%dx%d", info.Width, info.Height); got != tc.want || info.IsShort() != tc.isShort {
			t.Errorf("rotation %s: %s, short = %v, want %s, %v", tc.rotation, got, info.IsShort(), tc.want, tc.isShort)
		}
	}
}

func TestIsShort(t *testing.T) {
	for _, tc := range []struct {
		width, height int
		duration      time.Duration
		want          bool
	}{
		{1080, 1920, time.Second, true},
		{1080, 1920, time.Minute, true},
		{1080, 1920, time.Minute + 40*time.Millisecond, true}, // a rounded minute
		{1080, 1920, time.Minute + time.Second, true},
		{1080, 1920, time.Minute + time.Second + time.Millisecond, false},
		{1080, 1080, time.Second, false},
		{1920, 1080, time.Second, false},
	} {
		if got := (Info{Width: tc.width, Height: tc.height, Duration: tc.duration}).IsShort(); got != tc.want {
			t.Errorf("%dx%d, %v: %v, want %v", tc.width, tc.height, tc.duration, got, tc.want)
		}
	}
}

func TestSampling(t *testing.T) {
	for _, tc := range []struct {
		name  string
		info  Info
		gap   time.Duration
		limit int
	}{
		{"ordinary", Info{Width: 2, Height: 1, Duration: 20 * time.Second}, 5 * time.Second, 12},
		{"long", Info{Width: 2, Height: 1, Duration: 12 * time.Minute}, time.Minute, 12},
		{"short of a minute", Info{Width: 1, Height: 2, Duration: time.Minute}, 4 * time.Second, 15},
		{"short", Info{Width: 1, Height: 2, Duration: 20 * time.Second}, 2 * time.Second, 15},
		{"very short", Info{Width: 1, Height: 2, Duration: 4 * time.Second}, 500 * time.Millisecond, 15},
	} {
		if gap, limit := sampling(tc.info); gap != tc.gap || limit != tc.limit {
			t.Errorf("%s: %v, %d, want %v, %d", tc.name, gap, limit, tc.gap, tc.limit)
		}
	}
}
