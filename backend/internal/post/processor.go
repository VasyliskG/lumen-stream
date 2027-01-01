package post

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/media"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/post/postdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
)

// Groups of the consumers in the worker.
const (
	GroupImages  = "post-images"
	GroupCleanup = "file-cleanup"
)

// Processor converts the images of posts and deletes the files that no post needs. It
// runs in the worker, because files from users are opened only there.
type Processor struct {
	pool   *pgxpool.Pool
	q      *postdb.Queries
	files  *storage.Storage
	logger *slog.Logger
}

// NewProcessor returns a processor for the worker.
func NewProcessor(pool *pgxpool.Pool, files *storage.Storage, logger *slog.Logger) *Processor {
	return &Processor{pool: pool, q: postdb.New(pool), files: files, logger: logger}
}

// Source describes the posts that wait for their images, so that the outbox can repeat
// lost events.
func Source() outbox.Source {
	return outbox.NewSource(GroupImages, func(ctx context.Context, tx pgx.Tx) ([]outbox.PostEvent, error) {
		rows, err := postdb.New(tx).ListUnprocessed(ctx)
		if err != nil {
			return nil, fmt.Errorf("list unprocessed posts: %w", err)
		}
		events := make([]outbox.PostEvent, 0, len(rows))
		for _, r := range rows {
			events = append(events, outbox.PostEvent{PostID: r.ID, ContentVersion: r.ContentVersion})
		}
		return events, nil
	}, outbox.PostSubmitted)
}

// HandleSubmitted converts the new images of a version and sends it to the check. A post
// without new images goes on at once.
func (p *Processor) HandleSubmitted(ctx context.Context, payload json.RawMessage) error {
	var event outbox.PostEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.PostID == uuid.Nil {
		return errors.New("event has no post")
	}
	found, err := p.q.GetForProcessing(ctx, event.PostID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // deleted
	}
	if err != nil {
		return fmt.Errorf("get post: %w", err)
	}
	if Status(found.Status) != StatusProcessing || found.ContentVersion != event.ContentVersion {
		return nil // processed already or edited again
	}
	status := StatusModeration
	for _, id := range found.ImageIds {
		err := p.convert(ctx, id)
		if errors.Is(err, media.ErrNotImage) {
			p.logger.InfoContext(ctx, "an image of a post is refused", "post", event.PostID, "image", id, "error", err)
			status = StatusFailed
			break
		}
		if err != nil {
			return fmt.Errorf("convert image %s: %w", id, err)
		}
	}
	return p.finish(ctx, event, status)
}

// convert makes the image that viewers get and deletes the file of the author.
func (p *Processor) convert(ctx context.Context, id uuid.UUID) error {
	isDone, err := p.isConverted(ctx, id)
	if err != nil || isDone {
		return err
	}
	// With this prefix video.CleanTemp finds the directory after a crash.
	dir, err := os.MkdirTemp("", "lumen-video-image-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	source, result := filepath.Join(dir, "source"), filepath.Join(dir, "result")

	err = p.files.Download(ctx, sourceKey(id), source)
	if errors.Is(err, storage.ErrNotFound) {
		// Another worker may have finished this image in the meantime.
		if isDone, err := p.isConverted(ctx, id); err != nil || isDone {
			return err
		}
		return fmt.Errorf("%w: the file is gone", media.ErrNotImage)
	}
	if err != nil {
		return err
	}
	width, height, err := media.ConvertImage(ctx, source, result)
	if err != nil {
		return err
	}
	if err := p.files.Upload(ctx, ImageKey(id), result, "image/jpeg"); err != nil {
		return err
	}
	n, err := p.q.SaveImage(ctx, postdb.SaveImageParams{
		ID: id, Width: int32(width), Height: int32(height), //nolint:gosec // at most 1600
	})
	if err != nil {
		return fmt.Errorf("save image: %w", err)
	}
	if n == 0 {
		return p.files.DeletePrefix(ctx, filePrefix(id)) // the post was deleted during the work
	}
	return p.files.Delete(ctx, sourceKey(id))
}

// isConverted is also true for an image that is deleted: there is nothing to do.
func (p *Processor) isConverted(ctx context.Context, id uuid.UUID) (bool, error) {
	size, err := p.q.GetImageSize(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("get image: %w", err)
	}
	return size.Width != nil, nil
}

func (p *Processor) finish(ctx context.Context, event outbox.PostEvent, status Status) error {
	return database.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := p.q.WithTx(tx)
		found, err := q.LockPost(ctx, event.PostID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock post: %w", err)
		}
		if Status(found.Status) != StatusProcessing || found.ContentVersion != event.ContentVersion {
			return nil
		}
		if err := q.SetStatus(ctx, postdb.SetStatusParams{ID: event.PostID, Status: string(status)}); err != nil {
			return fmt.Errorf("save status: %w", err)
		}
		if status == StatusFailed {
			return outbox.Add(ctx, tx, outbox.PostChecked, outbox.PostCheckedEvent{
				PostID: event.PostID, ContentVersion: event.ContentVersion, Status: string(status),
			})
		}
		return outbox.Add(ctx, tx, outbox.PostReady, event)
	})
}

// HandleChecked deletes the versions that nobody can see any more, with their images.
func (p *Processor) HandleChecked(ctx context.Context, payload json.RawMessage) error {
	var event outbox.PostCheckedEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.PostID == uuid.Nil {
		return errors.New("event has no post")
	}
	return database.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := p.q.WithTx(tx)
		// An edit locks the post too, so it cannot take an image that is being deleted.
		if _, err := q.LockPost(ctx, event.PostID); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return fmt.Errorf("lock post: %w", err)
		}
		if err := q.DeleteOldVersions(ctx, event.PostID); err != nil {
			return fmt.Errorf("delete old versions: %w", err)
		}
		images, err := q.ListDroppedImages(ctx, event.PostID)
		if err != nil {
			return fmt.Errorf("list dropped images: %w", err)
		}
		if len(images) == 0 {
			return nil
		}
		if err := q.DeleteImages(ctx, images); err != nil {
			return fmt.Errorf("delete images: %w", err)
		}
		return removeFiles(ctx, tx, images)
	})
}

// HandleImagesRemoved deletes the files of images.
func (p *Processor) HandleImagesRemoved(ctx context.Context, payload json.RawMessage) error {
	var event outbox.PostImagesEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	for _, id := range event.ImageIDs {
		if id == uuid.Nil {
			return errors.New("event has an empty image")
		}
		if err := p.files.DeletePrefix(ctx, filePrefix(id)); err != nil {
			return err
		}
	}
	return nil
}
