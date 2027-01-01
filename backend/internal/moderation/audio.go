package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// excerpt is a stored part of the sound.
type excerpt struct {
	key     string
	startMs int32
}

// excerpts lists the sound that the video module cut during processing. A video
// without sound has none.
func (c *Checker) excerpts(ctx context.Context, id uuid.UUID) ([]excerpt, error) {
	prefix := video.AudioPrefix(id)
	keys, err := c.files.Keys(ctx, prefix)
	if err != nil {
		return nil, err
	}
	all := make([]excerpt, 0, len(keys))
	for _, key := range keys {
		start, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(key, prefix), ".wav"), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("excerpt %s has no time: %w", key, err)
		}
		all = append(all, excerpt{key, int32(start)})
	}
	slices.SortFunc(all, func(a, b excerpt) int { return int(a.startMs) - int(b.startMs) })
	return all, nil
}

// queueAudio leaves the sound to HandleVideoAudio. The video stays hidden.
func (c *Checker) queueAudio(ctx context.Context, event outbox.VideoEvent, log *slog.Logger) error {
	err := c.current(ctx, event, func(tx pgx.Tx, _ *moderationdb.Queries, _ moderationdb.LockVideoRow) error {
		return outbox.Add(ctx, tx, outbox.VideoAudioQueued, event)
	})
	if errors.Is(err, errStale) {
		log.InfoContext(ctx, "skip the sound", "reason", err)
		return nil
	}
	return err
}

// HandleVideoAudio checks the sound of a video in short requests and then decides
// about the whole video. The results are saved one by one, so after a failure the
// next try goes on from the same excerpt.
func (c *Checker) HandleVideoAudio(ctx context.Context, payload json.RawMessage) error {
	var event outbox.VideoEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.VideoID == uuid.Nil {
		return errors.New("event has no video")
	}
	log := c.logger.With("video", event.VideoID, "version", event.ContentVersion)

	content, err := c.begin(ctx, event)
	if err == nil {
		err = c.checkAudio(ctx, event, log)
	}
	if errors.Is(err, errStale) {
		log.InfoContext(ctx, "skip the sound", "reason", err)
		return nil
	}
	if err != nil {
		return err
	}
	result, err := c.checkSeen(ctx, event, content, log)
	if err != nil {
		return err
	}
	heard, err := c.q.ListAudioChecks(ctx, moderationdb.ListAudioChecksParams{
		VideoID: event.VideoID, ContentVersion: event.ContentVersion,
	})
	if err != nil {
		return fmt.Errorf("list the checks of sound: %w", err)
	}
	if err := c.saveSubtitles(ctx, event, heard, log); err != nil && !errors.Is(err, errStale) {
		return err
	}
	return c.conclude(ctx, event, withAudio(result, heard), log)
}

// checkAudio sends the excerpts that have no result yet.
func (c *Checker) checkAudio(ctx context.Context, event outbox.VideoEvent, log *slog.Logger) error {
	excerpts, err := c.excerpts(ctx, event.VideoID)
	if err != nil {
		return err
	}
	heard, err := c.q.ListAudioChecks(ctx, moderationdb.ListAudioChecksParams{
		VideoID: event.VideoID, ContentVersion: event.ContentVersion,
	})
	if err != nil {
		return fmt.Errorf("list the checks of sound: %w", err)
	}
	dir, err := os.MkdirTemp("", "lumen-audio-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	for _, e := range excerpts {
		if slices.ContainsFunc(heard, func(r moderationdb.ListAudioChecksRow) bool { return r.StartMs == e.startMs }) {
			continue
		}
		result, err := c.listen(ctx, event, e, dir)
		if errors.Is(err, ErrContent) {
			log.ErrorContext(ctx, "the sound needs a moderator", "start", e.startMs, "error", err)
			result = notChecked(videoReasons)
		} else if err != nil {
			return fmt.Errorf("check the sound of the video %s from %d ms: %w", event.VideoID, e.startMs, err)
		}
		words, err := encodeTranscript(result.transcript)
		if err != nil {
			return err
		}
		// The author may have replaced or deleted the video, then the rest is not needed.
		if err := c.current(ctx, event, func(_ pgx.Tx, q *moderationdb.Queries, _ moderationdb.LockVideoRow) error {
			return q.SaveAudioCheck(ctx, moderationdb.SaveAudioCheckParams{
				VideoID: event.VideoID, ContentVersion: event.ContentVersion, StartMs: e.startMs,
				ExternalID: result.checkID, Verdict: string(result.verdict), Categories: result.categories,
				Words: words,
			})
		}); err != nil {
			return fmt.Errorf("save the check of sound: %w", err)
		}
	}
	return nil
}

// listen asks the service about one excerpt.
func (c *Checker) listen(ctx context.Context, event outbox.VideoEvent, e excerpt, dir string) (outcome, error) {
	data, err := c.load(ctx, e.key, dir)
	if err != nil {
		return outcome{}, err
	}
	reference := "video:" + event.VideoID.String()
	result, err := c.sendAs(ctx, fmt.Sprintf("%s:%d:audio:%d", reference, event.ContentVersion, e.startMs),
		reference, []Item{Audio(labelAudio, data)}, videoReasons)
	if err != nil {
		return outcome{}, err
	}
	// Sound alone never rejects a video. The service promises the same.
	if result.verdict != VerdictAllow {
		result.verdict = VerdictReview
	}
	return result, nil
}

// withAudio adds what was heard to the result for the texts and the frames. The
// strictest verdict wins, but the sound asks at most for a moderator.
func withAudio(result outcome, heard []moderationdb.ListAudioChecksRow) outcome {
	for _, r := range heard {
		if Verdict(r.Verdict) == VerdictAllow {
			continue
		}
		result.categories = append(slices.Clone(result.categories), r.Categories...)
		if result.verdict != VerdictAllow {
			continue
		}
		// The service has nothing to ask about the texts and the frames, so the decision
		// belongs only to the checks of the sound.
		result.verdict, result.escalated, result.isPlatformReview = VerdictReview, true, true
		if r.ExternalID == nil {
			result.reason = &videoReasons.notChecked
		}
	}
	slices.Sort(result.categories)
	result.categories = slices.Compact(result.categories)
	return result
}
