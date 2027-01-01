// Package comment keeps the comments of videos and posts. A new or edited comment waits
// for the content check, and until then only its author sees it. Replies make
// threads of one level: a reply to a reply belongs to the same thread.
package comment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment/commentdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// MaxLength is the longest comment in characters.
const MaxLength = 2000

// ErrNotFound means the comment does not exist or belongs to someone else.
var ErrNotFound = errors.New("comment not found")

// Status tells who sees a comment.
type Status string

// Statuses of a comment.
const (
	StatusModeration Status = "moderation"
	StatusReview     Status = "review"
	StatusPublished  Status = "published"
	StatusRejected   Status = "rejected"
	// StatusDeleted is an empty comment that only holds its replies.
	StatusDeleted Status = "deleted"
)

// Author is the user who wrote a comment.
type Author struct {
	ID          uuid.UUID
	DisplayName string
}

// Comment is a comment as the client sees it.
type Comment struct {
	ID       uuid.UUID
	ThreadID *uuid.UUID // the comment of the first level, nil for that one
	Author   Author
	Body     string
	Status   Status
	// IsDeleted means that the viewer may see only the replies. The comment has
	// no text and no author then.
	IsDeleted bool
	// ReplyToName is the author of the answered reply. It is nil in an answer to
	// the first comment of the thread.
	ReplyToName *string
	ReplyCount  int64 // only what everyone sees
	// HasOwnHiddenReplies tells that the viewer has replies here which are not
	// published.
	HasOwnHiddenReplies bool
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// Service manages comments.
type Service struct {
	pool *pgxpool.Pool
	q    *commentdb.Queries
}

// NewService returns a service that stores its data in pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: commentdb.New(pool)}
}

// List returns a page of the first-level comments of a video or a post the viewer may
// see, newest first, and the position of the next page.
func (s *Service) List(ctx context.Context, viewer video.Viewer, on Target, before *page.Position, limit int32) ([]Comment, *page.Position, error) {
	if err := on.check(ctx, s.pool, viewer); err != nil {
		return nil, nil, err
	}
	params := commentdb.ListThreadsParams{TargetID: on.ID(), ViewerID: viewer.ID, MaxRows: limit + 1}
	if before != nil {
		params.BeforeID, params.BeforeTime = &before.ID, &before.Time
	}
	rows, err := s.q.ListThreads(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list comments: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r commentdb.ListThreadsRow) page.Position {
		return page.Position{Time: r.CreatedAt, ID: r.ID}
	})
	comments := make([]Comment, 0, len(rows))
	for _, r := range rows {
		comments = append(comments, toComment(commentdb.GetCommentRow(r), viewer))
	}
	return comments, next, nil
}

// CheckTarget returns an error unless the viewer may see the target with its comments.
func (s *Service) CheckTarget(ctx context.Context, viewer video.Viewer, on Target) error {
	return on.check(ctx, s.pool, viewer)
}

// Get returns a first-level comment of the target, as List would show it.
func (s *Service) Get(ctx context.Context, viewer video.Viewer, on Target, id uuid.UUID) (Comment, error) {
	if err := on.check(ctx, s.pool, viewer); err != nil {
		return Comment{}, err
	}
	rows, err := s.q.ListThreads(ctx, commentdb.ListThreadsParams{TargetID: on.ID(), ViewerID: viewer.ID, ID: &id, MaxRows: 1})
	if err != nil {
		return Comment{}, fmt.Errorf("get thread: %w", err)
	}
	if len(rows) == 0 {
		return Comment{}, ErrNotFound
	}
	return toComment(commentdb.GetCommentRow(rows[0]), viewer), nil
}

// ListReplies returns a page of replies of a thread the viewer may see, oldest
// first, and the position of the next page.
func (s *Service) ListReplies(
	ctx context.Context, viewer video.Viewer, on Target, threadID uuid.UUID, after *page.Position, limit int32,
) ([]Comment, *page.Position, error) {
	if _, err := s.Get(ctx, viewer, on, threadID); err != nil {
		return nil, nil, err
	}
	params := commentdb.ListRepliesParams{ThreadID: threadID, ViewerID: viewer.ID, MaxRows: limit + 1}
	if after != nil {
		params.AfterID, params.AfterTime = &after.ID, &after.Time
	}
	rows, err := s.q.ListReplies(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list replies: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r commentdb.ListRepliesRow) page.Position {
		return page.Position{Time: r.CreatedAt, ID: r.ID}
	})
	replies := make([]Comment, 0, len(rows))
	for _, r := range rows {
		replies = append(replies, toComment(commentdb.GetCommentRow(r), viewer))
	}
	return replies, next, nil
}

// Add stores a comment of the viewer and asks to check it. With replyTo it is an
// answer to a published comment of the same target.
func (s *Service) Add(
	ctx context.Context, viewer video.Viewer, on Target, body string, replyTo *uuid.UUID,
) (Comment, error) {
	if viewer.ID == nil {
		return Comment{}, errors.New("viewer must be signed in")
	}
	body, err := clean(body)
	if err != nil {
		return Comment{}, err
	}
	var id uuid.UUID
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := on.check(ctx, tx, viewer); err != nil {
			return err
		}
		q := s.q.WithTx(tx)
		var threadID *uuid.UUID
		if replyTo != nil {
			id, err := lockReplyTarget(ctx, q, on, *replyTo)
			if err != nil {
				return err
			}
			threadID = &id
		}
		row, err := q.CreateComment(ctx, commentdb.CreateCommentParams{
			VideoID: on.VideoID, PostID: on.PostID, AuthorID: *viewer.ID, Body: body, ParentID: threadID, ReplyToID: replyTo,
		})
		if database.ForeignKeyViolation(err) != "" {
			return on.notFound() // deleted after the check
		}
		if err != nil {
			return fmt.Errorf("create comment: %w", err)
		}
		id = row.ID
		return submit(ctx, tx, row.ID, row.ContentVersion)
	})
	if err != nil {
		return Comment{}, err
	}
	return s.get(ctx, viewer, id)
}

// lockReplyTarget returns the thread of a comment that can be answered.
func lockReplyTarget(ctx context.Context, q *commentdb.Queries, on Target, id uuid.UUID) (uuid.UUID, error) {
	if err := q.LockThreadOf(ctx, id); err != nil {
		return uuid.Nil, fmt.Errorf("lock thread: %w", err)
	}
	threadID, err := q.LockReplyTarget(ctx, commentdb.LockReplyTargetParams{ID: id, TargetID: on.ID()})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock the answered comment: %w", err)
	}
	return threadID, nil
}

// Update changes the text of the viewer's own comment and hides it until the
// new text is checked.
func (s *Service) Update(ctx context.Context, viewer video.Viewer, id uuid.UUID, body string) (Comment, error) {
	body, err := clean(body)
	if err != nil {
		return Comment{}, err
	}
	err = s.changeOwn(ctx, viewer, id, func(tx pgx.Tx, q *commentdb.Queries, _ commentdb.LockOwnCommentRow) error {
		version, err := q.UpdateComment(ctx, commentdb.UpdateCommentParams{ID: id, Body: body})
		if err != nil {
			return fmt.Errorf("update comment: %w", err)
		}
		return submit(ctx, tx, id, version)
	})
	if err != nil {
		return Comment{}, err
	}
	return s.get(ctx, viewer, id)
}

// Delete removes the viewer's own comment. If it has replies, an empty comment
// holds them until the last one is deleted.
func (s *Service) Delete(ctx context.Context, viewer video.Viewer, id uuid.UUID) error {
	return s.changeOwn(ctx, viewer, id, func(_ pgx.Tx, q *commentdb.Queries, old commentdb.LockOwnCommentRow) error {
		deleted, err := q.DeleteComment(ctx, id)
		if err != nil {
			return fmt.Errorf("delete comment: %w", err)
		}
		if deleted == 0 {
			if err := q.EmptyComment(ctx, id); err != nil {
				return fmt.Errorf("empty comment: %w", err)
			}
		}
		if old.ParentID != nil {
			if err := q.DeleteEmptyThread(ctx, *old.ParentID); err != nil {
				return fmt.Errorf("delete empty thread: %w", err)
			}
		}
		return nil
	})
}

// changeOwn locks a comment of the viewer under a video or a post the viewer still
// may see and runs fn in the same transaction.
func (s *Service) changeOwn(ctx context.Context, viewer video.Viewer, id uuid.UUID,
	fn func(pgx.Tx, *commentdb.Queries, commentdb.LockOwnCommentRow) error,
) error {
	if viewer.ID == nil {
		return errors.New("viewer must be signed in")
	}
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockThreadOf(ctx, id); err != nil {
			return fmt.Errorf("lock thread: %w", err)
		}
		old, err := q.LockOwnComment(ctx, commentdb.LockOwnCommentParams{ID: id, AuthorID: *viewer.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock comment: %w", err)
		}
		if err := (Target{VideoID: old.VideoID, PostID: old.PostID}).check(ctx, tx, viewer); err != nil {
			return err
		}
		return fn(tx, q, old)
	})
}

func (s *Service) get(ctx context.Context, viewer video.Viewer, id uuid.UUID) (Comment, error) {
	row, err := s.q.GetComment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Comment{}, ErrNotFound
	}
	if err != nil {
		return Comment{}, fmt.Errorf("get comment: %w", err)
	}
	return toComment(row, viewer), nil
}

// submit asks the worker to check this version of the text.
func submit(ctx context.Context, tx pgx.Tx, id uuid.UUID, version int32) error {
	return outbox.Add(ctx, tx, outbox.CommentSubmitted, outbox.CommentEvent{CommentID: id, ContentVersion: version})
}

func clean(body string) (string, error) {
	body = strings.TrimSpace(body)
	var check validation.Checker
	check.Length("body", body, 1, MaxLength)
	return body, check.Err()
}

func toComment(r commentdb.GetCommentRow, viewer video.Viewer) Comment {
	c := Comment{
		ID:                  r.ID,
		ThreadID:            r.ParentID,
		ReplyToName:         r.ReplyToName,
		ReplyCount:          r.ReplyCount,
		HasOwnHiddenReplies: r.HasOwnHiddenReplies,
		CreatedAt:           r.CreatedAt,
	}
	status := Status(r.Status)
	isOwn := viewer.ID != nil && *viewer.ID == r.AuthorID
	if status != StatusPublished && (!isOwn || status == StatusDeleted) {
		// Nothing here may tell a hidden comment from a deleted one.
		c.IsDeleted, c.Status, c.UpdatedAt = true, StatusPublished, r.CreatedAt
		return c
	}
	c.Author = Author{ID: r.AuthorID, DisplayName: r.AuthorName}
	c.Body, c.Status, c.UpdatedAt = r.Body, status, r.UpdatedAt
	return c
}
