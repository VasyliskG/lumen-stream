package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// ErrNotImage means that the file is not a picture that can be shown.
var ErrNotImage = errors.New("the file is not a supported image")

const (
	minImageSide = 16
	maxImageSide = 12000
	// maxImagePixels bounds the memory of a decoder: a small file can hold a huge picture.
	maxImagePixels = 60_000_000
	// imageSide is the longest side of a converted image.
	imageSide = 1600
	// MaxImageSize is how large a converted image may be.
	MaxImageSize = 1 << 20
	// imageTimeout stops a file that keeps a decoder busy.
	imageTimeout = 30 * time.Second
)

var imageLimits = []string{
	"-protocol_whitelist", "file",
	"-format_whitelist", "jpeg_pipe,png_pipe,webp_pipe",
}

// imageQualities are tried from the best one until the file is small enough.
var imageQualities = []int{3, 6, 12, 31}

// ConvertImage writes the picture as a JPEG of a moderate size and returns its width and
// height. Only the pixels go to the new file, so it cannot tell where the picture was
// taken, and a file that is also something else becomes harmless. The names have no
// extension: with one FFmpeg would choose the format by it and not by the content.
func ConvertImage(ctx context.Context, source, result string) (width, height int, err error) {
	limited, cancel := context.WithTimeout(ctx, imageTimeout)
	defer cancel()
	width, height, err = convertImage(limited, source, result)
	if err == nil || ctx.Err() != nil {
		return width, height, err
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) || limited.Err() != nil {
		return 0, 0, fmt.Errorf("%w: %w", ErrNotImage, err)
	}
	return 0, 0, err
}

func convertImage(ctx context.Context, source, result string) (width, height int, err error) {
	width, height, err = imageSize(ctx, source)
	if err != nil {
		return 0, 0, err
	}
	if min(width, height) < minImageSide || max(width, height) > maxImageSide || width*height > maxImagePixels {
		return 0, 0, fmt.Errorf("%w: %dx%d", ErrNotImage, width, height)
	}
	// Transparent places become white. The side data goes away at the end, because it holds
	// the mark to turn the picture, which is applied first, and maybe the whole EXIF block.
	filter := fmt.Sprintf("[0:v:0]scale=w='min(iw,%[1]d)':h='min(ih,%[1]d)':force_original_aspect_ratio=decrease,"+
		"format=rgba,split[a][b];[a]drawbox=color=white:thickness=fill:replace=1[back];"+
		"[back][b]overlay=format=rgb,format=yuvj420p,sidedata=mode=delete[out]", imageSide)
	for _, quality := range imageQualities {
		args := append([]string{"-v", "error", "-nostdin", "-y"}, imageLimits...)
		args = append(args, "-i", source, "-filter_complex", filter, "-map", "[out]", "-frames:v", "1",
			"-map_metadata", "-1", "-c:v", "mjpeg", "-q:v", strconv.Itoa(quality), "-f", "image2", "-update", "1", result)
		if _, err := run(ctx, "ffmpeg", args...); err != nil {
			return 0, 0, err
		}
		info, err := os.Stat(result)
		if err != nil {
			return 0, 0, fmt.Errorf("%w: %w", ErrNotImage, err) // no frame in the file
		}
		if info.Size() <= MaxImageSize {
			return imageSize(ctx, result)
		}
	}
	return 0, 0, fmt.Errorf("%w: the result is too large", ErrNotImage)
}

func imageSize(ctx context.Context, path string) (width, height int, err error) {
	args := append([]string{"-v", "error"}, imageLimits...)
	out, err := run(ctx, "ffprobe", append(args, "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "json", path)...)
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
	if len(probe.Streams) == 0 {
		return 0, 0, ErrNotImage
	}
	return probe.Streams[0].Width, probe.Streams[0].Height, nil
}
