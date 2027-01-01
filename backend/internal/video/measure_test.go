package video_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func (e *env) wantSize(name string, id uuid.UUID, width, height int, isShort bool) {
	e.t.Helper()
	var gotWidth, gotHeight int
	var got bool
	err := e.pool.QueryRow(e.ctx, "SELECT COALESCE(width, 0), COALESCE(height, 0), is_short FROM videos WHERE id = $1", id).
		Scan(&gotWidth, &gotHeight, &got)
	if err != nil {
		e.t.Fatal(err)
	}
	if gotWidth != width || gotHeight != height || got != isShort {
		e.t.Errorf("%s: %dx%d, short = %v, want %dx%d, %v", name, gotWidth, gotHeight, got, width, height, isShort)
	}
}

func TestSizeOfVideos(t *testing.T) {
	e := newEnv(t)
	upright := e.uploaded("-f", "lavfi", "-i", "color=size=180x320:rate=10:duration=1")
	lying := e.uploaded("-f", "lavfi", "-i", "color=size=320x180:rate=10:duration=1")
	broken := e.uploaded(tiny...)
	e.process(upright)
	e.wantSize("processed", upright, 180, 320, true)
	e.wantSize("processed", lying, 320, 180, false)

	// The videos look like those from before the migration. One has a size already.
	for _, id := range []uuid.UUID{upright, lying, broken} {
		e.makeOld(id)
	}
	e.exec("UPDATE videos SET width = NULL, height = NULL, is_short = false")
	e.exec("UPDATE videos SET width = 1, height = 1 WHERE id = $1", lying)
	for _, key := range e.keys(broken) {
		if strings.HasSuffix(key, "/64/0000.ts") {
			if err := e.files.Delete(e.ctx, video.FilePrefix(broken)+key); err != nil {
				t.Fatal(err)
			}
		}
	}
	for range 2 {
		if err := e.processor.MeasureOld(e.ctx); err == nil {
			t.Error("the broken video is not reported")
		}
		// The ladder begins with 144, so this is the best quality and not the source.
		e.wantSize("measured", upright, 144, 256, true)
		e.wantSize("known", lying, 1, 1, false)
		e.wantSize("broken", broken, 0, 0, false)
	}
}
