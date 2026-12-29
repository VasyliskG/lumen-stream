// Package subtitle makes subtitles from the speech that moderation has recognized, and
// lets the author correct them. Viewers see only checked texts.
package subtitle

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle/subtitledb"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Errors that callers are expected to handle.
var (
	ErrNotFound = errors.New("subtitles not found")
	ErrChanged  = errors.New("the subtitles have changed, load them again")
)

// Status tells where the last text of the author is.
type Status string

// Statuses of subtitles. Missing means that nobody has listened to the video yet.
const (
	StatusMissing    Status = "missing"
	StatusModeration Status = "moderation"
	StatusReview     Status = "review"
	StatusPublished  Status = "published"
	StatusRejected   Status = "rejected"
)

// Line is what stands on the screen at one moment. It is identified by its start.
type Line struct {
	StartMs, EndMs int32
	Text           string  // what viewers see; empty for a removed line
	Draft          *string // the text that is not approved yet
}

// Subtitles is what the author sees.
type Subtitles struct {
	Version     int32
	Status      Status
	Reason      *string // why the draft was rejected
	IsEnabled   bool
	IsAutomatic bool // viewers see the text as it was recognized
	Lines       []Line
}

// Edit is a new text of a line. An empty one removes the line.
type Edit struct {
	StartMs int32
	Text    string
}

// Service shows and changes subtitles.
type Service struct {
	pool *pgxpool.Pool
	q    *subtitledb.Queries
}

// NewService returns a service that stores its data in pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: subtitledb.New(pool)}
}

// Get returns the subtitles of an own video.
func (s *Service) Get(ctx context.Context, ownerID, videoID uuid.UUID) (Subtitles, error) {
	return get(ctx, s.q, ownerID, videoID)
}

func get(ctx context.Context, q *subtitledb.Queries, ownerID, videoID uuid.UUID) (Subtitles, error) {
	found, err := q.GetOwn(ctx, subtitledb.GetOwnParams{VideoID: videoID, OwnerID: ownerID})
	if errors.Is(err, pgx.ErrNoRows) {
		isOwn, err := q.IsOwnVideo(ctx, subtitledb.IsOwnVideoParams{ID: videoID, OwnerID: ownerID})
		if err != nil {
			return Subtitles{}, fmt.Errorf("find video: %w", err)
		}
		if !isOwn {
			return Subtitles{}, video.ErrNotFound
		}
		return Subtitles{Status: StatusMissing}, nil
	}
	if err != nil {
		return Subtitles{}, fmt.Errorf("get subtitles: %w", err)
	}
	lines, err := listLines(ctx, q, videoID)
	if err != nil {
		return Subtitles{}, err
	}
	result := Subtitles{
		Version: found.ContentVersion, Status: Status(found.Status),
		IsEnabled: found.IsEnabled, IsAutomatic: found.IsAutomatic, Lines: lines,
	}
	if found.Reason != "" {
		result.Reason = &found.Reason
	}
	return result, nil
}

func listLines(ctx context.Context, q *subtitledb.Queries, videoID uuid.UUID) ([]Line, error) {
	rows, err := q.ListLines(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("list lines: %w", err)
	}
	lines := make([]Line, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, Line{StartMs: r.StartMs, EndMs: r.EndMs, Text: r.Text, Draft: r.DraftText})
	}
	return lines, nil
}

// Update saves the corrections of the author. Viewers see the previous text until
// moderation approves the new one. The version is the one that the author has seen.
// Repeating the same request changes nothing.
func (s *Service) Update(ctx context.Context, ownerID, videoID uuid.UUID, version int32, edits []Edit) (Subtitles, error) {
	edits, err := clean(edits)
	if err != nil {
		return Subtitles{}, err
	}
	var result Subtitles
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		current, err := q.LockOwn(ctx, subtitledb.LockOwnParams{VideoID: videoID, OwnerID: ownerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock subtitles: %w", err)
		}
		lines, err := listLines(ctx, q, videoID)
		if err != nil {
			return err
		}
		changed, err := apply(lines, edits)
		if err != nil {
			return err
		}
		if len(changed) > 0 {
			if current.ContentVersion != version {
				return ErrChanged
			}
			for _, l := range changed {
				if err := q.SetDraft(ctx, subtitledb.SetDraftParams{VideoID: videoID, StartMs: l.StartMs, DraftText: l.Draft}); err != nil {
					return fmt.Errorf("save line: %w", err)
				}
			}
			if err := submit(ctx, tx, videoID, lines); err != nil {
				return err
			}
		}
		result, err = get(ctx, q, ownerID, videoID)
		return err
	})
	return result, err
}

// clean puts every text into one row, because the platform breaks it itself.
func clean(edits []Edit) ([]Edit, error) {
	var fields validation.Checker
	cleaned := make([]Edit, 0, len(edits))
	for _, e := range edits {
		field := fmt.Sprintf("lines.%d", e.StartMs)
		if !utf8.ValidString(e.Text) {
			fields.Fail(field, "contains characters that cannot be stored")
			continue
		}
		e.Text = strings.Join(strings.Fields(e.Text), " ")
		fields.Line(field, e.Text, 0, maxRows*maxRowChars+1)
		parts := rows(e.Text)
		if len(parts) > maxRows || slices.ContainsFunc(parts, func(row string) bool { return utf8.RuneCountInString(row) > maxRowChars }) {
			fields.Fail(field, fmt.Sprintf("must fit in %d rows of %d characters", maxRows, maxRowChars))
		}
		cleaned = append(cleaned, e)
	}
	return cleaned, fields.Err()
}

// apply writes the new drafts into the lines and returns the changed ones.
func apply(lines []Line, edits []Edit) ([]Line, error) {
	var changed []Line
	for _, e := range edits {
		i, found := slices.BinarySearchFunc(lines, e.StartMs, func(l Line, start int32) int { return int(l.StartMs) - int(start) })
		if !found {
			return nil, ErrChanged // the text was recognized again
		}
		var draft *string
		if e.Text != lines[i].Text {
			draft = &e.Text
		}
		if old := lines[i].Draft; (old == nil) == (draft == nil) && (old == nil || *old == *draft) {
			continue
		}
		lines[i].Draft = draft
		changed = append(changed, lines[i])
	}
	return changed, nil
}

// submit sends the drafts to moderation, unless there is nothing to read in them.
func submit(ctx context.Context, tx pgx.Tx, videoID uuid.UUID, lines []Line) error {
	q := subtitledb.New(tx)
	hasDraft := slices.ContainsFunc(lines, func(l Line) bool { return l.Draft != nil })
	hasWords := slices.ContainsFunc(lines, func(l Line) bool { return l.Draft != nil && *l.Draft != "" })
	switch {
	case !hasDraft:
		if err := q.DropDraft(ctx, videoID); err != nil {
			return fmt.Errorf("drop the draft: %w", err)
		}
		return nil
	case !hasWords:
		if err := q.MarkEdited(ctx, videoID); err != nil {
			return fmt.Errorf("mark subtitles: %w", err)
		}
		return Publish(ctx, tx, videoID)
	}
	version, err := q.Submit(ctx, videoID)
	if err != nil {
		return fmt.Errorf("submit subtitles: %w", err)
	}
	return outbox.Add(ctx, tx, outbox.SubtitlesSubmitted, outbox.VideoEvent{VideoID: videoID, ContentVersion: version})
}

// Publish shows the drafts to everyone. The caller has locked the subtitles.
func Publish(ctx context.Context, tx pgx.Tx, videoID uuid.UUID) error {
	q := subtitledb.New(tx)
	if err := q.PublishLines(ctx, videoID); err != nil {
		return fmt.Errorf("publish lines: %w", err)
	}
	if err := q.IndexLines(ctx, videoID); err != nil {
		return fmt.Errorf("index lines: %w", err)
	}
	if err := q.PublishSubtitles(ctx, videoID); err != nil {
		return fmt.Errorf("publish subtitles: %w", err)
	}
	return nil
}

// SetEnabled shows the subtitles to viewers or hides them.
func (s *Service) SetEnabled(ctx context.Context, ownerID, videoID uuid.UUID, isEnabled bool) error {
	n, err := s.q.SetEnabled(ctx, subtitledb.SetEnabledParams{VideoID: videoID, OwnerID: ownerID, IsEnabled: isEnabled})
	if err != nil {
		return fmt.Errorf("switch subtitles: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Shown describes the subtitles that viewers can turn on.
type Shown struct {
	IsAutomatic bool
}

// Shown returns nil when a video has nothing to turn on. The caller has checked who
// asks for the video.
func (s *Service) Shown(ctx context.Context, videoID uuid.UUID) (*Shown, error) {
	isAutomatic, err := s.q.GetShown(ctx, videoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find subtitles: %w", err)
	}
	return &Shown{isAutomatic}, nil
}

// WebVTT returns the file for the player. A hidden video and one without subtitles
// look the same.
func (s *Service) WebVTT(ctx context.Context, viewer video.Viewer, videoID uuid.UUID) (string, error) {
	if err := video.CheckWatchable(ctx, s.pool, viewer, videoID); err != nil {
		return "", err
	}
	rows, err := s.q.ListShown(ctx, videoID)
	if err != nil {
		return "", fmt.Errorf("list lines: %w", err)
	}
	if len(rows) == 0 {
		return "", ErrNotFound
	}
	lines := make([]Line, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, Line{StartMs: r.StartMs, EndMs: r.EndMs, Text: r.Text})
	}
	return webVTT(lines), nil
}

// Recognized is the whole speech of a video.
type Recognized struct {
	VideoID      uuid.UUID
	VideoVersion int32
	Excerpts     []Excerpt
	// NeedsCheck means that nobody has approved this sound, so the text goes to
	// moderation before viewers see it.
	NeedsCheck bool
}

// Save replaces the subtitles with a new recognition. The caller has locked the video.
// It returns false and keeps everything if the author has corrected the old text.
func Save(ctx context.Context, tx pgx.Tx, r Recognized) (bool, error) {
	q := subtitledb.New(tx)
	isEdited, err := q.Lock(ctx, r.VideoID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("lock subtitles: %w", err)
	}
	if isEdited {
		return false, nil
	}
	lines := newLines(r.Excerpts)
	mustWait := r.NeedsCheck && len(lines) > 0
	status := StatusPublished
	if mustWait {
		status = StatusModeration
	}
	version, err := q.SaveSubtitles(ctx, subtitledb.SaveSubtitlesParams{
		VideoID: r.VideoID, VideoVersion: r.VideoVersion, Status: string(status),
	})
	if err != nil {
		return false, fmt.Errorf("save subtitles: %w", err)
	}
	if err := q.DeleteLines(ctx, r.VideoID); err != nil {
		return false, fmt.Errorf("delete old lines: %w", err)
	}
	rows := make([]subtitledb.AddLinesParams, 0, len(lines))
	for _, l := range lines {
		row := subtitledb.AddLinesParams{VideoID: r.VideoID, StartMs: l.StartMs, EndMs: l.EndMs, Text: l.Text}
		if mustWait {
			row.Text, row.DraftText = "", &l.Text
		}
		rows = append(rows, row)
	}
	if _, err := q.AddLines(ctx, rows); err != nil {
		return false, fmt.Errorf("save lines: %w", err)
	}
	if err := q.IndexLines(ctx, r.VideoID); err != nil {
		return false, fmt.Errorf("index lines: %w", err)
	}
	if mustWait {
		event := outbox.VideoEvent{VideoID: r.VideoID, ContentVersion: version}
		return true, outbox.Add(ctx, tx, outbox.SubtitlesSubmitted, event)
	}
	return true, nil
}
