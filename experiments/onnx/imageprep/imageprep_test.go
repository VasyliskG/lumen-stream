package imageprep

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"
)

// The expected bytes come from Pillow 13: Image.resize(size, Image.BILINEAR).
func TestResizeMatchesPillow(t *testing.T) {
	tests := map[string]struct {
		srcWidth, srcHeight, width, height int
		want                               []uint8
	}{
		"smaller": {7, 5, 3, 2, []uint8{130, 139, 101, 116, 119, 142, 150, 133, 134, 93, 164, 115, 145, 118, 120, 177, 95, 115}},
		"larger": {2, 2, 4, 3, []uint8{
			0, 38, 90, 39, 88, 86, 117, 187, 78, 156, 236, 74,
			91, 43, 137, 98, 93, 133, 111, 191, 124, 117, 239, 119,
			182, 48, 184, 156, 97, 179, 104, 194, 169, 78, 242, 164,
		}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			src := rgbImage{width: tt.srcWidth, height: tt.srcHeight}
			for i := range 3 * tt.srcWidth * tt.srcHeight {
				src.pix = append(src.pix, uint8((i*i*7+i*31)%256))
			}
			if got := resize(src, tt.width, tt.height).pix; !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestVideoColorsUseTheFullRange(t *testing.T) {
	for _, tt := range []struct{ luma, want uint8 }{{16, 0}, {235, 255}, {0, 0}, {255, 255}} {
		img := image.NewYCbCr(image.Rect(0, 0, 1, 1), image.YCbCrSubsampleRatio444)
		img.Y[0], img.Cb[0], img.Cr[0] = tt.luma, 128, 128
		if got := toRGB(img, true).pix; !slices.Equal(got, []uint8{tt.want, tt.want, tt.want}) {
			t.Errorf("brightness %d: got %v, want %d", tt.luma, got, tt.want)
		}
	}
}

func TestPixelsAreScaledPlanesWithoutTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for y := range 2 {
		for x := range 3 {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 51, A: 10})
		}
	}
	var file bytes.Buffer
	if err := png.Encode(&file, img); err != nil {
		t.Fatal(err)
	}
	pixels, err := Pixels(file.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for c, want := range []float32{1, -1, -0.6} {
		if got := pixels[c*Size*Size+7]; max(got-want, want-got) > 1e-6 {
			t.Errorf("plane %d: got %v, want %v", c, got, want)
		}
	}
}

func TestPixelsRejectsBrokenFile(t *testing.T) {
	if _, err := Pixels([]byte("not an image")); err == nil {
		t.Error("want an error")
	}
}
