package video

import (
	"testing"

	"github.com/VasyliskG/lumen-stream/backend/internal/media"
)

func TestShare(t *testing.T) {
	for _, tc := range []struct {
		cores          int
		codec          media.Codec
		parts, threads int
	}{
		{1, media.H264, 1, 1}, {4, media.H264, 2, 2}, {10, media.H264, 4, 2}, {32, media.H264, 4, 8},
		{1, media.AV1, 1, 1}, {4, media.AV1, 2, 2}, {32, media.AV1, 2, 2},
	} {
		if parts, threads := share(tc.cores, tc.codec); parts != tc.parts || threads != tc.threads {
			t.Errorf("%d cores, %s: %d parts with %d threads, want %d with %d", tc.cores, tc.codec, parts, threads, tc.parts, tc.threads)
		}
	}
}
