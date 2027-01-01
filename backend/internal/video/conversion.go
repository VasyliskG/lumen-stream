package video

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/media"
	"github.com/VasyliskG/lumen-stream/backend/internal/monitor"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video/videodb"
)

var errTooLong = fmt.Errorf("the video is longer than %s", MaxDuration)

// conversion is one attempt to convert a video. The qualities are made in stages. After the
// first one the video goes to moderation, and the others are added to it later.
type conversion struct {
	*Processor
	log     *slog.Logger
	id      uuid.UUID
	attempt int16
	version string // of the files that this attempt stores

	progress *monitor.Conversion
	dir      string
	source   string
	info     media.Info
	sound    string // empty for a video without sound
	// parts is the folder of the finished parts, and ready has those that exist.
	parts string
	ready map[string]bool
}

// preview is what moderation and the catalog need besides the first quality.
type preview struct {
	samples  []string
	excerpts []media.Excerpt
}

func (c *conversion) run(ctx context.Context) error {
	dir, err := os.MkdirTemp("", tempPrefix)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	c.dir = dir
	c.progress = monitor.StartConversion(c.id)
	defer c.progress.Done()

	c.progress.Stage("download")
	if err := c.download(ctx); err != nil {
		return err
	}
	if c.info.Duration > MaxDuration+durationTolerance {
		return errTooLong
	}
	ctx, cancel := context.WithTimeout(ctx, timeLimit(c.info.Duration))
	defer cancel()
	done, err := c.finished(ctx)
	if err != nil {
		return err
	}
	if err := c.findParts(ctx); err != nil {
		return err
	}
	if c.info.HasAudio {
		c.sound = filepath.Join(dir, "sound.mp4")
	}

	stages := media.Stages(c.info)
	first := len(done) == 0
	if !first && c.info.HasAudio {
		if _, err := media.EncodeSound(ctx, c.source, c.info, c.sound, ""); err != nil {
			return err
		}
	}
	for i, stage := range stages {
		// A stage is saved as a whole.
		if done[stage[0].Name()] {
			if i == len(stages)-1 {
				return c.save(ctx, nil, nil, true)
			}
			continue
		}
		if err := c.stage(ctx, stage, i == 0, i == len(stages)-1); err != nil {
			return err
		}
	}
	return nil
}

func (c *conversion) download(ctx context.Context) (err error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	c.source = filepath.Join(c.dir, "source")
	if err := c.files.Download(ctx, SourceKey(c.id), c.source); err != nil {
		return err
	}
	c.info, err = media.Probe(ctx, c.source)
	return err
}

// finished lists the qualities that an earlier attempt has saved. A video that is still
// not processed has none: its old qualities are from another file.
func (c *conversion) finished(ctx context.Context) (map[string]bool, error) {
	done := map[string]bool{}
	return done, c.current(ctx, c.id, c.attempt, func(_ pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		if !Status(row.Status).processed() {
			return nil
		}
		renditions, err := q.ListRenditions(ctx, c.id)
		if err != nil {
			return fmt.Errorf("list renditions: %w", err)
		}
		for _, r := range renditions {
			done[media.Rendition{Codec: media.Codec(r.Codec), Quality: int(r.Height)}.Name()] = true
		}
		return nil
	})
}

func (c *conversion) findParts(ctx context.Context) error {
	// Parts of another version of FFmpeg or of other settings would not fit together.
	settings, err := media.Settings(ctx, c.info)
	if err != nil {
		return err
	}
	c.parts = partsPrefix(c.id) + settings + "/"
	keys, err := c.files.Keys(ctx, c.parts)
	if err != nil {
		return err
	}
	c.ready = make(map[string]bool, len(keys))
	for _, key := range keys {
		c.ready[key] = true
	}
	return nil
}

// Encoders gain little from many threads, so parts are made side by side. How many depends
// on the limits of the container, which are 4 GB of memory and 512 threads in
// infra/compose.yaml. With two threads a part in AV1 takes up to 1.4 GB and starts 190
// threads of the system, and with five 2.5 GB and 280.
const (
	maxParallel    = 4
	maxParallelAV1 = 2
	maxThreadsAV1  = 2

	partMemory    = 700 << 20
	partMemoryAV1 = 1400 << 20
	// workerMemory is for everything besides the encoders.
	workerMemory = 200 << 20
)

// share divides the processors and the memory between the parts.
func share(cores int, memory int64, codec media.Codec) (parts, threads int) {
	limit, need := maxParallel, int64(partMemory)
	if codec == media.AV1 {
		limit, need = maxParallelAV1, partMemoryAV1
	}
	fit := int(min((memory-workerMemory)/need, int64(limit)))
	parts = max(1, min(cores/2, fit))
	threads = max(1, cores/parts)
	if codec == media.AV1 {
		threads = min(threads, maxThreadsAV1)
	}
	return parts, threads
}

// memoryLimit reads how much memory the container may use. FFmpeg does not know about the
// limit, and the system kills it, or the whole worker, when it takes more.
func memoryLimit(file string) int64 {
	text, err := os.ReadFile(file) //nolint:gosec // a file of the system
	if err != nil {
		return math.MaxInt64 // not in a container
	}
	limit, err := strconv.ParseInt(strings.TrimSpace(string(text)), 10, 64)
	if err != nil {
		return math.MaxInt64 // the word "max"
	}
	return limit
}

func (c *conversion) stage(ctx context.Context, stage []media.Rendition, isFirst, isLast bool) error {
	parts := make([][]string, len(stage)) // of every quality
	for i := range parts {
		parts[i] = make([]string, c.info.Parts())
	}
	c.progress.Stage("convert")
	limit, threads := share(c.cores, c.memory, stage[0].Codec)
	tasks := []func(context.Context) error{}
	var extra *preview
	if isFirst {
		extra = &preview{}
		tasks = append(tasks, c.previewTasks(extra)...)
	}
	for n := range c.info.Parts() {
		tasks = append(tasks, func(ctx context.Context) error { return c.part(ctx, stage, parts, n, threads) })
	}
	if err := parallel(ctx, limit, tasks); err != nil {
		return err
	}

	c.progress.Stage("upload")
	saved := make([]videodb.AddRenditionParams, len(stage))
	tasks = tasks[:0]
	for i, r := range stage {
		tasks = append(tasks, func(ctx context.Context) (err error) {
			saved[i], err = c.join(ctx, r, parts[i])
			return err
		})
	}
	if err := parallel(ctx, limit, tasks); err != nil {
		return err
	}
	if extra != nil {
		if err := c.storePreview(ctx, *extra); err != nil {
			return err
		}
	}
	if err := c.save(ctx, saved, extra, isLast); err != nil {
		return err
	}
	c.log.InfoContext(ctx, "qualities are ready", "best", stage[0].Name(), "count", len(stage))
	if isFirst {
		return c.deleteOtherThumbnails(ctx, c.id, c.version)
	}
	return nil
}

// part makes one part in the qualities of the stage, or loads those that an earlier
// attempt has made.
func (c *conversion) part(ctx context.Context, stage []media.Rendition, parts [][]string, n, threads int) error {
	var (
		missing []media.Rendition
		paths   []string
		keys    []string
	)
	for i, r := range stage {
		name := fmt.Sprintf("%s-%03d.mp4", r.Name(), n)
		file, key := filepath.Join(c.dir, name), c.parts+name
		parts[i][n] = file
		if !c.ready[key] {
			missing, paths, keys = append(missing, r), append(paths, file), append(keys, key)
		} else if err := c.files.Download(ctx, key, file); err != nil {
			return err
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if err := media.EncodePart(ctx, c.source, c.info, n, threads, missing, paths); err != nil {
		return err
	}
	for i, key := range keys {
		if err := c.files.Upload(ctx, key, paths[i], "video/mp4"); err != nil {
			return err
		}
	}
	return nil
}

// join stores one quality. The local parts are deleted to have place for the next stage.
func (c *conversion) join(ctx context.Context, r media.Rendition, parts []string) (videodb.AddRenditionParams, error) {
	dir := filepath.Join(c.dir, r.Name())
	stream, err := media.Join(ctx, c.info, parts, c.sound, dir)
	if err != nil {
		return videodb.AddRenditionParams{}, err
	}
	for _, file := range parts {
		if err := os.Remove(file); err != nil {
			return videodb.AddRenditionParams{}, err
		}
	}
	key, err := c.storeStream(ctx, hlsPrefix(c.id, c.version)+r.Name()+"/", stream)
	if err != nil {
		return videodb.AddRenditionParams{}, err
	}
	return videodb.AddRenditionParams{
		VideoID: c.id, Codec: string(r.Codec), Codecs: &stream.Codecs, PlaylistKey: key,
		Height:      int16(r.Quality),     //nolint:gosec // at most 1080
		BitrateKbps: int32(r.BitrateKbps), //nolint:gosec // at most 5000
	}, os.RemoveAll(dir)
}

// storeStream returns the key of the playlist.
func (p *Processor) storeStream(ctx context.Context, folder string, s media.Stream) (string, error) {
	for _, file := range append([]string{s.Init}, s.Segments...) {
		if err := p.files.Upload(ctx, folder+filepath.Base(file), file, "video/mp4"); err != nil {
			return "", err
		}
	}
	key := folder + filepath.Base(s.Playlist)
	return key, p.files.Upload(ctx, key, s.Playlist, "application/vnd.apple.mpegurl")
}

func (c *conversion) previewTasks(extra *preview) []func(context.Context) error {
	tasks := []func(context.Context) error{}
	if c.info.HasAudio {
		tasks = append(tasks, func(ctx context.Context) (err error) {
			excerpts := filepath.Join(c.dir, "excerpts")
			if err := os.Mkdir(excerpts, 0o700); err != nil {
				return err
			}
			extra.excerpts, err = media.EncodeSound(ctx, c.source, c.info, c.sound, excerpts)
			return err
		})
	}
	for i, at := range media.Samples(c.info) {
		file := filepath.Join(c.dir, fmt.Sprintf("%02d.jpg", i+1))
		extra.samples = append(extra.samples, file)
		tasks = append(tasks, func(ctx context.Context) error { return media.Sample(ctx, c.source, at, file) })
	}
	return tasks
}

func (c *conversion) storePreview(ctx context.Context, extra preview) error {
	prefix := FilePrefix(c.id)
	// A previous attempt may have left more samples than this one.
	for _, old := range []string{"frames/", "audio/"} {
		if err := c.files.DeletePrefix(ctx, prefix+old); err != nil {
			return err
		}
	}
	samples := []string{}
	for _, file := range extra.samples {
		if _, err := os.Stat(file); err == nil {
			samples = append(samples, file)
		}
	}
	if len(samples) == 0 {
		return errors.New("ffmpeg made no frames")
	}
	for i, sample := range samples {
		if err := c.files.Upload(ctx, fmt.Sprintf("%sframes/%02d.jpg", prefix, i+1), sample, "image/jpeg"); err != nil {
			return err
		}
	}
	for _, excerpt := range extra.excerpts {
		if err := c.files.Upload(ctx, AudioKey(c.id, excerpt.Start), excerpt.Path, "audio/wav"); err != nil {
			return err
		}
	}
	// The first frame is often black, so the second one is the preview.
	return c.files.Upload(ctx, thumbnailKey(c.id, c.version), samples[min(1, len(samples)-1)], "image/jpeg")
}

// save adds the qualities of a stage. With the first one the video goes to moderation.
func (c *conversion) save(ctx context.Context, renditions []videodb.AddRenditionParams, extra *preview, isLast bool) error {
	return c.current(ctx, c.id, c.attempt, func(tx pgx.Tx, q *videodb.Queries, row videodb.LockForProcessingRow) error {
		if extra != nil {
			if err := q.DeleteRenditions(ctx, c.id); err != nil {
				return fmt.Errorf("clear renditions: %w", err)
			}
		}
		for _, rendition := range renditions {
			if err := q.AddRendition(ctx, rendition); err != nil {
				return fmt.Errorf("add rendition: %w", err)
			}
		}
		if isLast {
			if err := q.SetJob(ctx, videodb.SetJobParams{VideoID: c.id, Status: jobDone, Attempts: c.attempt}); err != nil {
				return fmt.Errorf("finish job: %w", err)
			}
		}
		if extra == nil {
			return nil
		}
		duration := int32(max(1, c.info.Duration.Milliseconds()))  //nolint:gosec // at most 15 minutes
		width, height := int32(c.info.Width), int32(c.info.Height) //nolint:gosec // Probe limits the sides
		thumbnail := thumbnailKey(c.id, c.version)
		if err := q.SaveProcessed(ctx, videodb.SaveProcessedParams{
			ID: c.id, DurationMs: &duration, ThumbnailKey: &thumbnail,
			Width: &width, Height: &height, IsShort: c.info.IsShort(),
		}); err != nil {
			return fmt.Errorf("save video: %w", err)
		}
		if err := addStatus(ctx, tx, c.id, row.ContentVersion, StatusModeration); err != nil {
			return err
		}
		return outbox.Add(ctx, tx, outbox.VideoProcessed, outbox.VideoEvent{VideoID: c.id, ContentVersion: row.ContentVersion})
	})
}

// parallel runs the tasks, at most limit at once, and returns the first error. After it
// the other tasks are stopped.
func parallel(ctx context.Context, limit int, tasks []func(context.Context) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	queue := make(chan func(context.Context) error, len(tasks))
	for _, task := range tasks {
		queue <- task
	}
	close(queue)
	var wg sync.WaitGroup
	for range min(limit, len(tasks)) {
		wg.Go(func() {
			for task := range queue {
				if ctx.Err() != nil {
					return
				}
				if err := task(ctx); err != nil {
					cancel(err)
				}
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}
