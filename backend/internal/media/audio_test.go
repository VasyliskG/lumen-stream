package media

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		length time.Duration
		want   []time.Duration // the length of every excerpt
	}{
		{"nothing", 0, nil},
		{"short", 1500 * time.Millisecond, []time.Duration{1500 * time.Millisecond}},
		{"exactly one", time.Minute, []time.Duration{time.Minute}},
		{"a little more", 60*time.Second + 500*time.Millisecond, []time.Duration{time.Minute, 2500 * time.Millisecond}},
		{"two and the overlap", 118 * time.Second, []time.Duration{time.Minute, time.Minute}},
		{"three", 2 * time.Minute, []time.Duration{time.Minute, time.Minute, 4 * time.Second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			// Every second of the sound has its number as the value of the samples.
			raw := make([]byte, tc.length.Milliseconds()*bytesPerMs)
			for i := 0; i < len(raw); i += sampleSize {
				binary.LittleEndian.PutUint16(raw[i:], uint16(i/(audioRate*sampleSize))) //nolint:gosec // at most 120
			}
			path := filepath.Join(dir, "whole.raw")
			if err := os.WriteFile(path, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := split(path, dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("excerpts = %v, want %d", got, len(tc.want))
			}
			for i, e := range got {
				file, err := os.ReadFile(e.Path)
				if err != nil {
					t.Fatal(err)
				}
				if want := time.Duration(i) * 58 * time.Second; e.Start != want {
					t.Errorf("excerpt %d starts at %v, want %v", i, e.Start, want)
				}
				const header = 44
				if n := len(file) - header; n != int(tc.want[i].Milliseconds())*bytesPerMs || binary.LittleEndian.Uint32(file[40:]) != uint32(n) { //nolint:gosec // a minute
					t.Errorf("excerpt %d has %d bytes", i, n)
				}
				if first := binary.LittleEndian.Uint16(file[header:]); int(first) != int(e.Start.Seconds()) {
					t.Errorf("excerpt %d begins with second %d", i, first)
				}
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("the whole sound is still there: %v", err)
			}
		})
	}
}

// The moderator opens the video at the time of a phrase, so sound that begins later
// than the picture must not move.
func TestConvertKeepsTheTimeOfSound(t *testing.T) {
	requireFFmpeg(t)
	source := generate(t, "late.mp4", append(picture("128x72", 4), "-itsoffset", "2", "-f", "lavfi", "-i", "sine=duration=2")...)
	info, err := Probe(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Convert(t.Context(), source, info, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Audio) != 1 {
		t.Fatalf("excerpts = %v", out.Audio)
	}
	file, err := os.ReadFile(out.Audio[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	samples := file[44:]
	at := 0
	for at < len(samples) && samples[at] == 0 {
		at++
	}
	if ms := at / bytesPerMs; ms < 1900 || ms > 2100 {
		t.Errorf("the sound begins at %d ms, want 2000", ms)
	}
}
