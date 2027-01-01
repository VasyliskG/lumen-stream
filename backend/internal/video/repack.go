package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/media"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/video/videodb"
)

const (
	// repackPause leaves the disk and the network to the viewers between two videos.
	repackPause = 5 * time.Second
	// repackReserve stays free on the disk for the conversions of new videos.
	repackReserve = 1 << 30
)

// RepackOld moves the videos in MPEG-TS to the smaller format, one by one. The picture and
// the sound stay the same, bit for bit. Only videos in the old format are read, so the
// command can be repeated and stopped at any moment. One broken video does not stop the
// others, but a full disk does.
func (p *Processor) RepackOld(ctx context.Context) error {
	ids, err := p.q.ListOldFormat(ctx)
	if err != nil {
		return fmt.Errorf("list videos in the old format: %w", err)
	}
	var failed []error
	for i, id := range ids {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(p.repackPause):
			}
		}
		err := p.repack(ctx, id)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, errNoSpace) {
			return errors.Join(append(failed, err)...)
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("video %s: %w", id, err))
			continue
		}
		p.logger.Info("video repacked", "video", id, "number", i+1, "of", len(ids))
	}
	p.logger.Info("old videos repacked", "videos", len(ids)-len(failed), "failed", len(failed))
	return errors.Join(failed...)
}

var errNoSpace = errors.New("not enough free space for temporary files")

func (p *Processor) repack(ctx context.Context, id uuid.UUID) (err error) {
	renditions, err := p.q.ListRenditions(ctx, id)
	if err != nil {
		return fmt.Errorf("list renditions: %w", err)
	}
	dir, err := os.MkdirTemp("", tempPrefix)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	version := uuid.NewString()[:8]
	changes := []videodb.ReplaceFilesParams{}
	defer func() {
		// The reason may be that the command is stopped, and the new files must go anyway.
		if err != nil {
			err = errors.Join(err, p.deleteUnused(context.WithoutCancel(ctx), id, version+"/"))
		}
	}()
	for _, r := range renditions {
		if r.Codecs != nil {
			continue
		}
		whole, work := filepath.Join(dir, "whole.ts"), filepath.Join(dir, "stream")
		if err := p.checkSpace(ctx, r.PlaylistKey, dir); err != nil {
			return err
		}
		if err := JoinSegments(ctx, p.files, r.PlaylistKey, whole); err != nil {
			return err
		}
		stream, err := media.Repack(ctx, whole, work)
		if err != nil {
			return err
		}
		name := media.Rendition{Codec: media.Codec(r.Codec), Quality: int(r.Height)}.Name()
		key, err := p.storeStream(ctx, hlsPrefix(id, version)+name+"/", stream)
		if err != nil {
			return err
		}
		if err := errors.Join(os.Remove(whole), os.RemoveAll(work)); err != nil {
			return err
		}
		changes = append(changes, videodb.ReplaceFilesParams{
			VideoID: id, Height: r.Height, Codec: r.Codec, OldKey: r.PlaylistKey, NewKey: key, Codecs: stream.Codecs,
		})
	}
	if err := p.replaceFiles(ctx, id, changes); err != nil {
		return err
	}
	// A player that has the old links gets an error, loads the playlist again and goes on.
	return p.deleteUnused(ctx, id, "")
}

func (p *Processor) replaceFiles(ctx context.Context, id uuid.UUID, changes []videodb.ReplaceFilesParams) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		q := p.q.WithTx(tx)
		// The author may have deleted the video, or the command runs twice.
		if _, err := lock(ctx, q, id); err != nil {
			return err
		}
		for _, change := range changes {
			n, err := q.ReplaceFiles(ctx, change)
			if err != nil {
				return fmt.Errorf("replace files: %w", err)
			}
			if n == 0 {
				return errStale
			}
		}
		return nil
	})
}

// checkSpace makes sure that the joined segments and the result fit.
func (p *Processor) checkSpace(ctx context.Context, playlistKey, dir string) error {
	names, err := segments(ctx, p.files, playlistKey)
	if err != nil {
		return err
	}
	needed := int64(repackReserve)
	for _, name := range names {
		size, err := p.files.Size(ctx, path.Join(path.Dir(playlistKey), name))
		if err != nil {
			return err
		}
		needed += 2 * size
	}
	var disk syscall.Statfs_t
	if err := syscall.Statfs(dir, &disk); err != nil {
		return fmt.Errorf("read the free space: %w", err)
	}
	if free := int64(disk.Bavail) * disk.Bsize; free < needed { //nolint:gosec // no disk has 2^63 bytes
		return fmt.Errorf("%w: %d MB are free, %d MB are needed", errNoSpace, free>>20, needed>>20)
	}
	return nil
}

// JoinSegments writes the files of a playlist one after another, which is a valid file
// both for MPEG-TS and for fragmented MP4.
func JoinSegments(ctx context.Context, files *storage.Storage, playlistKey, target string) (err error) {
	names, err := segments(ctx, files, playlistKey)
	if err != nil {
		return err
	}
	out, err := os.Create(target) //nolint:gosec // our own temporary file
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	part := target + ".part"
	defer func() { _ = os.Remove(part) }()
	for _, name := range names {
		if err := files.Download(ctx, path.Join(path.Dir(playlistKey), name), part); err != nil {
			return err
		}
		if err := appendFile(out, part); err != nil {
			return err
		}
	}
	return nil
}

func appendFile(out io.Writer, name string) (err error) {
	file, err := os.Open(name) //nolint:gosec // our own temporary file
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	_, err = io.Copy(out, file)
	return err
}

// segments lists the files of a playlist in the order of playing. In the new format the
// first one has the properties of the stream.
func segments(ctx context.Context, files *storage.Storage, playlistKey string) ([]string, error) {
	playlist, err := files.Read(ctx, playlistKey)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for line := range strings.Lines(string(playlist)) {
		line = strings.TrimSpace(line)
		if _, name, _, ok := cutInit(line); ok {
			names = append(names, name)
		} else if line != "" && !strings.HasPrefix(line, "#") {
			names = append(names, line)
		}
	}
	return names, nil
}
