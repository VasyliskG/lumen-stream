package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const (
	maxReasonChars = 1000
	// A moderator waits for the answer, so the limit is shorter than for checks.
	queueTimeout = 10 * time.Second
	// applyTimeout bounds the work that goes on after the moderator has left.
	applyTimeout = 10 * time.Second
)

// Errors that callers are expected to handle.
var (
	ErrCheckNotFound = errors.New("check not found")
	ErrNotInQueue    = errors.New("the content has changed or already has a decision")
	ErrUnavailable   = errors.New("the moderation service is unavailable")
)

// ContentType tells what a check is about.
type ContentType string

// Content that goes through moderation.
const (
	ContentVideo    ContentType = "video"
	ContentComment  ContentType = "comment"
	ContentChannel  ContentType = "channel"
	ContentPlaylist ContentType = "playlist"
)

// Author is the user who published the content.
type Author struct {
	ID          uuid.UUID
	DisplayName string
}

// LabeledText is a text part of the content, for example the title.
type LabeledText struct {
	Label string
	Text  string
}

// QueueFinding is a problem in the part of the content with this label.
type QueueFinding struct {
	Label       string
	Analyzer    string
	Category    string
	Confidence  float64
	Explanation string
}

// QueueItem is content that waits for a moderator.
type QueueItem struct {
	ID          uuid.UUID
	ContentType ContentType
	ContentID   uuid.UUID
	VideoID     *uuid.UUID // for a comment, the video above it; nil for names
	Author      Author
	Texts       []LabeledText
	FrameURLs   []string
	Findings    []QueueFinding
	Note        *string // why there was no automatic check
	CreatedAt   time.Time
}

// Queue shows moderators the content that waits for them and applies their
// decisions.
type Queue struct {
	pool   *pgxpool.Pool
	q      *moderationdb.Queries
	client *Client
	logger *slog.Logger
}

// NewQueue returns the queue of the platform. Without a client only the
// statistics work.
func NewQueue(pool *pgxpool.Pool, client *Client, logger *slog.Logger) *Queue {
	return &Queue{pool: pool, q: moderationdb.New(pool), client: client, logger: logger}
}

// List returns the content that waits for a decision, the oldest first, and the
// position of the next page. An empty category means any.
func (s *Queue) List(ctx context.Context, category string, after *page.Position, limit int32) ([]QueueItem, *page.Position, error) {
	var fields validation.Checker
	fields.Line("category", category, 0, 50)
	if err := fields.Err(); err != nil {
		return nil, nil, err
	}
	if s.client == nil {
		return nil, nil, ErrUnavailable
	}
	params := moderationdb.ListQueueParams{Category: category, MaxRows: limit + 1}
	if after != nil {
		params.AfterID, params.AfterTime = &after.ID, &after.Time
	}
	rows, err := s.q.ListQueue(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list queue: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r moderationdb.ListQueueRow) page.Position {
		return page.Position{Time: r.CreatedAt, ID: r.ID}
	})

	checks, err := s.details(ctx, rows)
	if err != nil {
		return nil, nil, err
	}
	items := make([]QueueItem, 0, len(rows))
	for _, r := range rows {
		item := toQueueItem(r)
		if r.ExternalID != nil {
			if check, ok := checks[*r.ExternalID]; ok {
				item.addDetails(check)
			} else {
				s.logger.Warn("the moderation service does not know a check", "check", r.ID, "external", *r.ExternalID)
			}
		}
		items = append(items, item)
	}
	return items, next, nil
}

// details asks the service about all checks of a page at once: the limit of
// requests is shared with the worker.
func (s *Queue) details(ctx context.Context, rows []moderationdb.ListQueueRow) (map[uuid.UUID]CheckDetails, error) {
	var ids []uuid.UUID
	for _, r := range rows {
		if r.ExternalID != nil {
			ids = append(ids, *r.ExternalID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	checks, err := s.client.List(ctx, ids)
	if err != nil {
		return nil, unavailable(ctx, s.logger, err)
	}
	return checks, nil
}

// unavailable hides the reason from the moderator and keeps it in the log.
func unavailable(ctx context.Context, logger *slog.Logger, err error) error {
	if !errors.Is(ctx.Err(), context.Canceled) { // otherwise the moderator has left, and nothing is broken
		logger.Error("moderation request failed", "error", err)
	}
	return ErrUnavailable
}

// toQueueItem describes the content with the data of the platform. The service
// replaces the texts with the ones it has checked.
func toQueueItem(r moderationdb.ListQueueRow) QueueItem {
	item := QueueItem{
		ID: r.ID, VideoID: r.VideoID,
		Author: Author{ID: r.AuthorID, DisplayName: r.AuthorName},
		Note:   r.Reason, CreatedAt: r.CreatedAt,
	}
	item.ContentType, item.ContentID = contentOf(r.VideoID, r.CommentID, r.ChannelID, r.PlaylistID)
	if item.ContentType == ContentComment {
		item.Texts = []LabeledText{{labelComment, r.Body}}
		return item
	}
	item.Texts = []LabeledText{{labelTitle, r.Title}}
	if r.Description != "" {
		item.Texts = append(item.Texts, LabeledText{labelDescription, r.Description})
	}
	if len(r.Tags) > 0 {
		item.Texts = append(item.Texts, LabeledText{labelTags, strings.Join(r.Tags, ", ")})
	}
	return item
}

// contentOf tells what a check is about. The row of a comment may have its video
// too, otherwise only one identifier is set.
func contentOf(videoID, commentID, channelID, playlistID *uuid.UUID) (ContentType, uuid.UUID) {
	switch {
	case commentID != nil:
		return ContentComment, *commentID
	case channelID != nil:
		return ContentChannel, *channelID
	case playlistID != nil:
		return ContentPlaylist, *playlistID
	default:
		return ContentVideo, *videoID
	}
}

func (item *QueueItem) addDetails(check CheckDetails) {
	item.Texts = nil
	labels := make(map[int]string, len(check.Items))
	for _, part := range check.Items {
		labels[part.Position] = part.Label
		if part.Text != nil {
			item.Texts = append(item.Texts, LabeledText{part.Label, *part.Text})
		}
		if part.ImageURL != nil {
			item.FrameURLs = append(item.FrameURLs, *part.ImageURL)
		}
	}
	for _, f := range check.Findings {
		item.Findings = append(item.Findings, QueueFinding{
			Label: labels[f.ItemPosition], Analyzer: f.Analyzer, Category: f.Category,
			Confidence: f.Confidence, Explanation: f.Explanation,
		})
	}
}

// Decide publishes or rejects the content of a check. The service gets the
// decision first, because it keeps the examples for training. If the next step
// fails, a repeated call finishes the work. When the service already has another
// decision, that one is applied, and the answer is ErrNotInQueue.
func (s *Queue) Decide(ctx context.Context, moderatorID, id uuid.UUID, outcome Verdict, reason string) error {
	wanted := Decision{Outcome: outcome, Reason: strings.TrimSpace(reason), ModeratorRef: moderatorID.String()}
	if err := wanted.clean(); err != nil {
		return err
	}
	if s.client == nil {
		return ErrUnavailable
	}
	// The service must not get a decision about content that is gone.
	check, err := s.q.GetCheck(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCheckNotFound
	}
	if err != nil {
		return fmt.Errorf("get check: %w", err)
	}
	if err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := lockWaiting(ctx, s.q.WithTx(tx), id, check)
		return err
	}); err != nil {
		return err
	}

	stored := wanted
	if check.ExternalID != nil {
		callCtx, cancel := context.WithTimeout(ctx, queueTimeout)
		defer cancel()
		stored, err = s.client.Decide(callCtx, *check.ExternalID, wanted)
		if errors.Is(err, errUnknownCheck) {
			// The content would wait forever, so the platform decides alone.
			s.logger.Warn("the decision is not saved in the moderation service", "check", id, "error", err)
			stored = wanted
		} else if err != nil {
			return unavailable(ctx, s.logger, err)
		}
	}
	// The service has the decision, so a closed browser must not stop the rest.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), applyTimeout)
	defer cancel()
	err = s.apply(ctx, id, check, stored, moderatorID)
	if stored != wanted && err == nil {
		return ErrNotInQueue
	}
	if errors.Is(err, ErrNotInQueue) && stored == wanted && check.ExternalID != nil {
		// A parallel request may have applied this decision from the service.
		current, readErr := s.q.GetCheck(ctx, id)
		if readErr == nil && current.Status == checkStatus(wanted.Outcome) {
			return nil
		}
	}
	return err
}

// clean checks the input and adds the default reason.
func (d *Decision) clean() error {
	var fields validation.Checker
	switch d.Outcome {
	case VerdictAllow:
		if d.Reason == "" {
			d.Reason = reasonAllowed
		}
	case VerdictReject:
	default:
		fields.Fail("outcome", "must be allow or reject")
	}
	fields.Length("reason", d.Reason, 1, maxReasonChars)
	return fields.Err()
}

// setVerdict saves the result of a check in the content that was locked for it.
type setVerdict func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict) error

// lockWaiting locks the content and returns ErrNotInQueue unless this check
// still waits for a moderator. The worker and the authors lock the content
// before they change its checks, so the lock protects the check too.
func lockWaiting(
	ctx context.Context, q *moderationdb.Queries, id uuid.UUID, check moderationdb.GetCheckRow,
) (setVerdict, error) {
	isWaiting, set, err := lockContent(ctx, q, check)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCheckNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock content: %w", err)
	}
	locked, err := q.GetCheck(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get locked check: %w", err)
	}
	if !isWaiting || locked.Status != checkReview {
		return nil, ErrNotInQueue
	}
	return set, nil
}

// lockContent locks what the check is about and tells whether the checked
// version waits for a moderator.
func lockContent(
	ctx context.Context, q *moderationdb.Queries, check moderationdb.GetCheckRow,
) (isWaiting bool, set setVerdict, err error) {
	version := check.ContentVersion
	kind, id := contentOf(check.VideoID, check.CommentID, check.ChannelID, check.PlaylistID)
	switch kind {
	case ContentComment:
		found, err := q.LockComment(ctx, id)
		return comment.Status(found.Status) == comment.StatusReview && found.ContentVersion == version,
			func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict) error {
				status := comment.StatusRejected
				if verdict == VerdictAllow {
					status = comment.StatusPublished
				}
				return setCommentStatus(ctx, tx, q, id, found, status)
			}, err
	case ContentChannel:
		found, err := q.LockChannel(ctx, id)
		return channel.Status(found.Status) == channel.StatusReview && found.ContentVersion == version,
			func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict) error {
				return setChannelVerdict(ctx, tx, q, outbox.ChannelEvent{ChannelID: id, ContentVersion: version}, verdict)
			}, err
	case ContentPlaylist:
		found, err := q.LockPlaylist(ctx, id)
		return playlist.Status(found.Status) == playlist.StatusReview && found.ContentVersion == version,
			func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict) error {
				return setPlaylistVerdict(ctx, tx, q, outbox.PlaylistEvent{PlaylistID: id, ContentVersion: version}, verdict)
			}, err
	default:
		found, err := q.LockVideo(ctx, id)
		return video.Status(found.Status) == video.StatusReview && found.ContentVersion == version,
			func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict) error {
				status := video.StatusRejected
				if verdict == VerdictAllow {
					status = video.StatusPublished
				}
				return setVideoStatus(ctx, tx, q, id, found, status)
			}, err
	}
}

func (s *Queue) apply(
	ctx context.Context, id uuid.UUID, check moderationdb.GetCheckRow, decision Decision, appliedBy uuid.UUID,
) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		set, err := lockWaiting(ctx, q, id, check)
		if err != nil {
			return err
		}
		if err := q.DecideCheck(ctx, moderationdb.DecideCheckParams{
			ID: id, Status: checkStatus(decision.Outcome), Reason: &decision.Reason,
		}); err != nil {
			return fmt.Errorf("save the decision: %w", err)
		}
		if err := set(ctx, tx, q, decision.Outcome); err != nil {
			return err
		}
		return addAudit(ctx, q, id, check, decision, appliedBy)
	})
}

// addAudit names the moderator who made the decision. Another one may have
// finished the work after a failure.
func addAudit(
	ctx context.Context, q *moderationdb.Queries, id uuid.UUID, check moderationdb.GetCheckRow,
	decision Decision, appliedBy uuid.UUID,
) error {
	details, err := json.Marshal(struct {
		CheckID        uuid.UUID `json:"checkId"`
		ContentVersion int32     `json:"contentVersion"`
		Outcome        Verdict   `json:"outcome"`
		Reason         string    `json:"reason"`
		ModeratorRef   string    `json:"moderatorRef"`
		AppliedBy      uuid.UUID `json:"appliedBy"`
	}{id, check.ContentVersion, decision.Outcome, decision.Reason, decision.ModeratorRef, appliedBy})
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	entry := moderationdb.AddAuditEntryParams{Action: "moderation.decide", Details: details}
	// The reference is not ours if the decision came to the service another way.
	if moderatorID, err := uuid.Parse(decision.ModeratorRef); err == nil {
		entry.ActorID = &moderatorID
	}
	kind, contentID := contentOf(check.VideoID, check.CommentID, check.ChannelID, check.PlaylistID)
	entry.TargetType, entry.TargetID = string(kind), contentID.String()
	if err := q.AddAuditEntry(ctx, entry); err != nil {
		return fmt.Errorf("add audit entry: %w", err)
	}
	return nil
}

// CategoryCount tells how many checks have a finding of the category.
type CategoryCount struct {
	Category string
	Checks   int64
}

// Stats describes the work of moderation since some moment. Allowed and Rejected
// are automatic verdicts, Escalated went to moderators. Confirmed and Dismissed
// are their decisions: the content was rejected or published.
type Stats struct {
	Allowed    int64
	Rejected   int64
	Escalated  int64
	Confirmed  int64
	Dismissed  int64
	Categories []CategoryCount
}

// Stats counts the checks and decisions of the last days.
func (s *Queue) Stats(ctx context.Context, days int) (Stats, error) {
	since := time.Now().AddDate(0, 0, -days)
	row, err := s.q.CountChecks(ctx, since)
	if err != nil {
		return Stats{}, fmt.Errorf("count checks: %w", err)
	}
	categories, err := s.q.CountCategories(ctx, since)
	if err != nil {
		return Stats{}, fmt.Errorf("count categories: %w", err)
	}
	stats := Stats{
		Allowed: row.Allowed, Rejected: row.Rejected, Escalated: row.Escalated,
		Confirmed: row.Confirmed, Dismissed: row.Dismissed,
	}
	for _, c := range categories {
		stats.Categories = append(stats.Categories, CategoryCount(c))
	}
	return stats, nil
}
