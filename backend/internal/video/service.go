package video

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
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video/videodb"
)

const (
	maxTags      = 15
	thumbnailTTL = time.Hour
)

// Service manages the videos of authors.
type Service struct {
	pool  *pgxpool.Pool
	q     *videodb.Queries
	files *storage.Storage
}

// NewService returns a service that keeps data in pool and files in files.
func NewService(pool *pgxpool.Pool, files *storage.Storage) *Service {
	return &Service{pool: pool, q: videodb.New(pool), files: files}
}

// SourceKey is where the uploaded file of a video is stored. All files of a
// video share the prefix, and a new upload replaces the previous one.
func SourceKey(id uuid.UUID) string {
	return FilePrefix(id) + "source"
}

// FilePrefix is common for all files of a video.
func FilePrefix(id uuid.UUID) string {
	return "videos/" + id.String() + "/"
}

// AudioPrefix is common for the excerpts of the sound that moderation listens to.
func AudioPrefix(id uuid.UUID) string {
	return FilePrefix(id) + "audio/"
}

// AudioKey names an excerpt by its start in milliseconds. The keys of a video sort in
// the order of time.
func AudioKey(id uuid.UUID, start time.Duration) string {
	return fmt.Sprintf("%s%08d.wav", AudioPrefix(id), start.Milliseconds())
}

// Create adds a video to the channel of the user.
func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, in Input) (Video, error) {
	in, err := clean(in)
	if err != nil {
		return Video{}, err
	}
	var id uuid.UUID
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		id, err = q.CreateVideo(ctx, videodb.CreateVideoParams{
			OwnerID: ownerID, CategoryID: in.CategoryID, Title: in.Title, Description: in.Description,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoChannel
		}
		if err != nil {
			return saveError(err)
		}
		return setTags(ctx, q, id, in.Tags)
	})
	if err != nil {
		return Video{}, err
	}
	return s.Get(ctx, ownerID, id)
}

// Get returns a video of the user in any status.
func (s *Service) Get(ctx context.Context, ownerID, id uuid.UUID) (Video, error) {
	row, err := s.q.GetOwnVideo(ctx, videodb.GetOwnVideoParams{ID: id, OwnerID: ownerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Video{}, ErrNotFound
	}
	if err != nil {
		return Video{}, fmt.Errorf("get video: %w", err)
	}
	return s.toVideo(ctx, row)
}

// Filter selects a page of videos, newest first.
type Filter struct {
	Status Status // empty means any
	Before *page.Position
	Limit  int32
}

// List returns a page of the user's videos and the position of the next one.
func (s *Service) List(ctx context.Context, ownerID uuid.UUID, f Filter) ([]Video, *page.Position, error) {
	params := videodb.ListOwnVideosParams{OwnerID: ownerID, Status: string(f.Status), MaxRows: f.Limit + 1}
	if f.Before != nil {
		params.BeforeID, params.BeforeTime = &f.Before.ID, &f.Before.Time
	}
	rows, err := s.q.ListOwnVideos(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list videos: %w", err)
	}
	rows, next := page.Cut(rows, f.Limit, func(r videodb.ListOwnVideosRow) page.Position {
		return page.Position{Time: r.CreatedAt, ID: r.ID}
	})
	videos := make([]Video, 0, len(rows))
	for _, r := range rows {
		v, err := s.toVideo(ctx, videodb.GetOwnVideoRow(r))
		if err != nil {
			return nil, nil, err
		}
		videos = append(videos, v)
	}
	return videos, next, nil
}

// Update changes the description of a video. New texts are checked again
// before the public sees them, so a processed video returns to moderation.
func (s *Service) Update(ctx context.Context, ownerID, id uuid.UUID, in Input) (Video, error) {
	in, err := clean(in)
	if err != nil {
		return Video{}, err
	}
	err = s.change(ctx, ownerID, id, func(tx pgx.Tx, q *videodb.Queries, v videodb.LockOwnVideoRow) error {
		tags, err := q.ListTags(ctx, id)
		if err != nil {
			return fmt.Errorf("list tags: %w", err)
		}
		slices.Sort(tags)
		textChanged := v.Title != in.Title || v.Description != in.Description || !slices.Equal(tags, in.Tags)
		status, version := Status(v.Status), v.ContentVersion
		if textChanged {
			version++
			if status.processed() {
				status = StatusModeration
				if err := outbox.Add(ctx, tx, outbox.VideoTextChanged, outbox.VideoEvent{VideoID: id, ContentVersion: version}); err != nil {
					return err
				}
				if err := addStatus(ctx, tx, id, version, status); err != nil {
					return err
				}
			}
		}
		if err := q.UpdateVideo(ctx, videodb.UpdateVideoParams{
			ID: id, Title: in.Title, Description: in.Description, CategoryID: in.CategoryID,
			ContentVersion: version, Status: string(status),
		}); err != nil {
			return saveError(err)
		}
		return setTags(ctx, q, id, in.Tags)
	})
	if err != nil {
		return Video{}, err
	}
	return s.Get(ctx, ownerID, id)
}

// Delete removes the video. The worker deletes its files later.
func (s *Service) Delete(ctx context.Context, ownerID, id uuid.UUID) error {
	return s.change(ctx, ownerID, id, func(tx pgx.Tx, q *videodb.Queries, v videodb.LockOwnVideoRow) error {
		if err := q.DeleteVideo(ctx, id); err != nil {
			return fmt.Errorf("delete video: %w", err)
		}
		return outbox.Add(ctx, tx, outbox.VideoDeleted, outbox.VideoEvent{VideoID: id, ContentVersion: v.ContentVersion})
	})
}

// StartUpload returns a URL that accepts exactly the described file.
func (s *Service) StartUpload(ctx context.Context, ownerID, id uuid.UUID, contentType string, size int64) (UploadTarget, error) {
	var check validation.Checker
	if !sourceTypes[contentType] {
		check.Fail("contentType", "must be MP4, MOV, WebM or MKV video")
	}
	if size < 1 || size > MaxSourceSize {
		check.Fail("sizeBytes", fmt.Sprintf("must be between 1 and %d", MaxSourceSize))
	}
	if err := check.Err(); err != nil {
		return UploadTarget{}, err
	}

	key := SourceKey(id)
	err := s.change(ctx, ownerID, id, func(_ pgx.Tx, q *videodb.Queries, v videodb.LockOwnVideoRow) error {
		if status := Status(v.Status); status != StatusAwaitingUpload && status != StatusFailed {
			return ErrUploadClosed
		}
		if err := q.StartUpload(ctx, videodb.StartUploadParams{ID: id, SourceKey: &key}); err != nil {
			return fmt.Errorf("start upload: %w", err)
		}
		return nil
	})
	if err != nil {
		return UploadTarget{}, err
	}
	expiresAt := time.Now().Add(uploadTTL)
	url, err := s.files.UploadURL(ctx, key, contentType, size, uploadTTL)
	if err != nil {
		return UploadTarget{}, err
	}
	return UploadTarget{URL: url, ExpiresAt: expiresAt}, nil
}

// CompleteUpload checks that the file is in the storage and queues processing.
// Repeated calls change nothing.
func (s *Service) CompleteUpload(ctx context.Context, ownerID, id uuid.UUID) (Video, error) {
	size, sizeErr := s.files.Size(ctx, SourceKey(id))
	if sizeErr != nil && !errors.Is(sizeErr, storage.ErrNotFound) {
		return Video{}, sizeErr
	}
	err := s.change(ctx, ownerID, id, func(tx pgx.Tx, q *videodb.Queries, v videodb.LockOwnVideoRow) error {
		switch Status(v.Status) {
		case StatusAwaitingUpload:
		case StatusFailed:
			return ErrUploadFailed
		default:
			return nil // accepted by an earlier call
		}
		if v.SourceKey == nil || sizeErr != nil || size < 1 || size > MaxSourceSize {
			return ErrUploadNotReady
		}
		if err := q.MarkUploaded(ctx, id); err != nil {
			return fmt.Errorf("mark uploaded: %w", err)
		}
		if err := q.QueueTranscoding(ctx, id); err != nil {
			return fmt.Errorf("queue transcoding: %w", err)
		}
		if err := addStatus(ctx, tx, id, v.ContentVersion, StatusUploaded); err != nil {
			return err
		}
		return outbox.Add(ctx, tx, outbox.VideoUploaded, outbox.VideoEvent{VideoID: id, ContentVersion: v.ContentVersion})
	})
	if err != nil {
		return Video{}, err
	}
	return s.Get(ctx, ownerID, id)
}

// change runs fn in a transaction that holds a lock on the user's video.
func (s *Service) change(
	ctx context.Context, ownerID, id uuid.UUID,
	fn func(pgx.Tx, *videodb.Queries, videodb.LockOwnVideoRow) error,
) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		v, err := q.LockOwnVideo(ctx, videodb.LockOwnVideoParams{ID: id, OwnerID: ownerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock video: %w", err)
		}
		return fn(tx, q, v)
	})
}

func (s *Service) toVideo(ctx context.Context, r videodb.GetOwnVideoRow) (Video, error) {
	v := Video{
		ID: r.ID, Title: r.Title, Description: r.Description, CategoryID: r.CategoryID, Tags: r.Tags,
		Status: Status(r.Status), DurationMs: r.DurationMs, IsShort: r.IsShort, ViewCount: r.ViewCount,
		LikeCount: r.LikeCount, CreatedAt: r.CreatedAt, PublishedAt: r.PublishedAt,
	}
	if r.Reason != "" {
		v.Reason = &r.Reason
	}
	if r.ThumbnailKey != nil {
		url, err := s.files.DownloadURL(ctx, *r.ThumbnailKey, thumbnailTTL)
		if err != nil {
			return Video{}, err
		}
		v.ThumbnailURL = &url
	}
	return v, nil
}

func setTags(ctx context.Context, q *videodb.Queries, id uuid.UUID, tags []string) error {
	if err := q.ClearTags(ctx, id); err != nil {
		return fmt.Errorf("clear tags: %w", err)
	}
	if err := q.CreateTags(ctx, tags); err != nil {
		return fmt.Errorf("create tags: %w", err)
	}
	if err := q.AddTags(ctx, videodb.AddTagsParams{VideoID: id, Names: tags}); err != nil {
		return fmt.Errorf("add tags: %w", err)
	}
	return nil
}

// clean trims the texts and checks the limits. Tags are lower-cased, sorted and
// unique, so that equal sets compare equal.
func clean(in Input) (Input, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	tags := make([]string, 0, len(in.Tags))
	var check validation.Checker
	for _, tag := range in.Tags {
		tag = strings.ToLower(strings.Join(strings.Fields(tag), " "))
		check.Line("tags", tag, 1, 40)
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	in.Tags = slices.Compact(tags)
	check.Line("title", in.Title, 1, 120)
	check.Length("description", in.Description, 0, 5000)
	if len(in.Tags) > maxTags {
		check.Fail("tags", fmt.Sprintf("must have at most %d items", maxTags))
	}
	return in, check.Err()
}

func saveError(err error) error {
	if database.ForeignKeyViolation(err) == "videos_category_id_fkey" {
		return validation.Field("categoryId", "is unknown")
	}
	return fmt.Errorf("save video: %w", err)
}
