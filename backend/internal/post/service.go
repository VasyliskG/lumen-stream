package post

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/post/postdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Service manages posts, their images and the votes in polls.
type Service struct {
	pool  *pgxpool.Pool
	q     *postdb.Queries
	files *storage.Storage
}

// NewService returns a service that stores its data in pool and the images in files.
func NewService(pool *pgxpool.Pool, files *storage.Storage) *Service {
	return &Service{pool: pool, q: postdb.New(pool), files: files}
}

// StartImage registers an image and returns a URL that accepts exactly the described
// file. It also drops the images that the author uploaded long ago and did not use.
func (s *Service) StartImage(ctx context.Context, ownerID uuid.UUID, contentType string, size int64) (UploadTarget, error) {
	var check validation.Checker
	if !slices.Contains([]string{"image/jpeg", "image/png", "image/webp"}, contentType) {
		check.Fail("contentType", "must be a JPEG, PNG or WebP image")
	}
	if size < 1 || size > maxImageSize {
		check.Fail("sizeBytes", fmt.Sprintf("must be between 1 and %d", maxImageSize))
	}
	if err := check.Err(); err != nil {
		return UploadTarget{}, err
	}
	target := UploadTarget{ExpiresAt: time.Now().Add(uploadTTL)}
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		channelID, err := ownChannel(ctx, q.GetOwnChannel, ownerID)
		if err != nil {
			return err
		}
		unused, err := q.DeleteUnusedImages(ctx, postdb.DeleteUnusedImagesParams{
			ChannelID: channelID, Before: time.Now().Add(-unusedImageAge),
		})
		if err != nil {
			return fmt.Errorf("delete unused images: %w", err)
		}
		if err := removeFiles(ctx, tx, unused); err != nil {
			return err
		}
		if target.ID, err = q.AddImage(ctx, channelID); err != nil {
			return fmt.Errorf("add image: %w", err)
		}
		return nil
	})
	if err != nil {
		return UploadTarget{}, err
	}
	target.URL, err = s.files.UploadURL(ctx, sourceKey(target.ID), contentType, size, uploadTTL)
	return target, err
}

// removeFiles asks the worker to delete the files of images.
func removeFiles(ctx context.Context, tx pgx.Tx, imageIDs []uuid.UUID) error {
	if len(imageIDs) == 0 {
		return nil
	}
	return outbox.Add(ctx, tx, outbox.PostImagesRemoved, outbox.PostImagesEvent{ImageIDs: imageIDs})
}

func ownChannel(
	ctx context.Context, get func(context.Context, uuid.UUID) (uuid.UUID, error), ownerID uuid.UUID,
) (uuid.UUID, error) {
	id, err := get(ctx, ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNoChannel
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("get channel: %w", err)
	}
	return id, nil
}

// Create stores a post and asks to check it.
func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, in Input) (Post, error) {
	if err := s.prepare(ctx, ownerID, &in); err != nil {
		return Post{}, err
	}
	var id uuid.UUID
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		channelID, err := ownChannel(ctx, q.GetOwnChannel, ownerID)
		if err != nil {
			return err
		}
		created, err := q.CreatePost(ctx, channelID)
		if err != nil {
			return fmt.Errorf("create post: %w", err)
		}
		id = created.ID
		return addVersion(ctx, tx, q, channelID, id, created.ContentVersion, in)
	})
	if err != nil {
		return Post{}, err
	}
	return s.Get(ctx, video.Viewer{ID: &ownerID}, id)
}

// Update stores a new version of the user's post. Others see the published one until the
// new one is approved.
func (s *Service) Update(ctx context.Context, ownerID, id uuid.UUID, in Input) (Post, error) {
	if err := s.prepare(ctx, ownerID, &in); err != nil {
		return Post{}, err
	}
	err := s.change(ctx, ownerID, id, func(tx pgx.Tx, q *postdb.Queries, old postdb.LockOwnPostRow) error {
		if old.PublishedAt != nil {
			options, err := q.GetOptions(ctx, postdb.GetOptionsParams{PostID: id, Version: old.ContentVersion})
			if err != nil {
				return fmt.Errorf("get options: %w", err)
			}
			if !slices.Equal(options, in.Options) {
				return ErrPollPublished
			}
		}
		version, err := q.SubmitVersion(ctx, id)
		if err != nil {
			return fmt.Errorf("save post: %w", err)
		}
		return addVersion(ctx, tx, q, old.ChannelID, id, version, in)
	})
	if err != nil {
		return Post{}, err
	}
	return s.Get(ctx, video.Viewer{ID: &ownerID}, id)
}

// prepare cleans the input and checks that the files of new images have come. The worker
// looks into them later.
func (s *Service) prepare(ctx context.Context, ownerID uuid.UUID, in *Input) error {
	if err := in.Clean(); err != nil {
		return err
	}
	added, err := s.q.ListNewImages(ctx, postdb.ListNewImagesParams{Ids: in.ImageIDs, OwnerID: ownerID})
	if err != nil {
		return fmt.Errorf("list new images: %w", err)
	}
	for _, id := range added {
		_, err := s.files.Size(ctx, sourceKey(id))
		if errors.Is(err, storage.ErrNotFound) {
			return ErrNotUploaded
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Clean checks the input without the database.
func (in *Input) Clean() error {
	var check validation.Checker
	in.Body = strings.TrimSpace(in.Body)
	check.Length("body", in.Body, 1, MaxLength)

	in.ImageIDs = append([]uuid.UUID{}, in.ImageIDs...)
	if len(in.ImageIDs) > MaxImages {
		check.Fail("imageIds", fmt.Sprintf("must have at most %d images", MaxImages))
	}
	if hasRepeats(in.ImageIDs) {
		check.Fail("imageIds", "must not repeat")
	}

	options := make([]string, 0, len(in.Options))
	for _, option := range in.Options {
		option = strings.TrimSpace(option)
		check.Line("options", option, 1, maxOption)
		options = append(options, option)
	}
	in.Options = options
	if n := len(options); n > 0 {
		if n < minOptions || n > maxOptions {
			check.Fail("options", fmt.Sprintf("must have %d to %d answers", minOptions, maxOptions))
		}
		if hasRepeats(options) {
			check.Fail("options", "must not repeat")
		}
		if len(in.ImageIDs) > 0 || in.VideoID != nil {
			check.Fail("options", "a poll cannot have images or a video")
		}
	}
	return check.Err()
}

func hasRepeats[T comparable](items []T) bool {
	for i, item := range items {
		if slices.Contains(items[:i], item) {
			return true
		}
	}
	return false
}

// addVersion stores the content of a new version and sends it to the worker.
func addVersion(
	ctx context.Context, tx pgx.Tx, q *postdb.Queries, channelID, id uuid.UUID, version int32, in Input,
) error {
	if in.VideoID != nil {
		isOwn, err := q.IsOwnVideo(ctx, postdb.IsOwnVideoParams{ID: *in.VideoID, ChannelID: channelID})
		if err != nil {
			return fmt.Errorf("find video: %w", err)
		}
		if !isOwn {
			return validation.Field("videoId", "must be a video of your channel")
		}
	}
	attached, err := q.AttachImages(ctx, postdb.AttachImagesParams{PostID: id, Ids: in.ImageIDs, ChannelID: channelID})
	if err != nil {
		return fmt.Errorf("attach images: %w", err)
	}
	if attached != int64(len(in.ImageIDs)) {
		return validation.Field("imageIds", "has an image that is not available")
	}
	err = q.AddVersion(ctx, postdb.AddVersionParams{
		PostID: id, Version: version, Body: in.Body, VideoID: in.VideoID, ImageIds: in.ImageIDs, Options: in.Options,
	})
	if database.ForeignKeyViolation(err) != "" {
		return validation.Field("videoId", "must be a video of your channel") // deleted after the check
	}
	if err != nil {
		return fmt.Errorf("save version: %w", err)
	}
	return outbox.Add(ctx, tx, outbox.PostSubmitted, outbox.PostEvent{PostID: id, ContentVersion: version})
}

// Delete removes the post with its comments, likes and votes. The worker deletes the
// images later.
func (s *Service) Delete(ctx context.Context, ownerID, id uuid.UUID) error {
	return s.change(ctx, ownerID, id, func(tx pgx.Tx, q *postdb.Queries, _ postdb.LockOwnPostRow) error {
		images, err := q.ListImagesOfPost(ctx, id)
		if err != nil {
			return fmt.Errorf("list images: %w", err)
		}
		if err := q.DeletePost(ctx, id); err != nil {
			return fmt.Errorf("delete post: %w", err)
		}
		return removeFiles(ctx, tx, images)
	})
}

// Pin shows the post first on the channel instead of another pinned one.
func (s *Service) Pin(ctx context.Context, ownerID, id uuid.UUID) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Parallel requests about two posts wait here, so only one post stays pinned.
		channelID, err := ownChannel(ctx, q.LockOwnChannel, ownerID)
		if errors.Is(err, ErrNoChannel) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		found, err := lockOwn(ctx, q, ownerID, id)
		if err != nil {
			return err
		}
		if found.PublishedVersion == nil {
			return ErrHidden
		}
		if err := q.Unpin(ctx, channelID); err != nil {
			return fmt.Errorf("unpin the other post: %w", err)
		}
		if err := q.SetPinned(ctx, postdb.SetPinnedParams{ID: id, IsPinned: true}); err != nil {
			return fmt.Errorf("pin post: %w", err)
		}
		return nil
	})
}

// Unpin returns the post to its place in the list.
func (s *Service) Unpin(ctx context.Context, ownerID, id uuid.UUID) error {
	return s.change(ctx, ownerID, id, func(_ pgx.Tx, q *postdb.Queries, _ postdb.LockOwnPostRow) error {
		if err := q.SetPinned(ctx, postdb.SetPinnedParams{ID: id, IsPinned: false}); err != nil {
			return fmt.Errorf("unpin post: %w", err)
		}
		return nil
	})
}

// change runs fn in a transaction that holds a lock on the user's post.
func (s *Service) change(
	ctx context.Context, ownerID, id uuid.UUID, fn func(pgx.Tx, *postdb.Queries, postdb.LockOwnPostRow) error,
) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		found, err := lockOwn(ctx, q, ownerID, id)
		if err != nil {
			return err
		}
		return fn(tx, q, found)
	})
}

func lockOwn(ctx context.Context, q *postdb.Queries, ownerID, id uuid.UUID) (postdb.LockOwnPostRow, error) {
	found, err := q.LockOwnPost(ctx, postdb.LockOwnPostParams{ID: id, OwnerID: ownerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return found, ErrNotFound
	}
	if err != nil {
		return found, fmt.Errorf("lock post: %w", err)
	}
	return found, nil
}

// measure
