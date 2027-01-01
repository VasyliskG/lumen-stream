package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
)

// encodeTranscript returns nil when nobody has listened, which is not the same as
// silence.
func encodeTranscript(transcript *Transcript) ([]byte, error) {
	if transcript == nil {
		return nil, nil
	}
	raw, err := json.Marshal(transcript)
	if err != nil {
		return nil, fmt.Errorf("encode the recognized words: %w", err)
	}
	return raw, nil
}

// saveSubtitles makes subtitles from the speech that the checks of the sound have
// recognized. The decision about the video covers them.
func (c *Checker) saveSubtitles(
	ctx context.Context, event outbox.VideoEvent, heard []moderationdb.ListAudioChecksRow, log *slog.Logger,
) error {
	excerpts := make([]subtitle.Excerpt, 0, len(heard))
	for _, r := range heard {
		if r.Words == nil {
			log.InfoContext(ctx, "no subtitles: a part of the sound was not recognized", "start", r.StartMs)
			return nil
		}
		e := subtitle.Excerpt{StartMs: r.StartMs}
		if err := json.Unmarshal(r.Words, &e.Phrases); err != nil {
			return fmt.Errorf("decode the recognized words: %w", err)
		}
		excerpts = append(excerpts, e)
	}
	return c.current(ctx, event, func(tx pgx.Tx, _ *moderationdb.Queries, _ moderationdb.LockVideoRow) error {
		isSaved, err := subtitle.Save(ctx, tx, subtitle.Recognized{
			VideoID: event.VideoID, VideoVersion: event.ContentVersion, Excerpts: excerpts,
		})
		if err == nil && !isSaved {
			log.WarnContext(ctx, "the new subtitles are not used: the author has corrected the old ones")
		}
		return err
	})
}

// HandleSubtitles checks a new text of subtitles. Until the verdict viewers see the
// approved one.
func (c *Checker) HandleSubtitles(ctx context.Context, payload json.RawMessage) error {
	var event outbox.VideoEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.VideoID == uuid.Nil {
		return errors.New("event has no video")
	}
	name := nameTarget{subtitlesID: &event.VideoID, version: event.ContentVersion}
	return c.checkTexts(ctx, submission{
		kind: ContentSubtitles, id: event.VideoID, version: event.ContentVersion, reasons: subtitlesReasons,
		begin: func(ctx context.Context) ([]Item, error) {
			var items []Item
			err := c.currentSubtitles(ctx, event, func(_ pgx.Tx, q *moderationdb.Queries) error {
				lines, err := q.ListDraftLines(ctx, event.VideoID)
				if err != nil {
					return fmt.Errorf("list new lines: %w", err)
				}
				items = lineItems(lines)
				return name.start(ctx, q)
			})
			return items, err
		},
		finish: func(ctx context.Context, result outcome) error {
			return c.currentSubtitles(ctx, event, func(tx pgx.Tx, q *moderationdb.Queries) error {
				result, err := name.finish(ctx, q, result)
				if err != nil {
					return err
				}
				return setSubtitlesVerdict(ctx, tx, q, event.VideoID, result.verdict)
			})
		},
	})
}

// lineItems puts the new lines into as few items as the limit allows: a phrase can go
// on in the next line.
func lineItems(lines []string) []Item {
	var items []Item
	var part strings.Builder
	chars := 0
	for _, line := range lines {
		n := utf8.RuneCountInString(line) + 1
		if chars+n > maxTextChars {
			items = append(items, Text(labelSubtitles, part.String()))
			part.Reset()
			chars = 0
		}
		if chars > 0 {
			part.WriteByte('\n')
		}
		part.WriteString(line)
		chars += n
	}
	return append(items, Text(labelSubtitles, part.String()))
}

// setSubtitlesVerdict shows the new text to everyone, or keeps the old one.
func setSubtitlesVerdict(
	ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, videoID uuid.UUID, verdict Verdict,
) error {
	if verdict == VerdictAllow {
		return subtitle.Publish(ctx, tx, videoID)
	}
	status := subtitle.StatusReview
	if verdict == VerdictReject {
		status = subtitle.StatusRejected
	}
	if err := q.SetSubtitlesStatus(ctx, moderationdb.SetSubtitlesStatusParams{VideoID: videoID, Status: string(status)}); err != nil {
		return fmt.Errorf("save the status of subtitles: %w", err)
	}
	return nil
}

// currentSubtitles locks the subtitles and runs fn if this version still waits for a
// check.
func (c *Checker) currentSubtitles(
	ctx context.Context, event outbox.VideoEvent, fn func(pgx.Tx, *moderationdb.Queries) error,
) error {
	return database.InTx(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		found, err := q.LockSubtitles(ctx, event.VideoID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStale // the video is deleted
		}
		if err != nil {
			return fmt.Errorf("lock subtitles: %w", err)
		}
		if subtitle.Status(found.Status) != subtitle.StatusModeration || found.ContentVersion != event.ContentVersion {
			return errStale
		}
		return fn(tx, q)
	})
}
