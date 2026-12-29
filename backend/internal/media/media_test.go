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

func size(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0:s=x", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(strings.Split(string(out), "\n")[0])
}

func TestConvert(t *testing.T) {
	requireFFmpeg(t)
	upright := generate(t, "upright.mp4", picture("640x360", 1)...)
	for _, tc := range []struct {
		name   string
		file   string
		args   []string
		sizes  []string // of the renditions, best first
		frames int
		audio  bool
	}{
		{"landscape with sound", "a.mp4", append(append(picture("1280x720", 11), sound(11)...), "-shortest"), []string{"1280x720", "854x480", "640x360"}, 3, true},
		{"portrait without sound", "b.mkv", picture("720x1280", 2), []string{"720x1280", "480x854", "360x640"}, 1, false},
		{"smaller than the ladder", "c.webm", append(picture("130x101", 1), "-c:v", "libvpx", "-deadline", "realtime"), []string{"130x100"}, 1, false},
		{"rotated by the phone", "d.mov", []string{"-display_rotation", "90", "-i", upright, "-c", "copy"}, []string{"360x640", "240x426", "144x256"}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			source := generate(t, tc.file, tc.args...)
			info, err := Probe(ctx, source)
			if err != nil {
				t.Fatal(err)
			}
			if info.HasAudio != tc.audio {
				t.Errorf("HasAudio = %v, want %v", info.HasAudio, tc.audio)
			}
			out, err := Convert(ctx, source, info, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, r := range out.Renditions {
				got = append(got, size(t, r.Playlist))
				playlist, err := os.ReadFile(r.Playlist)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(playlist), "#EXT-X-ENDLIST") || !strings.Contains(string(playlist), "0000.ts") {
					t.Errorf("playlist is not complete:\n%s", playlist)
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

// A file can say that it is short and hold hours of video.
func TestConvertStopsAtDeclaredLength(t *testing.T) {
	requireFFmpeg(t)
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
	out, err := Convert(t.Context(), source, info, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := os.ReadFile(out.Renditions[0].Playlist)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(playlist), "#EXTINF"); got != 1 {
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

func TestFrameGap(t *testing.T) {
	if got := frameGap(20 * time.Second); got != 5*time.Second {
		t.Errorf("short video: %v", got)
	}
	if got := frameGap(12 * time.Minute); got != time.Minute {
		t.Errorf("long video: %v", got)
	}
}
