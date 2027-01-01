package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// The format of the excerpts is the one that the moderation service takes.
const (
	audioRate  = 16000
	sampleSize = 2
	bytesPerMs = audioRate * sampleSize / 1000

	excerptLength = time.Minute
	// excerptOverlap keeps a phrase whole when it stands on a border.
	excerptOverlap = 2 * time.Second
)

// Excerpt is a WAV file with a part of the sound.
type Excerpt struct {
	Start time.Duration
	Path  string
}

// audioArgs adds the whole sound as raw samples to the outputs of FFmpeg.
func audioArgs(path string) []string {
	return []string{
		"-map", "0:a:0", "-ac", "1", "-ar", fmt.Sprint(audioRate),
		// Sound that begins later than the picture gets silence, so the times of the
		// excerpts are the times of the video.
		"-af", "aresample=async=1:first_pts=0",
		"-c:a", "pcm_s16le", "-f", "s16le", path,
	}
}

// Sound cuts the sound of a file with all the segments of one quality. The result is
// empty for a video without sound.
func Sound(ctx context.Context, path, dir string) ([]Excerpt, error) {
	limits := []string{"-v", "error", "-protocol_whitelist", "file", "-format_whitelist", segmentFormats}
	found, err := run(ctx, "ffprobe", append(limits,
		"-select_streams", "a:0", "-show_entries", "stream=codec_type", "-of", "csv=p=0", path)...)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(found)) == 0 {
		return nil, nil
	}
	raw := filepath.Join(dir, "whole.raw")
	args := append([]string{"-hide_banner", "-nostdin", "-y"}, limits...)
	if _, err := run(ctx, "ffmpeg", append(append(args, "-i", path), audioArgs(raw)...)...); err != nil {
		return nil, err
	}
	return split(raw, dir)
}

// split cuts the raw samples into WAV files that overlap, and removes the source.
func split(raw, dir string) (excerpts []Excerpt, err error) {
	file, err := os.Open(raw) //nolint:gosec // our own temporary file
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close(), os.Remove(raw)) }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size() / sampleSize * sampleSize
	const length, overlap = int64(excerptLength/time.Millisecond) * bytesPerMs, int64(excerptOverlap/time.Millisecond) * bytesPerMs
	for start := int64(0); start < size; start += length - overlap {
		if start > 0 && size-start <= overlap {
			break // the previous excerpt has all of it
		}
		e := Excerpt{
			Start: time.Duration(start/bytesPerMs) * time.Millisecond,
			Path:  filepath.Join(dir, fmt.Sprintf("%d.wav", start)),
		}
		part := io.NewSectionReader(file, start, min(length, size-start))
		if err := writeWAV(e.Path, part); err != nil {
			return nil, err
		}
		excerpts = append(excerpts, e)
	}
	return excerpts, nil
}

func writeWAV(path string, samples *io.SectionReader) (err error) {
	file, err := os.Create(path) //nolint:gosec // our own temporary file
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	size := uint32(samples.Size()) //nolint:gosec // at most a minute
	header := struct {
		Riff       [4]byte
		RiffSize   uint32
		Wave       [8]byte
		FormatSize uint32
		Format     uint16
		Channels   uint16
		Rate       uint32
		ByteRate   uint32
		Block      uint16
		Bits       uint16
		Data       [4]byte
		DataSize   uint32
	}{
		Riff: [4]byte([]byte("RIFF")), RiffSize: 36 + size, Wave: [8]byte([]byte("WAVEfmt ")), FormatSize: 16,
		Format: 1, Channels: 1, Rate: audioRate, ByteRate: audioRate * sampleSize, Block: sampleSize, Bits: 8 * sampleSize,
		Data: [4]byte([]byte("data")), DataSize: size,
	}
	out := bufio.NewWriter(file)
	if err := binary.Write(out, binary.LittleEndian, header); err != nil {
		return err
	}
	if _, err := io.Copy(out, samples); err != nil {
		return err
	}
	return out.Flush()
}
