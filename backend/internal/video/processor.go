package video

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/media"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/video/videodb"
)

// MaxDuration is the longest video that is accepted.
const MaxDuration = 15 * time.Minute

const (
	maxAttempts    = 3
	attemptTimeout = 2 * time.Hour
	// Containers round the duration, so a video of exactly 15 minutes may look
	// a little longer.
	durationTolerance = time.Second
	tempPrefix        = "lumen-video-"
)

// Reasons of a failure as the author sees them. The client explains each one.
const (
	ReasonNotVideo   = "not_a_video"
	ReasonTooLong    = "too_long"
	ReasonResolution = "unsupported_resolution"
	ReasonFailed     = "processing_failed"
)

// Statuses of transcode_jobs.
const (
	jobQueued  = "queued"
	jobRunning = "running"
	jobDone    = "done"
	jobFailed  = "failed"
)

var (
	// errStale means that the video is processed already or by someone else.
	errStale = errors.New("the job is no longer needed")
	// errDeleted means that the author deleted the video.
	errDeleted = errors.New("the video is deleted")
)

// Processor turns uploaded files into HLS renditions.
type Processor struct {
	pool   *pgxpool.Pool
	q      *videodb.Queries
	files  *storage.Storage
	logger *slog.Logger
}

// NewProcessor returns a processor for the worker.
func NewProcessor(pool *pgxpool.Pool, files *storage.Storage, logger *slog.Logger) *Processor {
	return &Processor{pool: pool, q: videodb.New(pool), files: files, logger: logger}
}

// HandleUploaded processes the file of a video. A problem with the file is
// final and is shown to the author; other errors are returned, so the event
// comes again.
func (p *Processor) HandleUploaded(ctx context.Context, payload json.RawMessage) error {
	event, err := decode(payload)
	if err != nil {
		return err
	}
	id := event.VideoID
	log := p.logger.With("video", id)

	attempt, err := p.begin(ctx, id)
	if errors.Is(err, errStale) || errors.Is(err, errDeleted) {
		log.Info("skip processing", "reason", err)
		return nil
	}
	if err != nil {
		// When the worker stops during the commit, the attempt may be saved although
		// the answer is lost. Nothing to release means that it was not saved.
		if ctx.Err() != nil && attempt > 0 && p.release(context.WithoutCancel(ctx), id, attempt) == nil {
			return nil
		}
		return err
	}

	started := time.Now()
	jobCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	result, err := p.process(jobCtx, id)
	if err == nil {
		err = p.finish(ctx, id, attempt, result)
	}

	switch reason := failureReason(err); {
	case err == nil:
		log.Info("video processed", "took", time.Since(started).Round(time.Millisecond), "renditions", len(result.renditions))
		return p.files.Delete(ctx, SourceKey(id))
	case errors.Is(err, errStale):
		log.Warn("another attempt has taken over", "attempt", attempt)
		return nil
	case errors.Is(err, errDeleted):
		return p.files.DeletePrefix(ctx, FilePrefix(id))
	case ctx.Err() != nil:
		// The worker is stopping. Give the attempt back.
		return p.release(context.WithoutCancel(ctx), id, attempt)
	case reason != "":
		log.Info("video rejected by processing", "reason", reason, "error", err)
		return p.fail(ctx, id, attempt, reason)
	case attempt >= maxAttempts:
		log.Error("processing failed", "attempt", attempt, "error", err)
		return p.fail(ctx, id, attempt, ReasonFailed)
	default:
		return fmt.Errorf("process video %s, attempt %d: %w", id, attempt, err)
	}
}

// HandleDeleted removes the files of a deleted video.
func (p *Processor) HandleDeleted(ctx context.Context, payload json.RawMessage) error {
	event, err := decode(payload)
	if err != nil {
		return err
	}
	return p.files.DeletePrefix(ctx, FilePrefix(event.VideoID))
}

func decode(payload json.RawMessage) (outbox.VideoEvent, error) {
	var event outbox.VideoEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return event, fmt.Errorf("decode event: %w", err)
	}
	if event.VideoID == uuid.Nil {
		return event, errors.New("event has no video")
	}
	return event, nil
}

func failureReason(err error) string {
	switch {
	case errors.Is(err, media.ErrNotVideo), errors.Is(err, media.ErrDuration):
		return ReasonNotVideo
	case errors.Is(err, errTooLong):
		return ReasonTooLong
	case errors.Is(err, media.ErrResolution):
		return ReasonResolution
	}
	return ""
}

// begin starts a new attempt and returns its number.
func (p *Processor) begin(ctx context.Context, id uuid.UUID) (int16, error) {
	var attempt int16
	err := p.locked(ctx, id, func(tx pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		status := Status(row.Status)
		if status != StatusUploaded && status != StatusProcessing {
			return errStale
		}
		attempt = row.Attempts + 1
		if err := q.SetStatus(ctx, videodb.SetStatusParams{ID: id, Status: string(StatusProcessing)}); err != nil {
			return err
		}
		if err := q.SetJob(ctx, videodb.SetJobParams{VideoID: id, Status: jobRunning, Attempts: attempt}); err != nil {
			return err
		}
		return addStatus(ctx, tx, id, row.ContentVersion, StatusProcessing)
	})
	return attempt, err
}

// current runs fn if the attempt still owns the video.
func (p *Processor) current(
	ctx context.Context, id uuid.UUID, attempt int16,
	fn func(pgx.Tx, *videodb.Queries, videodb.LockForProcessingRow) error,
) error {
	return p.locked(ctx, id, func(tx pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		if Status(row.Status) != StatusProcessing || row.Attempts != attempt || row.JobStatus != jobRunning {
			return errStale
		}
		return fn(tx, q, row)
	})
}

func (p *Processor) locked(
	ctx context.Context, id uuid.UUID,
	fn func(pgx.Tx, *videodb.Queries, videodb.LockForProcessingRow) error,
) error {
	return database.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := p.q.WithTx(tx)
		row, err := q.LockForProcessing(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDeleted
		}
		if err != nil {
			return fmt.Errorf("lock video: %w", err)
		}
		return fn(tx, q, row)
	})
}

func (p *Processor) finish(ctx context.Context, id uuid.UUID, attempt int16, r processed) error {
	return p.current(ctx, id, attempt, func(tx pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		if err := q.DeleteRenditions(ctx, id); err != nil {
			return fmt.Errorf("clear renditions: %w", err)
		}
		for _, rendition := range r.renditions {
			rendition.VideoID = id
			if err := q.AddRendition(ctx, rendition); err != nil {
				return fmt.Errorf("add rendition: %w", err)
			}
		}
		if err := q.SaveProcessed(ctx, videodb.SaveProcessedParams{
			ID: id, DurationMs: &r.durationMs, ThumbnailKey: &r.thumbnailKey,
		}); err != nil {
			return fmt.Errorf("save video: %w", err)
		}
		if err := q.SetJob(ctx, videodb.SetJobParams{VideoID: id, Status: jobDone, Attempts: attempt}); err != nil {
			return fmt.Errorf("finish job: %w", err)
		}
		if err := addStatus(ctx, tx, id, row.ContentVersion, StatusModeration); err != nil {
			return err
		}
		return outbox.Add(ctx, tx, outbox.VideoProcessed, outbox.VideoEvent{VideoID: id, ContentVersion: row.ContentVersion})
	})
}

func (p *Processor) fail(ctx context.Context, id uuid.UUID, attempt int16, reason string) error {
	err := p.current(ctx, id, attempt, func(tx pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		if err := q.SetStatus(ctx, videodb.SetStatusParams{ID: id, Status: string(StatusFailed)}); err != nil {
			return err
		}
		if err := q.SetJob(ctx, videodb.SetJobParams{VideoID: id, Status: jobFailed, Attempts: attempt, LastError: &reason}); err != nil {
			return err
		}
		return outbox.AddVideoStatus(ctx, tx, outbox.VideoStatusEvent{
			VideoID: id, ContentVersion: row.ContentVersion, Status: string(StatusFailed), FailureCode: reason,
		})
	})
	if errors.Is(err, errStale) {
		return nil
	}
	if err != nil && !errors.Is(err, errDeleted) {
		return fmt.Errorf("save the failure: %w", err)
	}
	return p.files.DeletePrefix(ctx, FilePrefix(id))
}

func (p *Processor) release(ctx context.Context, id uuid.UUID, attempt int16) error {
	err := p.current(ctx, id, attempt, func(tx pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		if err := q.SetStatus(ctx, videodb.SetStatusParams{ID: id, Status: string(StatusUploaded)}); err != nil {
			return err
		}
		if err := q.SetJob(ctx, videodb.SetJobParams{VideoID: id, Status: jobQueued, Attempts: attempt - 1}); err != nil {
			return err
		}
		return addStatus(ctx, tx, id, row.ContentVersion, StatusUploaded)
	})
	if err != nil {
		return fmt.Errorf("release the job: %w", err)
	}
	return nil
}

// addStatus tells the author about a new stage.
func addStatus(ctx context.Context, tx pgx.Tx, id uuid.UUID, version int32, status Status) error {
	return outbox.AddVideoStatus(ctx, tx, outbox.VideoStatusEvent{VideoID: id, ContentVersion: version, Status: string(status)})
}

// CleanTemp removes directories left by a worker that was killed. Younger ones
// may belong to a worker that is still running.
func CleanTemp() error {
	dirs, err := filepath.Glob(filepath.Join(os.TempDir(), tempPrefix+"*"))
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil || time.Since(info.ModTime()) < attemptTimeout {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	return nil
}

type processed struct {
	durationMs   int32
	thumbnailKey string
	renditions   []videodb.AddRenditionParams
}

var errTooLong = fmt.Errorf("the video is longer than %s", MaxDuration)

// process downloads the source, converts it and uploads the results.
func (p *Processor) process(ctx context.Context, id uuid.UUID) (processed, error) {
	dir, err := os.MkdirTemp("", tempPrefix)
	if err != nil {
		return processed{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	source := filepath.Join(dir, "source")
	if err := p.files.Download(ctx, SourceKey(id), source); err != nil {
		return processed{}, err
	}
	info, err := media.Probe(ctx, source)
	if err != nil {
		return processed{}, err
	}
	if info.Duration > MaxDuration+durationTolerance {
		return processed{}, errTooLong
	}
	out, err := media.Convert(ctx, source, info, dir)
	if err != nil {
		return processed{}, err
	}
	return p.upload(ctx, id, info, out)
}

func (p *Processor) upload(ctx context.Context, id uuid.UUID, info media.Info, out media.Output) (processed, error) {
	prefix := FilePrefix(id)
	// A previous attempt may have left more segments than this one.
	for _, old := range []string{"hls/", "frames/"} {
		if err := p.files.DeletePrefix(ctx, prefix+old); err != nil {
			return processed{}, err
		}
	}

	result := processed{
		durationMs:   int32(max(1, info.Duration.Milliseconds())), //nolint:gosec // at most 15 minutes
		thumbnailKey: prefix + "thumbnail.jpg",
	}
	for i, frame := range out.Frames {
		if err := p.files.Upload(ctx, fmt.Sprintf("%sframes/%02d.jpg", prefix, i+1), frame, "image/jpeg"); err != nil {
			return processed{}, err
		}
	}
	// The first frame is often black, so the second one is the preview.
	preview := out.Frames[min(1, len(out.Frames)-1)]
	if err := p.files.Upload(ctx, result.thumbnailKey, preview, "image/jpeg"); err != nil {
		return processed{}, err
	}

	for _, r := range out.Renditions {
		key := prefix + "hls/" + strconv.Itoa(r.Quality) + "/"
		segments, err := filepath.Glob(filepath.Join(filepath.Dir(r.Playlist), "*.ts"))
		if err != nil {
			return processed{}, err
		}
		for _, segment := range segments {
			if err := p.files.Upload(ctx, key+filepath.Base(segment), segment, "video/mp2t"); err != nil {
				return processed{}, err
			}
		}
		if err := p.files.Upload(ctx, key+"index.m3u8", r.Playlist, "application/vnd.apple.mpegurl"); err != nil {
			return processed{}, err
		}
		result.renditions = append(result.renditions, videodb.AddRenditionParams{
			Height:      int16(r.Quality),     //nolint:gosec // at most 1080
			BitrateKbps: int32(r.BitrateKbps), //nolint:gosec // at most 5000
			PlaylistKey: key + "index.m3u8",
		})
	}
	return result, nil
}
