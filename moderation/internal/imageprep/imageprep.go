// Package imageprep turns an image file into the input of the image model.
package imageprep

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // decoder
	_ "image/png"  // decoder
	"math"

	_ "golang.org/x/image/webp" // decoder
)

// Size is the width and the height of the model input.
const Size = 224

// Limits of the unpacked image. The size of the file says nothing about it: 2 MB
// can unpack to gigabytes. Decoders need up to about 16 bytes for a pixel, so
// one image takes at most about 250 MB. The side is limited too, because rows
// are kept while the height gets smaller.
const (
	maxPixels = 16_000_000
	maxSide   = 16_384
)

var errAnimated = errors.New("the image is animated")

// Pixels returns the picture as three planes (red, green, blue) of Size x Size
// values from -1 to 1, the way a browser shows it: turned as EXIF says and with
// a white page behind transparent parts.
func Pixels(file []byte) ([]float32, error) {
	// Only the first picture would be checked, and browsers show all of them. The
	// WebP decoder refuses animations itself.
	if isAnimatedPNG(file) {
		return nil, errAnimated
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(file))
	if err != nil {
		return nil, fmt.Errorf("read the size: %w", err)
	}
	if config.Width < 1 || config.Height < 1 {
		return nil, errors.New("the image is empty")
	}
	if config.Width > maxSide || config.Height > maxSide || config.Width*config.Height > maxPixels {
		return nil, fmt.Errorf("the image of %dx%d is too large", config.Width, config.Height)
	}
	img, format, err := image.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, fmt.Errorf("unpack: %w", err)
	}
	pix := shrink(img, format == "webp", Size, Size)
	turn := orientation(file)
	out := make([]float32, 3*Size*Size)
	for y := range Size {
		for x := range Size {
			// The input is a square, so it can be turned after the resizing.
			from := 3 * turn.source(x, y, Size)
			for c := range 3 {
				out[(c*Size+y)*Size+x] = (float32(pix[from+c])/255 - 0.5) / 0.5
			}
		}
	}
	return out, nil
}

// rows returns a function that writes one row of the picture as RGB with a step
// of four bytes. The converted picture never stays in memory as a whole.
func rows(img image.Image, isWebP bool) func(y int) []uint8 {
	b := img.Bounds()
	row := image.NewRGBA(image.Rect(0, 0, b.Dx(), 1))
	if isWebP {
		var alpha *image.NYCbCrA
		video, ok := img.(*image.YCbCr)
		if withAlpha, isTransparent := img.(*image.NYCbCrA); isTransparent {
			alpha, video, ok = withAlpha, &withAlpha.YCbCr, true
		}
		if ok {
			return func(y int) []uint8 {
				for x := range b.Dx() {
					c := video.YCbCrAt(b.Min.X+x, b.Min.Y+y)
					p := row.Pix[4*x : 4*x+3]
					p[0], p[1], p[2] = videoToRGB(c.Y, c.Cb, c.Cr)
					if alpha != nil {
						a := int(alpha.A[alpha.AOffset(b.Min.X+x, b.Min.Y+y)])
						for i := range p {
							p[i] = clip((int(p[i])*a + 255*(255-a) + 127) / 255)
						}
					}
				}
				return row.Pix
			}
		}
	}
	return func(y int) []uint8 {
		draw.Draw(row, row.Rect, image.White, image.Point{}, draw.Src)
		draw.Draw(row, row.Rect, img, image.Pt(b.Min.X, b.Min.Y+y), draw.Over)
		return row.Pix
	}
}

// videoToRGB is the BT.601 conversion for the limited range, in 16-bit
// fractions. Lossy WebP keeps video colors (brightness from 16 to 235), but the
// decoder gives them the type of JPEG colors (from 0 to 255), so the usual
// conversion makes the picture pale.
func videoToRGB(y, cb, cr uint8) (r, g, b uint8) {
	luma := 76309*(int(y)-16) + 1<<15
	u, v := int(cb)-128, int(cr)-128
	return clip((luma + 104597*v) >> 16), clip((luma - 25675*u - 53279*v) >> 16), clip((luma + 132201*u) >> 16)
}

// precision is the number of fraction bits in the filter weights of Pillow.
const precision = 32 - 8 - 2

// window holds the weights of the source pixels that make one output pixel.
type window struct {
	first   int
	weights []int
}

// windows follows the bilinear filter of Pillow: when the picture gets smaller,
// the filter covers all source pixels. The resizers of golang.org/x/image round
// differently, and the model must see the pixels it was trained on.
func windows(in, out int) []window {
	scale := float64(in) / float64(out)
	support := max(scale, 1)
	result := make([]window, out)
	for i := range result {
		center := (float64(i) + 0.5) * scale
		first := max(int(center-support+0.5), 0)
		last := min(int(center+support+0.5), in)
		weights := make([]float64, last-first)
		var sum float64
		for j := range weights {
			distance := math.Abs((float64(first+j) - center + 0.5) / support)
			weights[j] = max(1-distance, 0)
			sum += weights[j]
		}
		fixed := make([]int, len(weights))
		for j, w := range weights {
			fixed[j] = int(w/sum*(1<<precision) + 0.5)
		}
		result[i] = window{first: first, weights: fixed}
	}
	return result
}

// shrink returns the picture in the new size, three bytes for a pixel. It works
// in two passes with 8-bit values between them, like Pillow.
func shrink(img image.Image, isWebP bool, width, height int) []uint8 {
	b := img.Bounds()
	narrow := make([]uint8, 3*width*b.Dy())
	columns := windows(b.Dx(), width)
	row := rows(img, isWebP)
	for y := range b.Dy() {
		src := row(y)
		for x, w := range columns {
			blend(narrow[3*(y*width+x):], src[4*w.first:], 4, w.weights)
		}
	}
	out := make([]uint8, 3*width*height)
	for y, w := range windows(b.Dy(), height) {
		for x := range width {
			blend(out[3*(y*width+x):], narrow[3*(w.first*width+x):], 3*width, w.weights)
		}
	}
	return out
}

// blend writes one pixel: the weighted sum of source pixels that are step bytes
// apart.
func blend(dst, src []uint8, step int, weights []int) {
	r, g, b := 1<<(precision-1), 1<<(precision-1), 1<<(precision-1)
	for i, w := range weights {
		p := src[i*step : i*step+3]
		r += int(p[0]) * w
		g += int(p[1]) * w
		b += int(p[2]) * w
	}
	dst[0] = clip(r >> precision)
	dst[1] = clip(g >> precision)
	dst[2] = clip(b >> precision)
}

func clip(v int) uint8 {
	return uint8(min(max(v, 0), 255)) // #nosec G115 -- the value is in range
}
