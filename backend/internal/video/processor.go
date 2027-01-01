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
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/media"
	"github.com/VasyliskG/lumen-stream/backend/internal/monitor"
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
}

// NewProcessor returns a processor for the worker.
func NewProcessor(pool *pgxpool.Pool, files *storage.Storage, logger *slog.Logger) *Processor {
	return &Processor{pool: pool, q: videodb.New(pool), files: files, logger: logger, heartbeat: jobHeartbeat}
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
	version := uuid.NewString()[:8]
	result, err := p.process(jobCtx, id, version)
	stop()
	if errors.Is(context.Cause(jobCtx), errStale) {
		// Tells a deleted video from one that another worker has taken.
		err = p.current(ctx, id, attempt, func(pgx.Tx, *videodb.Queries, videodb.LockForProcessingRow) error { return errStale })
	}
	if err == nil {
		err = p.finish(ctx, id, attempt, result)
	}

	switch reason := failureReason(err); {
	case err == nil:
		log.InfoContext(ctx, "video processed", "took", time.Since(started).Round(time.Millisecond), "renditions", len(result.renditions))
		return errors.Join(p.files.Delete(ctx, SourceKey(id)), p.deleteOtherVersions(ctx, id, version))
	case errors.Is(err, errStale):
		log.WarnContext(ctx, "another attempt has taken over", "attempt", attempt)
		return p.deleteVersion(ctx, id, version)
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

func (p *Processor) deleteVersion(ctx context.Context, id uuid.UUID, version string) error {
	return errors.Join(p.files.DeletePrefix(ctx, hlsPrefix(id, version)), p.files.Delete(ctx, thumbnailKey(id, version)))
}

// deleteOtherVersions removes what earlier attempts have left. Only the attempt that
// has saved its result may call it.
func (p *Processor) deleteOtherVersions(ctx context.Context, id uuid.UUID, version string) error {
	for _, kind := range []string{"hls/", "thumbnail"} {
		keys, err := p.files.Keys(ctx, FilePrefix(id)+kind)
		if err != nil {
			return err
		}
		for _, key := range keys {
			if strings.HasPrefix(key, hlsPrefix(id, version)) || key == thumbnailKey(id, version) {
				continue
			}
			if err := p.files.Delete(ctx, key); err != nil {
				return err
			}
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
		if Status(row.Status) != StatusProcessing || row.Attempts != attempt || row.JobStatus != jobRunning {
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
			Width: &r.width, Height: &r.height, IsShort: r.isShort,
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
		if err != nil || time.Since(info.ModTime()) < downloadTimeout+timeLimit(MaxDuration+durationTolerance) {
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
	width        int32
	height       int32
	isShort      bool
	renditions   []videodb.AddRenditionParams
}

var errTooLong = fmt.Errorf("the video is longer than %s", MaxDuration)

// process downloads the source, converts it and uploads the results.
func (p *Processor) process(ctx context.Context, id uuid.UUID, version string) (processed, error) {
	dir, err := os.MkdirTemp("", tempPrefix)
	if err != nil {
		return processed{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	progress := monitor.StartConversion(id)
	defer progress.Done()

	progress.Stage("download")
	info, source, err := p.download(ctx, id, dir)
	if err != nil {
		return processed{}, err
	}
	if info.Duration > MaxDuration+durationTolerance {
		return processed{}, errTooLong
	}
	ctx, cancel := context.WithTimeout(ctx, timeLimit(info.Duration))
	defer cancel()
	progress.Stage("convert")
	out, err := media.Convert(ctx, source, info, dir)
	if err != nil {
		return processed{}, err
	}
	progress.Stage("upload")
	return p.upload(ctx, id, version, info, out)
}

func (p *Processor) download(ctx context.Context, id uuid.UUID, dir string) (info media.Info, source string, err error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	source = filepath.Join(dir, "source")
	if err := p.files.Download(ctx, SourceKey(id), source); err != nil {
		return info, "", err
	}
	info, err = media.Probe(ctx, source)
	return info, source, err
}

func (p *Processor) upload(ctx context.Context, id uuid.UUID, version string, info media.Info, out media.Output) (processed, error) {
	prefix := FilePrefix(id)
	// A previous attempt may have left more samples than this one.
	for _, old := range []string{"frames/", "audio/"} {
		if err := p.files.DeletePrefix(ctx, prefix+old); err != nil {
			return processed{}, err
		}
	}

	result := processed{
		durationMs:   int32(max(1, info.Duration.Milliseconds())), //nolint:gosec // at most 15 minutes
		thumbnailKey: thumbnailKey(id, version),
		width:        int32(info.Width),  //nolint:gosec // Probe limits the sides
		height:       int32(info.Height), //nolint:gosec // the same
		isShort:      info.IsShort(),
	}
	for i, frame := range out.Frames {
		if err := p.files.Upload(ctx, fmt.Sprintf("%sframes/%02d.jpg", prefix, i+1), frame, "image/jpeg"); err != nil {
			return processed{}, err
		}
	}
	for _, excerpt := range out.Audio {
		if err := p.files.Upload(ctx, AudioKey(id, excerpt.Start), excerpt.Path, "audio/wav"); err != nil {
			return processed{}, err
		}
	}
	// The first frame is often black, so the second one is the preview.
	preview := out.Frames[min(1, len(out.Frames)-1)]
	if err := p.files.Upload(ctx, result.thumbnailKey, preview, "image/jpeg"); err != nil {
		return processed{}, err
	}

	for _, r := range out.Renditions {
		key := hlsPrefix(id, version) + strconv.Itoa(r.Quality) + "/"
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
