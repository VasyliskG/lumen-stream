// Package media inspects and converts videos with FFmpeg.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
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

// Info describes a source file. The size is the one that viewers see: a phone writes
// an upright video as a lying one with a mark to turn it.
type Info struct {
	Duration time.Duration
	Width    int
	Height   int
	HasAudio bool
	// Rate is how many pictures a second the result has.
	Rate Rate
}

// Rate is an exact number of pictures a second, for example 30000/1001.
type Rate struct{ Num, Den int64 }

// The result never has more pictures a second. Phones record with a variable and
// sometimes very high rate.
const maxRate = 60

// frameRate chooses the rate by the two numbers that a file has: the smallest step
// between pictures and the average. The first one is the clock and not the rate when
// it is very large.
func frameRate(step, average string) Rate {
	r, ok := parseRate(step)
	if a, hasAverage := parseRate(average); hasAverage && (!ok || r.float() > 210 && a.float() < 70) {
		r, ok = a, true
	}
	switch {
	case !ok:
		return Rate{30, 1}
	case r.float() > maxRate:
		return Rate{maxRate, 1}
	}
	return r
}

func parseRate(s string) (Rate, bool) {
	// Rat refuses a zero denominator, which files without a rate have.
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() <= 0 || !r.Num().IsInt64() || !r.Denom().IsInt64() || r.Num().Int64() > math.MaxInt32 || r.Denom().Int64() > math.MaxInt32 {
		return Rate{}, false
	}
	return Rate{r.Num().Int64(), r.Denom().Int64()}, true
}

func (r Rate) float() float64 { return float64(r.Num) / float64(r.Den) }

func (r Rate) String() string { return fmt.Sprintf("%d/%d", r.Num, r.Den) }

// frames is how many pictures begin before the time d.
func (r Rate) frames(d time.Duration) int64 {
	return int64(math.Ceil(d.Seconds() * r.float()))
}

// micros is the time of a picture in microseconds.
func (r Rate) micros(frame int64) int64 {
	return int64(math.Round(float64(frame) * 1e6 * float64(r.Den) / float64(r.Num)))
}

// maxShort is the longest video for the feed of short ones.
const maxShort = time.Minute

// IsShort reports whether the video belongs to the feed of short ones: it is upright
// and lasts at most a minute. Authors do not choose it. Files round their length, so
// a video of exactly a minute may look a little longer.
func (i Info) IsShort() bool {
	return i.Height > i.Width && i.Duration <= maxShort+durationSlack
}

// shortSide is what people call the quality: 720p is 1280x720 or 720x1280.
func (i Info) shortSide() int {
	return min(i.Width, i.Height)
}

// Probe reads the properties of a file.
func Probe(ctx context.Context, path string) (Info, error) {
	args := append([]string{"-v", "error"}, inputLimits...)
	args = append(args, "-show_entries", "format=duration:stream=codec_type,width,height,r_frame_rate,avg_frame_rate:stream_disposition=attached_pic:stream_side_data=rotation",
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
			Step        string `json:"r_frame_rate"`
			Average     string `json:"avg_frame_rate"`
			Disposition struct {
				AttachedPicture int `json:"attached_pic"`
			} `json:"disposition"`
			SideData []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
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
			info.Rate = frameRate(s.Step, s.Average)
			for _, data := range s.SideData {
				if int(math.Round(data.Rotation/90))%2 != 0 {
					info.Width, info.Height = s.Height, s.Width
				}
			}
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

// Formats of our own segments: the old MPEG-TS and the fragmented MP4.
const segmentFormats = "mpegts,mov"

// SegmentSize reads the size of the picture from a segment of MPEG-TS, which all videos
// without a stored size have.
func SegmentSize(ctx context.Context, path string) (width, height int, err error) {
	out, err := run(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-format_whitelist", segmentFormats,
		"-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "json", path)
	if err != nil {
		return 0, 0, err
	}
	var probe struct {
		Streams []struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &probe); err != nil {
		return 0, 0, fmt.Errorf("read ffprobe output: %w", err)
	}
	if len(probe.Streams) == 0 || probe.Streams[0].Width <= 0 || probe.Streams[0].Height <= 0 {
		return 0, 0, ErrNotVideo
	}
	return probe.Streams[0].Width, probe.Streams[0].Height, nil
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
