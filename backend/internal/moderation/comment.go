package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
)

// HandleComment checks the text of a new or edited comment. While the service
// does not work, an error is returned: the comment stays hidden and the event
// comes again.
func (c *Checker) HandleComment(ctx context.Context, payload json.RawMessage) error {
	var event outbox.CommentEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.CommentID == uuid.Nil {
		return errors.New("event has no comment")
	}
	log := c.logger.With("comment", event.CommentID, "version", event.ContentVersion)

	body, err := c.beginComment(ctx, event)
	if errors.Is(err, errStale) {
		log.Info("skip the check", "reason", err)
		return nil
	}
	if err != nil {
		return err
	}

	items := []Item{Text(labelComment, body)}
	result, err := c.send(ctx, "comment:"+event.CommentID.String(), event.ContentVersion, items, reasonComment)
	if errors.Is(err, ErrContent) {
		log.Error("the comment needs a moderator", "error", err)
		reason := reasonCommentNotChecked
		result = outcome{verdict: VerdictReview, reason: &reason, categories: []string{}, escalated: true}
	} else if err != nil {
		return fmt.Errorf("check comment %s: %w", event.CommentID, err)
	}

	err = c.finishComment(ctx, event, result)
	if errors.Is(err, errStale) {
		log.Info("ignore the verdict", "reason", err)
		return nil
	}
	if err != nil {
		return err
	}
	log.Info("comment checked", "verdict", result.verdict, "check", result.checkID, "categories", result.categories)
	return nil
}

// beginComment stores a pending check and returns the text to send.
func (c *Checker) beginComment(ctx context.Context, event outbox.CommentEvent) (string, error) {
	var body string
	err := c.currentComment(ctx, event, func(_ pgx.Tx, q *moderationdb.Queries, found moderationdb.LockCommentRow) error {
		body = found.Body
		if err := q.DropOutdatedCommentChecks(ctx, moderationdb.DropOutdatedCommentChecksParams{
			CommentID: event.CommentID, ContentVersion: event.ContentVersion,
		}); err != nil {
			return fmt.Errorf("drop outdated checks: %w", err)
		}
		if err := q.StartCommentCheck(ctx, moderationdb.StartCommentCheckParams{
			CommentID: event.CommentID, ContentVersion: event.ContentVersion,
		}); err != nil {
			return fmt.Errorf("start check: %w", err)
		}
		return nil
	})
	return body, err
}

func (c *Checker) finishComment(ctx context.Context, event outbox.CommentEvent, result outcome) error {
	status := comment.StatusReview
	switch result.verdict {
	case VerdictAllow:
		status = comment.StatusPublished
	case VerdictReject:
		status = comment.StatusRejected
	}
	return c.currentComment(ctx, event, func(tx pgx.Tx, q *moderationdb.Queries, found moderationdb.LockCommentRow) error {
		if err := q.FinishCommentCheck(ctx, moderationdb.FinishCommentCheckParams{
			CommentID: event.CommentID, ContentVersion: event.ContentVersion,
			Status: checkStatus(result.verdict), ExternalID: result.checkID, Reason: result.reason,
			Categories: result.categories, IsEscalated: result.escalated,
		}); err != nil {
			return fmt.Errorf("save the check: %w", err)
		}
		return setCommentStatus(ctx, tx, q, event.CommentID, found, status)
	})
}

// setCommentStatus saves the result and, when it is final, tells the
// notification module about it.
func setCommentStatus(
	ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, id uuid.UUID, c moderationdb.LockCommentRow, status comment.Status,
) error {
	if err := q.SetCommentStatus(ctx, moderationdb.SetCommentStatusParams{ID: id, Status: string(status)}); err != nil {
		return fmt.Errorf("save the comment status: %w", err)
	}
	if status == comment.StatusReview {
		return nil
	}
	return outbox.Add(ctx, tx, outbox.CommentChecked, outbox.CommentCheckedEvent{
		CommentID: id, ContentVersion: c.ContentVersion, IsPublished: status == comment.StatusPublished,
	})
}

// currentComment locks the comment and runs fn if this version still waits for
// a check.
func (c *Checker) currentComment(
	ctx context.Context, event outbox.CommentEvent,
	fn func(pgx.Tx, *moderationdb.Queries, moderationdb.LockCommentRow) error,
) error {
	return database.InTx(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		found, err := q.LockComment(ctx, event.CommentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStale // the comment, its video or its author is deleted
		}
		if err != nil {
			return fmt.Errorf("lock comment: %w", err)
		}
		if comment.Status(found.Status) != comment.StatusModeration || found.ContentVersion != event.ContentVersion {
			return errStale
		}
		return fn(tx, q, found)
	})
}
