// Package imageprep turns an image file into the input of the image model.
package imageprep

import (
	"bytes"
	"image"
	"image/color"
	_ "image/jpeg" // decoder
	_ "image/png"  // decoder
	"math"

	_ "golang.org/x/image/webp" // decoder
)

// Size is the width and the height of the model input.
const Size = 224

// Pixels returns the picture as three planes (red, green, blue) of Size x Size
// values from -1 to 1. Transparency is dropped, as Pillow does it.
func Pixels(file []byte) ([]float32, error) {
	img, format, err := image.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, err
	}
	rgb := resize(toRGB(img, format == "webp"), Size, Size)
	out := make([]float32, 3*Size*Size)
	for i := range Size * Size {
		for c := range 3 {
			out[c*Size*Size+i] = (float32(rgb.pix[3*i+c])/255 - 0.5) / 0.5
		}
	}
	return out, nil
}

// rgbImage keeps three bytes per pixel, row by row.
type rgbImage struct {
	width, height int
	pix           []uint8
}

// toRGB drops transparency. Lossy WebP keeps video colors (brightness from 16 to
// 235), but the decoder gives them the type of JPEG colors (from 0 to 255), so
// the usual conversion makes the picture pale.
func toRGB(img image.Image, videoColors bool) rgbImage {
	b := img.Bounds()
	out := rgbImage{width: b.Dx(), height: b.Dy(), pix: make([]uint8, 0, 3*b.Dx()*b.Dy())}
	if withAlpha, ok := img.(*image.NYCbCrA); ok {
		img = &withAlpha.YCbCr
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			switch img := img.(type) {
			// The common case without an allocation for every pixel.
			case *image.YCbCr:
				c := img.YCbCrAt(x, y)
				convert := color.YCbCrToRGB
				if videoColors {
					convert = videoToRGB
				}
				r, g, b := convert(c.Y, c.Cb, c.Cr)
				out.pix = append(out.pix, r, g, b)
			default:
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				out.pix = append(out.pix, c.R, c.G, c.B)
			}
		}
	}
	return out
}

// videoToRGB is the BT.601 conversion for the limited range, in 16-bit fractions.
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

// resize works in two passes with 8-bit values between them, like Pillow.
func resize(src rgbImage, width, height int) rgbImage {
	if src.width != width {
		dst := rgbImage{width: width, height: src.height, pix: make([]uint8, 3*width*src.height)}
		columns := windows(src.width, width)
		for y := range src.height {
			for x, w := range columns {
				blend(dst.pix[3*(y*width+x):], src.pix[3*(y*src.width+w.first):], 3, w.weights)
			}
		}
		src = dst
	}
	if src.height != height {
		dst := rgbImage{width: width, height: height, pix: make([]uint8, 3*width*height)}
		for y, w := range windows(src.height, height) {
			for x := range width {
				blend(dst.pix[3*(y*width+x):], src.pix[3*(w.first*width+x):], 3*width, w.weights)
			}
		}
		src = dst
	}
	return src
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
