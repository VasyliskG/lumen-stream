package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Rendition is one quality of a video.
type Rendition struct {
	Quality     int // length of the short side in pixels, as in "720p"
	BitrateKbps int // upper limit for the picture
	Playlist    string
}

// The ladder of qualities, best first.
var ladder = []Rendition{
	{Quality: 1080, BitrateKbps: 5000},
	{Quality: 720, BitrateKbps: 2800},
	{Quality: 480, BitrateKbps: 1400},
	{Quality: 360, BitrateKbps: 800},
	{Quality: 240, BitrateKbps: 400},
	{Quality: 144, BitrateKbps: 200},
}

const (
	maxRenditions  = 3
	segmentSeconds = 4
	audioKbps      = 128
	maxFrames      = 12
	minFrameGap    = 5 * time.Second
	previewWidth   = 640
	// durationSlack keeps the last frames of files that round their length.
	durationSlack = time.Second
)

// Output lists the created files. All paths are inside the output directory.
type Output struct {
	Renditions []Rendition // best first
	Frames     []string    // JPEG samples in the order of time
	// Audio has the sound for moderation. It is empty for a video without sound.
	Audio []Excerpt
}

// renditions picks the best qualities that need no upscaling. A source smaller
// than the ladder keeps its own size.
func renditions(info Info) []Rendition {
	picked := []Rendition{}
	for _, r := range ladder {
		if r.Quality <= info.shortSide() && len(picked) < maxRenditions {
			picked = append(picked, r)
		}
	}
	if len(picked) == 0 {
		smallest := ladder[len(ladder)-1]
		picked = append(picked, Rendition{Quality: info.shortSide() / 2 * 2, BitrateKbps: smallest.BitrateKbps})
	}
	return picked
}

// frameGap spreads the samples over the whole video.
func frameGap(d time.Duration) time.Duration {
	return max(minFrameGap, d/maxFrames)
}

// Convert makes HLS renditions, sample frames and excerpts of the sound in one pass
// over the source.
func Convert(ctx context.Context, source string, info Info, dir string) (Output, error) {
	out := Output{Renditions: renditions(info)}
	for i, r := range out.Renditions {
		out.Renditions[i].Playlist = filepath.Join(dir, "hls", strconv.Itoa(r.Quality), "index.m3u8")
		if err := os.MkdirAll(filepath.Dir(out.Renditions[i].Playlist), 0o700); err != nil {
			return Output{}, err
		}
	}
	framesDir := filepath.Join(dir, "frames")
	if err := os.MkdirAll(framesDir, 0o700); err != nil {
		return Output{}, err
	}

	args := convertArgs(source, info, out.Renditions, dir)
	audioDir := filepath.Join(dir, "audio")
	raw := filepath.Join(audioDir, "whole.raw")
	if info.HasAudio {
		if err := os.MkdirAll(audioDir, 0o700); err != nil {
			return Output{}, err
		}
		args = append(args, audioArgs(raw)...)
	}
	if _, err := run(ctx, "ffmpeg", args...); err != nil {
		return Output{}, err
	}
	if info.HasAudio {
		var err error
		if out.Audio, err = split(raw, audioDir); err != nil {
			return Output{}, fmt.Errorf("split the sound: %w", err)
		}
	}

	frames, err := filepath.Glob(filepath.Join(framesDir, "*.jpg"))
	if err != nil {
		return Output{}, err
	}
	if len(frames) == 0 {
		return Output{}, errors.New("ffmpeg made no frames")
	}
	slices.Sort(frames)
	out.Frames = frames
	return out, nil
}

func convertArgs(source string, info Info, rs []Rendition, dir string) []string {
	args := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, inputLimits...)
	args = append(args,
		// The length comes from the header of the file, which can lie. Without the limit
		// a video of "one second" could keep the worker busy for hours.
		"-t", fmt.Sprintf("%.3f", (info.Duration+durationSlack).Seconds()),
		"-i", source, "-filter_complex", filterGraph(info, rs))

	streams := make([]string, 0, len(rs))
	for i, r := range rs {
		n := strconv.Itoa(i)
		args = append(args,
			"-map", "[v"+n+"]",
			"-maxrate:v:"+n, strconv.Itoa(r.BitrateKbps)+"k",
			"-bufsize:v:"+n, strconv.Itoa(r.BitrateKbps*2)+"k",
		)
		stream := "v:" + n
		if info.HasAudio {
			args = append(args, "-map", "0:a:0")
			stream += ",a:" + n
		}
		streams = append(streams, stream+",name:"+strconv.Itoa(r.Quality))
	}
	args = append(args,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-profile:v", "high",
		// Segments of all qualities start at the same moments, so the player can switch.
		"-force_key_frames", fmt.Sprintf("expr:gte(t,n_forced*%d)", segmentSeconds), "-sc_threshold", "0",
	)
	if info.HasAudio {
		args = append(args, "-c:a", "aac", "-b:a", strconv.Itoa(audioKbps)+"k", "-ac", "2", "-ar", "48000")
	}
	return append(args,
		"-map_metadata", "-1", "-map_chapters", "-1", // may hold the place of recording
		"-f", "hls", "-hls_time", strconv.Itoa(segmentSeconds), "-hls_playlist_type", "vod",
		"-hls_flags", "independent_segments",
		"-hls_segment_filename", filepath.Join(dir, "hls", "%v", "%04d.ts"),
		"-var_stream_map", strings.Join(streams, " "),
		filepath.Join(dir, "hls", "%v", "index.m3u8"),

		"-map", "[frames]", "-fps_mode", "vfr", "-frames:v", strconv.Itoa(maxFrames), "-q:v", "4",
		"-map_metadata", "-1", "-f", "image2", filepath.Join(dir, "frames", "%02d.jpg"),
	)
}

func filterGraph(info Info, rs []Rendition) string {
	var b strings.Builder
	// Phones record with a variable and sometimes very high frame rate.
	fmt.Fprintf(&b, "[0:v:0]fps=fps='min(source_fps,60)',split=%d", len(rs)+1)
	for i := range rs {
		fmt.Fprintf(&b, "[s%d]", i)
	}
	b.WriteString("[f];")
	for i, r := range rs {
		// The size is set by the short side after FFmpeg has turned the picture upright.
		fmt.Fprintf(&b, "[s%d]scale='if(gt(iw,ih),-2,%d)':'if(gt(iw,ih),%d,-2)',setsar=1,format=yuv420p[v%d];", i, r.Quality, r.Quality, i)
	}
	fmt.Fprintf(&b, "[f]select='isnan(prev_selected_t)+gte(t-prev_selected_t,%.3f)',scale=%d:-2,setsar=1,format=yuvj420p[frames]",
		frameGap(info.Duration).Seconds(), previewWidth)
	return b.String()
}
