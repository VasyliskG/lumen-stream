package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Codec is how the picture is compressed.
type Codec string

// H264 plays everywhere. AV1 needs less traffic for the same picture, but older devices
// cannot play it, so it is only an addition.
const (
	H264 Codec = "h264"
	AV1  Codec = "av1"
)

// Rendition is one quality of a video.
type Rendition struct {
	Codec       Codec
	Quality     int // length of the short side in pixels, as in "720p"
	BitrateKbps int // upper limit for the picture
}

// Name is unique for the renditions of a video.
func (r Rendition) Name() string {
	if r.Codec == H264 {
		return strconv.Itoa(r.Quality)
	}
	return strconv.Itoa(r.Quality) + "-" + string(r.Codec)
}

// The ladder of qualities, best first.
var ladder = []Rendition{
	{H264, 1080, 5000},
	{H264, 720, 2800},
	{H264, 480, 1400},
	{H264, 360, 800},
	{H264, 240, 400},
	{H264, 144, 200},
}

const (
	maxRenditions  = 3
	segmentSeconds = 4
	// A part is encoded at once, and after a failure only the missing parts are made.
	// Shorter parts share the processor better, but each of them decodes the pictures
	// from the previous key frame of the source again.
	partSegments = 5
	audioKbps    = 128

	// AV1 saves little traffic of small videos and is the slowest part of the work.
	leastAV1Side = 720
	// av1Percent is how much of the bitrate AV1 needs for the same picture.
	av1Percent = 60

	maxFrames   = 12
	minFrameGap = 5 * time.Second
	// A short video gets more samples, because a scene of a second is a large part of
	// it. The moderation service takes 20 items at once, and the texts need places too.
	maxShortFrames   = 15
	minShortFrameGap = 2 * time.Second
	// leastShortFrames is more than the six that are needed: the sound can be longer
	// than the picture, and then the last samples do not exist.
	leastShortFrames = 8
	previewWidth     = 640
	// durationSlack keeps the last frames of files that round their length.
	durationSlack = time.Second
)

// Stages are the qualities in the order of work. A video can be watched after the first
// stage, which is the fastest one.
func Stages(info Info) [][]Rendition {
	all := renditions(info)
	smallest := len(all) - 1
	stages := [][]Rendition{all[smallest:]}
	if smallest > 0 {
		stages = append(stages, all[:smallest])
	}
	if info.shortSide() >= leastAV1Side {
		// Players do not change the codec when the network gets slower, so AV1 needs the
		// small quality too.
		modern := make([]Rendition, 0, len(all))
		for _, r := range all {
			modern = append(modern, Rendition{AV1, r.Quality, r.BitrateKbps * av1Percent / 100})
		}
		stages = append(stages, modern)
	}
	return stages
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
		picked = append(picked, Rendition{H264, info.shortSide() / 2 * 2, smallest.BitrateKbps})
	}
	return picked
}

// segmentFrames is the length of a segment. It is a whole number of pictures, so that the
// segments of all qualities begin with the same picture and the player can switch.
func (i Info) segmentFrames() int64 {
	return i.Rate.frames(segmentSeconds * time.Second)
}

// Parts is how many parts the video is divided into.
func (i Info) Parts() int {
	length := partSegments * i.segmentFrames()
	return int(max(1, (i.Rate.frames(i.Duration)+length-1)/length))
}

// bounds are the first picture of a part and the one after its last.
func (i Info) bounds(part int) (first, end int64) {
	length := partSegments * i.segmentFrames()
	first = int64(part) * length
	if part == i.Parts()-1 {
		// The length comes from the header of the file, which can lie. Without the limit
		// a video of "one second" could keep the worker busy for hours.
		return first, i.Rate.frames(i.Duration + durationSlack)
	}
	return first, first + length
}

// EncodePart makes one part of the picture in every given quality. The file of a rendition
// is paths[i]. A part after the end of the picture is an empty file, because the
// sound can be longer.
func EncodePart(ctx context.Context, source string, info Info, part, threads int, rs []Rendition, paths []string) error {
	_, err := run(ctx, "ffmpeg", partArgs(source, info, part, threads, rs, paths)...)
	return err
}

func partArgs(source string, info Info, part, threads int, rs []Rendition, paths []string) []string {
	first, end := info.bounds(part)
	// One second of reserve, because the pictures of a file are not at exact moments.
	seek := max(0, info.Rate.micros(first)/1e6-1)
	args := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-threads", strconv.Itoa(threads)}, inputLimits...)
	if seek > 0 {
		// The pictures between the key frame and the seconds of reserve stay too. In a record
		// of a screen the picture at the border may have begun long before it.
		args = append(args, "-noaccurate_seek", "-ss", strconv.FormatInt(seek, 10))
	}
	args = append(args, "-i", source, "-filter_complex", partGraph(info.Rate, seek, first, end, rs))
	segment := strconv.FormatInt(info.segmentFrames(), 10)
	for i, r := range rs {
		args = append(args, "-map", fmt.Sprintf("[v%d]", i))
		args = append(args, encoder(r, threads)...)
		args = append(args,
			"-maxrate", fmt.Sprintf("%dk", r.BitrateKbps), "-bufsize", fmt.Sprintf("%dk", 2*r.BitrateKbps),
			"-g", segment, "-fps_mode", "passthrough",
			"-map_metadata", "-1", "-map_chapters", "-1", // may hold the place of recording
			"-f", "mp4", paths[i])
	}
	return args
}

// Settings names everything that the parts of a video depend on. Parts can be joined only
// when it is the same. The number of threads changes nothing that matters for it.
func Settings(ctx context.Context, info Info) (string, error) {
	version, err := run(ctx, "ffmpeg", "-version")
	if err != nil {
		return "", err
	}
	all := slices.Concat(Stages(info)...)
	args := partArgs("", info, info.Parts()-1, 1, all, make([]string, len(all)))
	sum := sha256.Sum256(append(version, strings.Join(args, "\n")...))
	return hex.EncodeToString(sum[:4]), nil
}

func encoder(r Rendition, threads int) []string {
	if r.Codec == AV1 {
		// The numbers are from experiments/video.
		return []string{"-c:v", "libsvtav1", "-preset", "8", "-crf", "38", "-svtav1-params", "lp=" + strconv.Itoa(threads)}
	}
	return []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-profile:v", "high",
		"-sc_threshold", "0", "-threads", strconv.Itoa(threads)}
}

// partGraph numbers the pictures from the beginning of the video, so the parts join
// without a lost or a repeated picture.
func partGraph(rate Rate, seek, first, end int64, rs []Rendition) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[0:v:0]setpts=PTS+%d/TB,fps=fps=%s:start_time=%.6f,trim=end_pts=%d,setpts=PTS-%d,split=%d",
		seek, rate, float64(rate.micros(first))/1e6, end, first, len(rs))
	for i := range rs {
		fmt.Fprintf(&b, "[s%d]", i)
	}
	for i, r := range rs {
		// The size is set by the short side after FFmpeg has turned the picture upright.
		fmt.Fprintf(&b, ";[s%d]scale='if(gt(iw,ih),-2,%d)':'if(gt(iw,ih),%d,-2)',setsar=1,format=yuv420p[v%d]", i, r.Quality, r.Quality, i)
	}
	return b.String()
}

// EncodeSound makes the sound of all qualities and, if the folder is given, the excerpts
// for moderation. The sound is not divided, because joined parts of it would click.
func EncodeSound(ctx context.Context, source string, info Info, path, excerpts string) ([]Excerpt, error) {
	args := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, inputLimits...)
	args = append(args,
		"-t", fmt.Sprintf("%.3f", (info.Duration+durationSlack).Seconds()), "-i", source,
		"-map", "0:a:0", "-af", "aresample=async=1:first_pts=0",
		"-c:a", "aac", "-b:a", strconv.Itoa(audioKbps)+"k", "-ac", "2", "-ar", "48000",
		"-map_metadata", "-1", "-map_chapters", "-1", "-f", "mp4", path)
	raw := filepath.Join(excerpts, "whole.raw")
	if excerpts != "" {
		args = append(args, audioArgs(raw)...)
	}
	if _, err := run(ctx, "ffmpeg", args...); err != nil || excerpts == "" {
		return nil, err
	}
	return split(raw, excerpts)
}

// sampling spreads the samples over the whole video.
func sampling(info Info) (gap time.Duration, limit int) {
	if info.IsShort() {
		return max(min(minShortFrameGap, info.Duration/leastShortFrames), info.Duration/maxShortFrames), maxShortFrames
	}
	return max(minFrameGap, info.Duration/maxFrames), maxFrames
}

// Samples are the moments whose pictures go to moderation.
func Samples(info Info) []time.Duration {
	gap, limit := sampling(info)
	moments := []time.Duration{}
	for at := time.Duration(0); at < info.Duration && len(moments) < limit; at += gap {
		moments = append(moments, at)
	}
	return moments
}

// Sample saves the first picture from the moment on as JPEG. No file appears after the
// end of the picture.
func Sample(ctx context.Context, source string, at time.Duration, path string) error {
	args := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-threads", "1"}, inputLimits...)
	_, err := run(ctx, "ffmpeg", append(args, "-ss", fmt.Sprintf("%.6f", at.Seconds()), "-i", source,
		"-map", "0:v:0", "-vf", fmt.Sprintf("scale=%d:-2,setsar=1,format=yuvj420p", previewWidth),
		"-frames:v", "1", "-q:v", "4", "-map_metadata", "-1", "-f", "image2", "-update", "1", path)...)
	return err
}

// Stream is a rendition that is ready to be stored: a playlist, the file with the
// properties of the stream and the segments.
type Stream struct {
	Playlist string
	Init     string
	Segments []string
	// Codecs is the value of CODECS in the main playlist. A device chooses by it.
	Codecs string
}

// Join makes HLS from the parts of one rendition. An empty path of the sound means a
// video without it. Nothing is encoded here.
func Join(ctx context.Context, info Info, parts []string, sound, dir string) (Stream, error) {
	list, err := joinList(ctx, info, parts)
	if err != nil {
		return Stream{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Stream{}, err
	}
	script := filepath.Join(dir, "parts.txt")
	if err := os.WriteFile(script, []byte(list), 0o600); err != nil {
		return Stream{}, err
	}
	args := []string{"-protocol_whitelist", "file", "-f", "concat", "-safe", "0", "-i", script}
	if sound != "" {
		args = append(args, "-i", sound, "-map", "1:a:0")
	}
	s, err := pack(ctx, dir, append(args, "-map", "0:v:0"))
	return s, errors.Join(err, os.Remove(script))
}

// Repack moves a stream in MPEG-TS to the new format without encoding it again.
func Repack(ctx context.Context, path, dir string) (Stream, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Stream{}, err
	}
	// The first picture and the first sound; "?" allows a video without sound. MPEG-TS has the
	// properties of the sound in every packet, and MP4 has them once.
	return pack(ctx, dir, []string{"-protocol_whitelist", "file", "-format_whitelist", "mpegts", "-i", path,
		"-map", "0:v:0", "-map", "0:a:0?", "-bsf:a", "aac_adtstoasc"})
}

// pack copies the chosen streams of the input into HLS.
func pack(ctx context.Context, dir string, input []string) (Stream, error) {
	s := Stream{Playlist: filepath.Join(dir, "index.m3u8"), Init: filepath.Join(dir, "init.mp4")}
	args := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, input...)
	args = append(args, "-c", "copy", "-map_metadata", "-1",
		// Every key frame begins a segment, and they are where the segments should be. The
		// real length would skip one that stands a moment too early.
		"-f", "hls", "-hls_time", "1", "-hls_playlist_type", "vod", "-hls_flags", "independent_segments",
		"-hls_segment_type", "fmp4", "-hls_fmp4_init_filename", filepath.Base(s.Init),
		"-hls_segment_filename", filepath.Join(dir, "%04d.m4s"), s.Playlist)
	if _, err := run(ctx, "ffmpeg", args...); err != nil {
		return Stream{}, err
	}
	var err error
	if s.Segments, err = filepath.Glob(filepath.Join(dir, "*.m4s")); err != nil {
		return Stream{}, err
	}
	if len(s.Segments) == 0 {
		return Stream{}, errors.New("ffmpeg made no segments")
	}
	header, err := os.ReadFile(s.Init)
	if err != nil {
		return Stream{}, err
	}
	if s.Codecs, err = codecs(header); err != nil {
		return Stream{}, err
	}
	return s, nil
}

// joinList describes the parts for FFmpeg with their exact lengths, so that rounding
// does not move the picture against the sound.
func joinList(ctx context.Context, info Info, parts []string) (string, error) {
	var b strings.Builder
	b.WriteString("ffconcat version 1.0\n")
	total, hasEnded := int64(0), false
	for i, path := range parts {
		n, err := countFrames(ctx, path)
		if err != nil {
			return "", err
		}
		first, end := info.bounds(i)
		if n > 0 && hasEnded {
			return "", fmt.Errorf("part %d has a picture after the end of the video", i)
		}
		hasEnded = n < end-first
		if n == 0 {
			continue
		}
		total = first + n
		fmt.Fprintf(&b, "file '%s'\nduration %dus\n", path, info.Rate.micros(total)-info.Rate.micros(first))
	}
	if total == 0 {
		return "", errors.New("the video has no pictures")
	}
	return b.String(), nil
}

func countFrames(ctx context.Context, path string) (int64, error) {
	out, err := run(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-format_whitelist", "mov",
		"-select_streams", "v:0", "-show_entries", "stream=nb_frames", "-of", "csv=p=0", path)
	if err != nil {
		return 0, err
	}
	text := strings.TrimSpace(string(out))
	if text == "" || text == "N/A" {
		return 0, nil
	}
	return strconv.ParseInt(text, 10, 64)
}
