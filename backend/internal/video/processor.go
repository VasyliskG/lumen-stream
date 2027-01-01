package video

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
	maxAttempts = 3
	// downloadTimeout is for the source file, which is at most MaxSourceSize.
	downloadTimeout = 15 * time.Minute
	// A running conversion renews its job this often. After jobLease without it
	// another worker takes the video. The lease must be shorter than the pause before
	// an event comes again, otherwise the event would find the video still taken.
	jobHeartbeat = 10 * time.Second
	jobLease     = 30 * time.Second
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
	// errNothing means that no video may be converted now.
	errNothing = errors.New("the queue has nothing to convert")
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
	// heartbeat is jobHeartbeat outside of tests.
	heartbeat time.Duration
	// repackPause is the constant outside of tests.
	repackPause time.Duration
	// cores is how many processors the worker may use.
	cores int
	// memory is how many bytes the worker may use.
	memory int64
}

// NewProcessor returns a processor for the worker.
func NewProcessor(pool *pgxpool.Pool, files *storage.Storage, logger *slog.Logger) *Processor {
	return &Processor{
		pool: pool, q: videodb.New(pool), files: files, logger: logger,
		heartbeat: jobHeartbeat, repackPause: repackPause,
		cores:  runtime.GOMAXPROCS(0), // Go knows the limit of the container
		memory: memoryLimit("/sys/fs/cgroup/memory.max"),
	}
}

// timeLimit is the longest conversion of a video, together with the upload of the
// result. A server that is several times slower than the video still fits.
func timeLimit(d time.Duration) time.Duration {
	return 10*time.Minute + 8*d
}

// HandleUploaded converts videos until none is left that may be taken. The event
// only says that there is work: the database chooses the video, so that one author
// with many videos does not hold up the others. When the videos that are left belong
// to authors who have a conversion now, the workers of those conversions go on with
// them.
//
// A problem with a file is final and is shown to the author. Other errors are
// returned after the rest of the queue, so the event comes again.
func (p *Processor) HandleUploaded(ctx context.Context, _ json.RawMessage) error {
	var failed error
	for ctx.Err() == nil {
		id, attempt, err := p.begin(ctx)
		switch {
		case errors.Is(err, errNothing):
			return failed
		case errors.Is(err, errStale), errors.Is(err, errDeleted):
			continue // it has changed after the choice
		case err != nil:
			// When the worker stops during the commit, the attempt may be saved although
			// the answer is lost. Nothing to release means that it was not saved.
			if ctx.Err() != nil && attempt > 0 && p.release(context.WithoutCancel(ctx), id, attempt) == nil {
				return nil
			}
			return err
		}
		// The event may be about another video, and the log must lead to this one.
		ctx := outbox.WithRequestOf(ctx, p.pool, outbox.VideoUploaded, id)
		if err := p.convert(ctx, id, attempt); err != nil {
			p.logger.WarnContext(ctx, "processing will be repeated", "video", id, "attempt", attempt, "error", err)
			failed = err
		}
	}
	return failed
}

// convert makes one attempt that begin has started.
func (p *Processor) convert(ctx context.Context, id uuid.UUID, attempt int16) error {
	log := p.logger.With("video", id)
	started := time.Now()
	jobCtx, stop := p.keep(ctx, id, attempt)
	// Links to files are cached, so a repeated conversion never writes into the files of
	// another one: a worker that has lost the video may still finish an upload.
	c := conversion{Processor: p, log: log, id: id, attempt: attempt, version: uuid.NewString()[:8]}
	err := c.run(jobCtx)
	stop()
	if errors.Is(context.Cause(jobCtx), errStale) {
		// Tells a deleted video from one that another worker has taken.
		err = p.current(ctx, id, attempt, func(pgx.Tx, *videodb.Queries, videodb.LockForProcessingRow) error { return errStale })
	}

	switch reason := failureReason(err); {
	case err == nil:
		log.InfoContext(ctx, "video processed", "took", time.Since(started).Round(time.Millisecond))
		return p.clean(ctx, id)
	case errors.Is(err, errStale):
		log.WarnContext(ctx, "another attempt has taken over", "attempt", attempt)
		return p.cleanStale(ctx, id, c.version)
	case errors.Is(err, errDeleted):
		return p.files.DeletePrefix(ctx, FilePrefix(id))
	case ctx.Err() != nil:
		// The worker is stopping. Give the attempt back.
		return p.release(context.WithoutCancel(ctx), id, attempt)
	case reason != "":
		log.InfoContext(ctx, "video rejected by processing", "reason", reason, "error", err)
		return p.fail(ctx, id, attempt, reason)
	case attempt >= maxAttempts:
		log.ErrorContext(ctx, "processing failed", "attempt", attempt, "error", err)
		return p.fail(ctx, id, attempt, ReasonFailed)
	default:
		return fmt.Errorf("process video %s, attempt %d: %w", id, attempt, err)
	}
}

func hlsPrefix(id uuid.UUID, version string) string {
	return FilePrefix(id) + "hls/" + version + "/"
}

func thumbnailKey(id uuid.UUID, version string) string {
	return FilePrefix(id) + "thumbnails/" + version + ".jpg"
}

// partsPrefix is for finished parts, which a repeated attempt does not make again.
func partsPrefix(id uuid.UUID) string {
	return FilePrefix(id) + "parts/"
}

// clean removes everything that only the conversion needed. The job must be over.
func (p *Processor) clean(ctx context.Context, id uuid.UUID) error {
	return errors.Join(
		p.files.Delete(ctx, SourceKey(id)),
		p.files.DeletePrefix(ctx, partsPrefix(id)),
		p.deleteUnused(ctx, id, ""),
	)
}

// deleteUnused removes the streams that no quality of the video refers to. An attempt that
// has lost the video may look only into the folder of its own version, because the others
// belong to an attempt that is still at work.
func (p *Processor) deleteUnused(ctx context.Context, id uuid.UUID, folder string) error {
	renditions, err := p.q.ListRenditions(ctx, id)
	if err != nil {
		return fmt.Errorf("list renditions: %w", err)
	}
	keys, err := p.files.Keys(ctx, FilePrefix(id)+"hls/"+folder)
	if err != nil {
		return err
	}
	for _, key := range keys {
		isUsed := slices.ContainsFunc(renditions, func(r videodb.ListRenditionsRow) bool { return path.Dir(r.PlaylistKey) == path.Dir(key) })
		if isUsed {
			continue
		}
		if err := p.files.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

// cleanStale removes the files of an attempt that has lost the video. The parts help the
// other attempt, unless it is over too.
func (p *Processor) cleanStale(ctx context.Context, id uuid.UUID, version string) error {
	if err := p.deleteUnused(ctx, id, version+"/"); err != nil {
		return err
	}
	row, err := lock(ctx, p.q, id)
	if err != nil {
		return err
	}
	if row.JobStatus == jobDone || row.JobStatus == jobFailed {
		return p.files.DeletePrefix(ctx, partsPrefix(id))
	}
	return nil
}

// deleteOtherThumbnails removes what earlier attempts have left.
func (p *Processor) deleteOtherThumbnails(ctx context.Context, id uuid.UUID, version string) error {
	keys, err := p.files.Keys(ctx, FilePrefix(id)+"thumbnail")
	if err != nil {
		return err
	}
	for _, key := range keys {
		if key == thumbnailKey(id, version) {
			continue
		}
		if err := p.files.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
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

// keep renews the job until the returned function is called. The context ends when
// the attempt has lost the video: the author has deleted it or another worker has
// taken it.
func (p *Processor) keep(ctx context.Context, id uuid.UUID, attempt int16) (_ context.Context, stop func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(p.heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			n, err := p.q.KeepJob(ctx, videodb.KeepJobParams{VideoID: id, Attempts: attempt})
			switch {
			case err != nil && ctx.Err() == nil:
				p.logger.WarnContext(ctx, "renew the job", "video", id, "error", err)
			case err == nil && n == 0:
				cancel(errStale)
				return
			}
		}
	}()
	return ctx, func() {
		cancel(nil)
		<-done
	}
}

// begin chooses a video, starts a new attempt and returns its number.
func (p *Processor) begin(ctx context.Context) (id uuid.UUID, attempt int16, err error) {
	err = database.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := p.q.WithTx(tx)
		if err := q.LockQueue(ctx); err != nil {
			return fmt.Errorf("lock the queue: %w", err)
		}
		id, err = q.NextForProcessing(ctx, pgtype.Interval{Microseconds: jobLease.Microseconds(), Valid: true})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNothing
		}
		if err != nil {
			return fmt.Errorf("choose a video: %w", err)
		}
		row, err := lock(ctx, q, id)
		if err != nil {
			return err
		}
		status := Status(row.Status)
		if status != StatusUploaded && status != StatusProcessing && !status.processed() {
			return errStale
		}
		attempt = row.Attempts + 1
		if err := q.SetJob(ctx, videodb.SetJobParams{VideoID: id, Status: jobRunning, Attempts: attempt}); err != nil {
			return err
		}
		if status.processed() {
			return nil // it has a quality already, only the others are missing
		}
		if err := q.SetStatus(ctx, videodb.SetStatusParams{ID: id, Status: string(StatusProcessing)}); err != nil {
			return err
		}
		return addStatus(ctx, tx, id, row.ContentVersion, StatusProcessing)
	})
	return id, attempt, err
}

// current runs fn if the attempt still owns the video.
func (p *Processor) current(
	ctx context.Context, id uuid.UUID, attempt int16,
	fn func(pgx.Tx, *videodb.Queries, videodb.LockForProcessingRow) error,
) error {
	return database.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := p.q.WithTx(tx)
		row, err := lock(ctx, q, id)
		if err != nil {
			return err
		}
		status := Status(row.Status)
		if status != StatusProcessing && !status.processed() || row.Attempts != attempt || row.JobStatus != jobRunning {
			return errStale
		}
		return fn(tx, q, row)
	})
}

func lock(ctx context.Context, q *videodb.Queries, id uuid.UUID) (videodb.LockForProcessingRow, error) {
	row, err := q.LockForProcessing(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, errDeleted
	}
	if err != nil {
		return row, fmt.Errorf("lock video: %w", err)
	}
	return row, nil
}

// fail ends the work on the video. One that has a quality already stays as it is.
func (p *Processor) fail(ctx context.Context, id uuid.UUID, attempt int16, reason string) error {
	isWatchable := false
	err := p.current(ctx, id, attempt, func(tx pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		if err := q.SetJob(ctx, videodb.SetJobParams{VideoID: id, Status: jobFailed, Attempts: attempt, LastError: &reason}); err != nil {
			return err
		}
		if isWatchable = Status(row.Status).processed(); isWatchable {
			return nil
		}
		if err := q.SetStatus(ctx, videodb.SetStatusParams{ID: id, Status: string(StatusFailed)}); err != nil {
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
	if err == nil && isWatchable {
		return p.clean(ctx, id)
	}
	return p.files.DeletePrefix(ctx, FilePrefix(id))
}

func (p *Processor) release(ctx context.Context, id uuid.UUID, attempt int16) error {
	err := p.current(ctx, id, attempt, func(tx pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		if err := q.SetJob(ctx, videodb.SetJobParams{VideoID: id, Status: jobQueued, Attempts: attempt - 1}); err != nil {
			return err
		}
		if Status(row.Status).processed() {
			return nil
		}
		if err := q.SetStatus(ctx, videodb.SetStatusParams{ID: id, Status: string(StatusUploaded)}); err != nil {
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
		if err != nil || time.Since(info.ModTime()) < downloadTimeout+timeLimit(MaxDuration+durationTolerance) {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	return nil
}
