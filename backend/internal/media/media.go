// Package media inspects and converts videos with FFmpeg.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Errors caused by the file, not by the server.
var (
	ErrNotVideo   = errors.New("the file is not a supported video")
	ErrDuration   = errors.New("the video has no duration")
	ErrResolution = errors.New("the resolution is not supported")
)

const (
	minSide = 64
	maxSide = 7680
)

// Only the containers that uploads allow. The list also blocks playlists that
// would make FFmpeg open other files or addresses.
var inputLimits = []string{
	"-protocol_whitelist", "file",
	"-format_whitelist", "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm",
}

// Info describes a source file.
type Info struct {
	Duration time.Duration
	Width    int
	Height   int
	HasAudio bool
}

// shortSide is what people call the quality: 720p is 1280x720 or 720x1280.
func (i Info) shortSide() int {
	return min(i.Width, i.Height)
}

// Probe reads the properties of a file.
func Probe(ctx context.Context, path string) (Info, error) {
	args := append([]string{"-v", "error"}, inputLimits...)
	args = append(args, "-show_entries", "format=duration:stream=codec_type,width,height,duration:stream_disposition=attached_pic",
		"-of", "json", path)
	out, err := run(ctx, "ffprobe", args...)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && ctx.Err() == nil {
			return Info{}, fmt.Errorf("%w: %w", ErrNotVideo, err)
		}
		return Info{}, err
	}
	var probe struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			Type        string `json:"codec_type"`
			Width       int    `json:"width"`
			Height      int    `json:"height"`
			Disposition struct {
				AttachedPicture int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &probe); err != nil {
		return Info{}, fmt.Errorf("read ffprobe output: %w", err)
	}

	var info Info
	for _, s := range probe.Streams {
		switch {
		case s.Type == "audio":
			info.HasAudio = true
		case s.Type == "video" && s.Disposition.AttachedPicture == 0 && info.Width == 0:
			info.Width, info.Height = s.Width, s.Height
		}
	}
	if info.Width == 0 {
		return Info{}, ErrNotVideo
	}
	if info.shortSide() < minSide || max(info.Width, info.Height) > maxSide {
		return Info{}, fmt.Errorf("%w: %dx%d", ErrResolution, info.Width, info.Height)
	}
	seconds, err := strconv.ParseFloat(probe.Format.Duration, 64)
	if err != nil || seconds <= 0 {
		return Info{}, ErrDuration
	}
	info.Duration = time.Duration(seconds * float64(time.Second))
	return info, nil
}

// run starts a program without the environment of the server, so a flaw in a
// decoder does not reveal the passwords kept there.
func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", name, err)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // fixed program, arguments are built here
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LC_ALL=C"}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w: %s", name, err, lastLines(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func lastLines(s string) string {
	const limit = 500
	s = strings.TrimSpace(s)
	if len(s) > limit {
		s = "…" + strings.ToValidUTF8(s[len(s)-limit:], "")
	}
	return s
}
