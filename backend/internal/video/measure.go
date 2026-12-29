package video

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/media"
	"github.com/VasyliskG/lumen-stream/backend/internal/video/videodb"
)

// MeasureOld stores the size of the videos that were processed before the platform
// kept it. Their sources are deleted, so it is the size of the best quality. Only
// videos without a size are read, so the command can be repeated and stopped at any
// moment. One broken video does not stop the others.
func (p *Processor) MeasureOld(ctx context.Context) error {
	videos, err := p.q.ListUnmeasured(ctx)
	if err != nil {
		return fmt.Errorf("list videos without a size: %w", err)
	}
	dir, err := os.MkdirTemp("", tempPrefix)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	var failed []error
	shorts := 0
	for _, v := range videos {
		info, err := p.measure(ctx, v, filepath.Join(dir, "segment.ts"))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("video %s: %w", v.ID, err))
			continue
		}
		if info.IsShort() {
			shorts++
		}
	}
	p.logger.Info("old videos measured", "videos", len(videos)-len(failed), "short", shorts, "failed", len(failed))
	return errors.Join(failed...)
}

func (p *Processor) measure(ctx context.Context, v videodb.ListUnmeasuredRow, file string) (media.Info, error) {
	info := media.Info{Duration: time.Duration(v.DurationMs) * time.Millisecond}
	if err := p.files.Download(ctx, path.Join(path.Dir(v.PlaylistKey), "0000.ts"), file); err != nil {
		return info, err
	}
	var err error
	if info.Width, info.Height, err = media.SegmentSize(ctx, file); err != nil {
		return info, err
	}
	width, height := int32(info.Width), int32(info.Height) //nolint:gosec // our own segments, at most 7680
	_, err = p.q.SaveSize(ctx, videodb.SaveSizeParams{ID: v.ID, Width: &width, Height: &height, IsShort: info.IsShort()})
	return info, err
}
