package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	downloadTimeout = 30 * time.Minute
	cutTimeout      = 10 * time.Minute
	// downloadPause separates downloads. Wikimedia blocks an address for ten
	// minutes after several files in a row; the pause makes it less frequent.
	downloadPause = 15 * time.Second
)

// library keeps the downloaded films in a cache folder.
type library struct {
	dir    string
	pause  time.Duration // between downloads
	last   time.Time     // end of the last download
	logger *slog.Logger
}

// fetch returns the path of a source. A missing or damaged file is downloaded
// again.
func (l *library) fetch(ctx context.Context, src source) (string, error) {
	target := filepath.Join(l.dir, src.SHA256[:16]+path.Ext(src.URL))
	sum, err := fileHash(target)
	if err == nil && sum == src.SHA256 {
		return target, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := sleep(ctx, time.Until(l.last.Add(l.pause))); err != nil {
		return "", err
	}
	defer func() { l.last = time.Now() }()
	l.logger.Info("downloading", "film", src.Title, "megabytes", src.Size/1_000_000)
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	for attempt := 1; ; attempt++ {
		err := download(ctx, src, target)
		var busy *busyError
		if errors.As(err, &busy) && attempt < maxAttempts {
			l.logger.Info("the site asks to wait", "film", src.Title, "wait", busy.wait)
			err = sleep(ctx, busy.wait)
			if err == nil {
				continue
			}
		}
		if err != nil {
			return "", fmt.Errorf("download %s: %w", src.URL, err)
		}
		return target, nil
	}
}

// busyError means that the site limits downloads. Wikimedia blocks clients that
// do not wait as long as it asks.
type busyError struct {
	wait time.Duration
}

func (e *busyError) Error() string {
	return fmt.Sprintf("the site limits downloads, try again in %s", e.wait)
}

// download stores the file under its name only when the content is right, so an
// interrupted run leaves nothing that looks complete.
func download(ctx context.Context, src source, target string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "demo-data/1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		return &busyError{wait: parseRetryAfter(resp.Header.Get("Retry-After"))}
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}

	part, err := os.CreateTemp(filepath.Dir(target), "download-*.part")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(part.Name()) }()
	hash := sha256.New()
	// One byte over the known size is enough to notice another file.
	_, err = io.Copy(io.MultiWriter(part, hash), io.LimitReader(resp.Body, src.Size+1))
	if err = errors.Join(err, part.Close()); err != nil {
		return err
	}
	if sum := hex.EncodeToString(hash.Sum(nil)); sum != src.SHA256 {
		return fmt.Errorf("the file has changed: SHA-256 is %s, expected %s", sum, src.SHA256)
	}
	return os.Rename(part.Name(), target)
}

func fileHash(name string) (string, error) {
	file, err := os.Open(name) //nolint:gosec // a file of our own cache
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// cut makes an MP4 with the excerpt.
func cut(ctx context.Context, input, output string, c clip) error {
	ctx, cancel := context.WithTimeout(ctx, cutTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", cutArgs(input, output, c)...) //nolint:gosec // fixed program, arguments come from the catalog
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func cutArgs(input, output string, c clip) []string {
	size := "scale=-2:'trunc(min(720,ih)/2)*2'"
	if c.Upright {
		size = "crop='min(iw,trunc(ih*9/32)*2)':ih,scale=-2:'trunc(min(1280,ih)/2)*2'"
	}
	args := []string{
		"-v", "error", "-nostdin", "-y",
		"-ss", seconds(c.Start), "-i", input, "-t", seconds(c.Length),
		"-map", "0:v:0",
		// Some sources have pixels that are not square, so the width is corrected
		// first. Smaller films keep their size; H.264 needs even sides.
		"-vf", "scale='iw*sar':ih,setsar=1," + size, "-r", "30",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "22", "-pix_fmt", "yuv420p",
	}
	if c.Mute {
		args = append(args, "-an")
	} else {
		args = append(args, "-map", "0:a:0?", "-c:a", "aac", "-b:a", "128k", "-ac", "2")
	}
	return append(args, "-map_metadata", "-1", "-movflags", "+faststart", "-f", "mp4", output)
}

func seconds(d time.Duration) string {
	return strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
}
