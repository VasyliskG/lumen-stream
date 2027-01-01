package moderation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/media"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const (
	// The service is often busy with new videos, or the limit of requests is used up.
	// The limit is per minute.
	hearAttempts = 5
	hearPause    = 20 * time.Second
)

// errNoTranscript means that the service has no speech model, so the other videos
// cannot be recognized either.
var errNoTranscript = errors.New("the moderation service does not recognize speech, set MODERATION_SPEECH_MODEL there")

// SubtitleOld makes subtitles for the videos that were processed before the platform
// had them. Only videos without subtitles are read, so the command can be repeated and
// stopped at any moment. One broken video does not stop the others.
func (c *Checker) SubtitleOld(ctx context.Context) error {
	videos, err := c.q.ListUnheardVideos(ctx)
	if err != nil {
		return fmt.Errorf("list videos without subtitles: %w", err)
	}
	// The service remembers the answer to a key, also one without words. A new run
	// must ask again.
	run := uuid.NewString()
	var failed []error
	for i, v := range videos {
		err := c.subtitleOld(ctx, v, run)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, errNoTranscript) {
			return err
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("video %s: %w", v.ID, err))
			continue
		}
		c.logger.Info("speech recognized", "video", v.ID, "number", i+1, "of", len(videos))
	}
	c.logger.Info("old videos have subtitles", "videos", len(videos)-len(failed), "failed", len(failed))
	return errors.Join(failed...)
}

func (c *Checker) subtitleOld(ctx context.Context, v moderationdb.ListUnheardVideosRow, run string) error {
	dir, err := os.MkdirTemp("", "lumen-audio-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	sound, err := c.sound(ctx, v, dir)
	if err != nil {
		return err
	}
	result := subtitle.Recognized{VideoID: v.ID}
	for _, part := range sound {
		data, err := os.ReadFile(part.Path)
		if err != nil {
			return err
		}
		start := int32(part.Start.Milliseconds()) //nolint:gosec // at most 15 minutes
		check, err := c.hear(ctx, fmt.Sprintf("video:%s:subtitles:%s:%d", v.ID, run, start), "video:"+v.ID.String(), data)
		if err != nil {
			return fmt.Errorf("recognize the sound from %d ms: %w", start, err)
		}
		if check.Transcript == nil {
			return errNoTranscript
		}
		result.Excerpts = append(result.Excerpts, subtitle.Excerpt{StartMs: start, Phrases: *check.Transcript})
		// This check decides nothing about the video, which has its decision already.
		result.NeedsCheck = result.NeedsCheck || check.Verdict != VerdictAllow
	}
	return database.InTx(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		current, err := q.LockVideo(ctx, v.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // deleted meanwhile
		}
		if err != nil {
			return fmt.Errorf("lock video: %w", err)
		}
		// Moderation or a parallel run may have been faster.
		if exists, err := q.HasSubtitles(ctx, v.ID); err != nil || exists {
			return err
		}
		result.VideoVersion = current.ContentVersion
		_, err = subtitle.Save(ctx, tx, result)
		return err
	})
}

// hear asks for the words of one excerpt and waits when the service is busy.
func (c *Checker) hear(ctx context.Context, key, reference string, data []byte) (Check, error) {
	for attempt := 1; ; attempt++ {
		check, err := c.client.Check(ctx, key, reference, []Item{Audio(labelAudio, data)})
		if err == nil || errors.Is(err, ErrContent) || attempt == hearAttempts {
			return check, err
		}
		c.logger.Warn("the moderation service does not answer, wait", "error", err)
		select {
		case <-ctx.Done():
			return Check{}, ctx.Err()
		case <-time.After(c.hearPause):
		}
	}
}

// sound downloads the stored excerpts. The oldest videos have none, and then the sound
// is cut from the video again.
func (c *Checker) sound(ctx context.Context, v moderationdb.ListUnheardVideosRow, dir string) ([]media.Excerpt, error) {
	stored, err := c.excerpts(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	parts := make([]media.Excerpt, 0, len(stored))
	for _, e := range stored {
		file := filepath.Join(dir, path.Base(e.key))
		if err := c.files.Download(ctx, e.key, file); err != nil {
			return nil, err
		}
		parts = append(parts, media.Excerpt{Start: time.Duration(e.startMs) * time.Millisecond, Path: file})
	}
	if len(parts) > 0 {
		return parts, nil
	}
	whole := filepath.Join(dir, "whole")
	if err := video.JoinSegments(ctx, c.files, v.PlaylistKey, whole); err != nil {
		return nil, err
	}
	return media.Sound(ctx, whole, dir)
}
