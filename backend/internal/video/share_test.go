package video

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/VasyliskG/lumen-stream/backend/internal/media"
)

func TestShare(t *testing.T) {
	const gb = 1 << 30
	for _, tc := range []struct {
		cores          int
		memory         int64
		codec          media.Codec
		parts, threads int
	}{
		{1, 4 * gb, media.H264, 1, 1},
		{4, 4 * gb, media.H264, 2, 2},
		{10, 4 * gb, media.H264, 4, 2},
		{32, math.MaxInt64, media.H264, 4, 8},
		{8, 3 * gb / 2, media.H264, 1, 8},
		{1, 4 * gb, media.AV1, 1, 1},
		{4, 4 * gb, media.AV1, 2, 2},
		{32, math.MaxInt64, media.AV1, 2, 2},
		{4, 3 * gb / 2, media.AV1, 1, 2},
		{4, gb / 8, media.AV1, 1, 2},
	} {
		parts, threads := share(tc.cores, tc.memory, tc.codec)
		if parts != tc.parts || threads != tc.threads {
			t.Errorf("%d cores, %d MB, %s: %d parts with %d threads, want %d with %d",
				tc.cores, tc.memory>>20, tc.codec, parts, threads, tc.parts, tc.threads)
		}
	}
}

func TestMemoryLimit(t *testing.T) {
	file := filepath.Join(t.TempDir(), "memory.max")
	if got := memoryLimit(file); got != math.MaxInt64 {
		t.Errorf("without the file: %d", got)
	}
	for text, want := range map[string]int64{"max\n": math.MaxInt64, "1610612736\n": 1610612736} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := memoryLimit(file); got != want {
			t.Errorf("%q: %d, want %d", text, got, want)
		}
	}
}
