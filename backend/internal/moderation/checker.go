package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Labels of the items in a check.
const (
	labelTitle       = "title"
	labelDescription = "description"
	labelTags        = "tags"
	labelFrame       = "frame"
	labelAudio       = "audio"
	labelComment     = "comment"
	labelSubtitles   = "subtitles"
	labelPost        = "post"
	labelOption      = "option"
	labelImage       = "image"
)

// Statuses of content_checks.
const (
	checkAllowed  = "allowed"
	checkReview   = "review"
	checkRejected = "rejected"
)

// errStale means that the version is checked already, replaced or deleted.
var errStale = errors.New("the check is no longer needed")

// Checker decides whether videos, comments, posts, names and subtitles may be published.
type Checker struct {
	pool   *pgxpool.Pool
	q      *moderationdb.Queries
	files  *storage.Storage
	client *Client
	logger *slog.Logger
	// hearPause is shorter in the tests.
	hearPause time.Duration
}

// NewChecker returns a checker for the worker.
func NewChecker(pool *pgxpool.Pool, files *storage.Storage, client *Client, logger *slog.Logger) *Checker {
	return &Checker{
		pool: pool, q: moderationdb.New(pool), files: files, client: client, logger: logger, hearPause: hearPause,
	}
}

// HandleVideo checks a new video or a video with new texts. While the service
// does not work, an error is returned: the video stays hidden and the event
// comes again.
func (c *Checker) HandleVideo(ctx context.Context, payload json.RawMessage) error {
	var event outbox.VideoEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.VideoID == uuid.Nil {
		return errors.New("event has no video")
	}
	log := c.logger.With("video", event.VideoID, "version", event.ContentVersion)

	content, err := c.begin(ctx, event)
	if errors.Is(err, errStale) {
		log.InfoContext(ctx, "skip the check", "reason", err)
		return nil
	}
	if err != nil {
		return err
	}

	result, err := c.checkSeen(ctx, event, content, log)
	if err != nil {
		return err
	}
	// The sound is as constant as the frames and goes with them. A rejected video does
	// not need it.
	if content.withFrames && result.verdict != VerdictReject {
		excerpts, err := c.excerpts(ctx, event.VideoID)
		if err != nil {
			return err
		}
		if len(excerpts) > 0 {
			return c.queueAudio(ctx, event, log)
		}
	}
	return c.conclude(ctx, event, result, log)
}

// checkSeen asks about everything except the sound. A repeated call gets the first
// result from the service.
func (c *Checker) checkSeen(ctx context.Context, event outbox.VideoEvent, v content, log *slog.Logger) (outcome, error) {
	result, err := c.check(ctx, event, v)
	if errors.Is(err, ErrContent) {
		log.ErrorContext(ctx, "the video needs a moderator", "error", err)
		return notChecked(videoReasons), nil
	}
	if err != nil {
		return outcome{}, fmt.Errorf("check video %s: %w", event.VideoID, err)
	}
	return result, nil
}

// conclude applies the result to the video.
func (c *Checker) conclude(ctx context.Context, event outbox.VideoEvent, result outcome, log *slog.Logger) error {
	err := c.finish(ctx, event, result)
	if errors.Is(err, errStale) {
		log.InfoContext(ctx, "ignore the verdict", "reason", err)
		return nil
	}
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "video checked", "verdict", result.verdict, "check", result.checkID, "categories", result.categories)
	return nil
}

type content struct {
	title, description string
	tags               []string
	withFrames         bool
}

type outcome struct {
	verdict    Verdict
	checkID    *uuid.UUID
	reason     *string
	categories []string // sorted, each one once
	escalated  bool     // a moderator has to decide
	// isPlatformReview means that the platform wants a moderator, not the service.
	isPlatformReview bool
	transcript       *Transcript // only for sound
}

// begin stores a pending check and returns what to send.
func (c *Checker) begin(ctx context.Context, event outbox.VideoEvent) (content, error) {
	var found content
	err := c.current(ctx, event, func(_ pgx.Tx, q *moderationdb.Queries, v moderationdb.LockVideoRow) error {
		reported, err := q.GetReportedVersion(ctx, moderationdb.GetReportedVersionParams{VideoID: &event.VideoID})
		if err != nil {
			return fmt.Errorf("get the reported version: %w", err)
		}
		row, err := q.GetContext(ctx, moderationdb.GetContextParams{VideoID: event.VideoID, ReportedVersion: reported})
		if err != nil {
			return fmt.Errorf("read video: %w", err)
		}
		found = content{
			title: v.Title, description: v.Description, tags: row.Tags,
			// The frames never change after processing, so one approval is enough.
			// Before it they go with every version. Otherwise a new title would
			// publish a video whose frames were rejected or not checked yet. A
			// rejection because of reports cancels the earlier approvals.
			withFrames: !row.WasAllowed,
		}
		if err := q.DropOutdatedChecks(ctx, moderationdb.DropOutdatedChecksParams{
			VideoID: event.VideoID, ContentVersion: event.ContentVersion,
		}); err != nil {
			return fmt.Errorf("drop outdated checks: %w", err)
		}
		if err := q.StartCheck(ctx, moderationdb.StartCheckParams{
			VideoID: event.VideoID, ContentVersion: event.ContentVersion,
		}); err != nil {
			return fmt.Errorf("start check: %w", err)
		}
		return nil
	})
	return found, err
}

func (c *Checker) check(ctx context.Context, event outbox.VideoEvent, v content) (outcome, error) {
	items := []Item{Text(labelTitle, v.title)}
	if v.description != "" {
		items = append(items, Text(labelDescription, v.description))
	}
	if len(v.tags) > 0 {
		items = append(items, Text(labelTags, strings.Join(v.tags, ", ")))
	}
	if v.withFrames {
		frames, err := c.frames(ctx, event.VideoID)
		if err != nil {
			return outcome{}, err
		}
		items = append(items, frames...)
	}

	return c.send(ctx, "video:"+event.VideoID.String(), event.ContentVersion, items, videoReasons)
}

// send asks the service about one version of the content.
func (c *Checker) send(
	ctx context.Context, reference string, version int32, items []Item, texts reasons,
) (outcome, error) {
	return c.sendAs(ctx, fmt.Sprintf("%s:%d", reference, version), reference, items, texts)
}

// sendAs is send with an own idempotency key.
func (c *Checker) sendAs(ctx context.Context, key, reference string, items []Item, texts reasons) (outcome, error) {
	check, err := c.client.Check(ctx, key, reference, items)
	if err != nil {
		return outcome{}, err
	}
	result := outcome{
		verdict: check.Verdict, checkID: &check.ID,
		categories: make([]string, 0, len(check.Findings)), escalated: check.Verdict == VerdictReview,
		transcript: check.Transcript,
	}
	for _, f := range check.Findings {
		result.categories = append(result.categories, f.Category)
	}
	slices.Sort(result.categories)
	result.categories = slices.Compact(result.categories)
	if check.Decision != nil {
		result.verdict = check.Decision.Outcome
	}
	if result.verdict == VerdictReject {
		reason := rejectReason(check, items, texts)
		result.reason = &reason
	}
	return result, nil
}

// frames loads the samples that the video module made during processing.
func (c *Checker) frames(ctx context.Context, id uuid.UUID) ([]Item, error) {
	keys, err := c.files.Keys(ctx, video.FilePrefix(id)+"frames/")
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: the video has no frames", ErrContent)
	}
	dir, err := os.MkdirTemp("", "lumen-frames-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	items := make([]Item, 0, len(keys))
	for _, key := range keys {
		data, err := c.load(ctx, key, dir)
		if err != nil {
			return nil, err
		}
		items = append(items, Image(labelFrame, data))
	}
	return items, nil
}

// load reads a file of the video through the temporary directory.
func (c *Checker) load(ctx context.Context, key, dir string) ([]byte, error) {
	size, err := c.files.Size(ctx, key)
	if err != nil {
		return nil, err
	}
	if size > maxImageSize {
		return nil, fmt.Errorf("%w: %s has %d bytes", ErrContent, key, size)
	}
	path := filepath.Join(dir, "part")
	if err := c.files.Download(ctx, key, path); err != nil {
		return nil, err
	}
	return os.ReadFile(path) //nolint:gosec // our own temporary file
}

func (c *Checker) finish(ctx context.Context, event outbox.VideoEvent, result outcome) error {
	return c.current(ctx, event, func(tx pgx.Tx, q *moderationdb.Queries, v moderationdb.LockVideoRow) error {
		result, err := settle(ctx, q, target{videoID: &event.VideoID}, event.ContentVersion, result)
		if err != nil {
			return err
		}
		videoStatus := video.StatusReview
		switch result.verdict {
		case VerdictAllow:
			videoStatus = video.StatusPublished
		case VerdictReject:
			videoStatus = video.StatusRejected
		}
		if err := q.FinishCheck(ctx, moderationdb.FinishCheckParams{
			VideoID: event.VideoID, ContentVersion: event.ContentVersion,
			Status: checkStatus(result.verdict), ExternalID: result.checkID, Reason: result.reason,
			Categories: result.categories, IsEscalated: result.escalated,
			IsPlatformReview: result.isPlatformReview,
		}); err != nil {
			return fmt.Errorf("save the check: %w", err)
		}
		return setVideoStatus(ctx, tx, q, event.VideoID, v, videoStatus, false)
	})
}

// setVideoStatus saves the result and tells the notification module about it. A
// verdict and a decision of a moderator both come here, so the author cannot
// tell them apart.
func setVideoStatus(
	ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, id uuid.UUID, v moderationdb.LockVideoRow, status video.Status,
	isAppeal bool,
) error {
	if err := q.SetVideoStatus(ctx, moderationdb.SetVideoStatusParams{ID: id, Status: string(status)}); err != nil {
		return fmt.Errorf("save the video status: %w", err)
	}
	return outbox.AddVideoStatus(ctx, tx, outbox.VideoStatusEvent{
		VideoID: id, ContentVersion: v.ContentVersion, Status: string(status),
		IsFirstPublication: status == video.StatusPublished && v.PublishedAt == nil,
		IsAppeal:           isAppeal,
	})
}

func checkStatus(verdict Verdict) string {
	switch verdict {
	case VerdictAllow:
		return checkAllowed
	case VerdictReject:
		return checkRejected
	default:
		return checkReview
	}
}

// current locks the video and runs fn if this version still waits for a check.
func (c *Checker) current(
	ctx context.Context, event outbox.VideoEvent,
	fn func(pgx.Tx, *moderationdb.Queries, moderationdb.LockVideoRow) error,
) error {
	return database.InTx(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		v, err := q.LockVideo(ctx, event.VideoID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStale
		}
		if err != nil {
			return fmt.Errorf("lock video: %w", err)
		}
		if video.Status(v.Status) != video.StatusModeration || v.ContentVersion != event.ContentVersion {
			return errStale
		}
		return fn(tx, q, v)
	})
}
