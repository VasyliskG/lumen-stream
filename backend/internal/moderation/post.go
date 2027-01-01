package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
)

// HandlePost checks the text, the answers of the poll and all images of a post together.
// Until the verdict others see the approved version, or nothing.
func (c *Checker) HandlePost(ctx context.Context, payload json.RawMessage) error {
	var event outbox.PostEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.PostID == uuid.Nil {
		return errors.New("event has no post")
	}
	version := nameTarget{postID: &event.PostID, version: event.ContentVersion}
	return c.checkTexts(ctx, submission{
		kind: ContentPost, id: event.PostID, version: event.ContentVersion, reasons: postReasons,
		begin: func(ctx context.Context) ([]Item, error) {
			var content moderationdb.GetPostVersionRow
			err := c.currentPost(ctx, event, func(_ pgx.Tx, q *moderationdb.Queries, _ moderationdb.LockPostRow) error {
				var err error
				content, err = q.GetPostVersion(ctx, moderationdb.GetPostVersionParams{
					PostID: event.PostID, Version: event.ContentVersion,
				})
				if err != nil {
					return fmt.Errorf("read post: %w", err)
				}
				return version.start(ctx, q)
			})
			if err != nil {
				return nil, err
			}
			return c.postItems(ctx, content)
		},
		finish: func(ctx context.Context, result outcome) error {
			return c.currentPost(ctx, event, func(tx pgx.Tx, q *moderationdb.Queries, found moderationdb.LockPostRow) error {
				result, err := version.finish(ctx, q, result)
				if err != nil {
					return err
				}
				return setPostVerdict(ctx, tx, q, event.PostID, found, event.ContentVersion, result.verdict, false)
			})
		},
	})
}

// postItems loads the images, so it runs outside of a transaction.
func (c *Checker) postItems(ctx context.Context, content moderationdb.GetPostVersionRow) ([]Item, error) {
	items := []Item{Text(labelPost, content.Body)}
	for _, option := range content.Options {
		items = append(items, Text(labelOption, option))
	}
	if len(content.ImageIds) == 0 {
		return items, nil
	}
	dir, err := os.MkdirTemp("", "lumen-post-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for _, id := range content.ImageIds {
		data, err := c.load(ctx, post.ImageKey(id), dir)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, errStale // the post was deleted or edited in the meantime
		}
		if err != nil {
			return nil, err
		}
		items = append(items, Image(labelImage, data))
	}
	return items, nil
}

// setPostVerdict shows the version to everyone, or hides it and tells the author. It
// runs while the post is locked, and found is its state before the verdict.
func setPostVerdict(
	ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, id uuid.UUID, found moderationdb.LockPostRow,
	version int32, verdict Verdict, isAppeal bool,
) error {
	event := outbox.PostCheckedEvent{PostID: id, ContentVersion: version, IsAppeal: isAppeal}
	switch verdict {
	case VerdictAllow:
		if err := q.ApprovePost(ctx, id); err != nil {
			return fmt.Errorf("approve the post: %w", err)
		}
		event.Status, event.IsFirstPublication = string(post.StatusPublished), found.PublishedAt == nil
	case VerdictReject:
		if err := q.RejectPost(ctx, moderationdb.RejectPostParams{ID: id, Version: version}); err != nil {
			return fmt.Errorf("reject the post: %w", err)
		}
		event.Status = string(post.StatusRejected)
	default:
		if err := q.SetPostStatus(ctx, moderationdb.SetPostStatusParams{ID: id, Status: string(post.StatusReview)}); err != nil {
			return fmt.Errorf("save the post status: %w", err)
		}
		return nil
	}
	return outbox.Add(ctx, tx, outbox.PostChecked, event)
}

// currentPost locks the post and runs fn if this version still waits for a check.
func (c *Checker) currentPost(
	ctx context.Context, event outbox.PostEvent,
	fn func(pgx.Tx, *moderationdb.Queries, moderationdb.LockPostRow) error,
) error {
	return database.InTx(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		found, err := q.LockPost(ctx, event.PostID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStale
		}
		if err != nil {
			return fmt.Errorf("lock post: %w", err)
		}
		if post.Status(found.Status) != post.StatusModeration || found.ContentVersion != event.ContentVersion {
			return errStale
		}
		return fn(tx, q, found)
	})
}
