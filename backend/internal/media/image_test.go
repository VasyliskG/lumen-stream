package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// exifBlock has the mark to turn the picture and a place: GPS latitude 50 degrees north.
func exifBlock(orientation uint16) []byte {
	var b bytes.Buffer
	put := func(values ...any) {
		for _, v := range values {
			_ = binary.Write(&b, binary.BigEndian, v) // a buffer takes everything
		}
	}
	b.WriteString("MM\x00*")
	put(uint32(8), uint16(2))
	put(uint16(0x0112), uint16(3), uint32(1), orientation, uint16(0))
	put(uint16(0x8825), uint16(4), uint32(1), uint32(38), uint32(0))
	put(uint16(2))
	put(uint16(1), uint16(2), uint32(2), []byte("N\x00\x00\x00"))
	put(uint16(2), uint16(5), uint32(3), uint32(68), uint32(0))
	put(uint32(50), uint32(1), uint32(27), uint32(1), uint32(0), uint32(1))
	return b.Bytes()
}

// photo is a JPEG from a phone: the left half is red, the right half is blue.
func photo(t *testing.T, width, height int, exif []byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: 255, A: 255})
			if x >= width/2 {
				img.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, img, nil); err != nil {
		t.Fatal(err)
	}
	block := append([]byte("Exif\x00\x00"), exif...)
	header := []byte{0xff, 0xd8, 0xff, 0xe1, byte((len(block) + 2) >> 8), byte(len(block) + 2)}
	return append(append(header, block...), plain.Bytes()[2:]...)
}

func decodeImage(t *testing.T, path string) image.Image {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // a file of this test
	if err != nil {
		t.Fatal(err)
	}
	for _, mark := range []string{"Exif", "MM\x00*", "II*\x00", "http://ns.adobe.com"} {
		if bytes.Contains(data, []byte(mark)) {
			t.Errorf("the result has metadata: %q", mark)
		}
	}
	if len(data) > MaxImageSize {
		t.Errorf("the result has %d bytes", len(data))
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func isRed(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > 0xc000 && g < 0x4000 && b < 0x4000
}

func TestConvertImageTurnsAndCleans(t *testing.T) {
	requireFFmpeg(t)
	// 6 means that the top of the picture is on the right side of the file.
	source := writeFile(t, "source", photo(t, 2000, 1000, exifBlock(6)))
	result := filepath.Join(t.TempDir(), "result")
	width, height, err := ConvertImage(t.Context(), source, result)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeImage(t, result)
	if width != 800 || height != 1600 || img.Bounds().Dx() != width || img.Bounds().Dy() != height {
		t.Errorf("size = %dx%d, file %v, want 800x1600", width, height, img.Bounds())
	}
	if !isRed(img.At(400, 100)) || isRed(img.At(400, 1500)) {
		t.Errorf("the picture is not turned: top %v, bottom %v", img.At(400, 100), img.At(400, 1500))
	}
}

func TestConvertImageFormats(t *testing.T) {
	requireFFmpeg(t)
	transparent := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	var clear bytes.Buffer
	if err := png.Encode(&clear, transparent); err != nil {
		t.Fatal(err)
	}
	noise := image.NewRGBA(image.Rect(0, 0, 1600, 1600))
	for i := range noise.Pix {
		noise.Pix[i] = byte(rand.IntN(256)) //nolint:gosec // only a picture that is hard to compress
	}
	var hard bytes.Buffer
	if err := png.Encode(&hard, noise); err != nil {
		t.Fatal(err)
	}
	webp, err := os.ReadFile(generate(t, "a.webp", "-f", "lavfi", "-i", "testsrc2=size=320x200", "-frames:v", "1"))
	if err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		source        string
		width, height int
		isWhite       bool
	}{
		"transparent PNG": {writeFile(t, "a", clear.Bytes()), 64, 32, true},
		"noise":           {writeFile(t, "b", hard.Bytes()), 1600, 1600, false},
		"WebP":            {writeFile(t, "c", webp), 320, 200, false},
	} {
		result := filepath.Join(t.TempDir(), "result")
		width, height, err := ConvertImage(t.Context(), tc.source, result)
		if err != nil || width != tc.width || height != tc.height {
			t.Errorf("%s: size = %dx%d, error = %v", name, width, height, err)
			continue
		}
		img := decodeImage(t, result)
		if r, g, b, _ := img.At(5, 5).RGBA(); tc.isWhite && min(r, g, b) < 0xf000 {
			t.Errorf("%s: the background is %v", name, img.At(5, 5))
		}
	}
}

func TestConvertImageRefuses(t *testing.T) {
	requireFFmpeg(t)
	video := generate(t, "a.mp4", picture("320x240", 1)...)
	gif := generate(t, "a.gif", picture("320x240", 1)...)
	secret := writeFile(t, "secret.jpg", photo(t, 64, 64, nil))
	small := writeFile(t, "small", photo(t, 200, 8, nil))
	for name, source := range map[string]string{
		"text": writeFile(t, "a", []byte("<svg xmlns='http://www.w3.org/2000/svg'/>")),
		// A playlist would make FFmpeg open another file.
		"playlist": writeFile(t, "b", []byte("ffconcat version 1.0\nfile '"+secret+"'\n")),
		"video":    video, "GIF": gif, "empty": writeFile(t, "c", nil), "too small": small,
		"cut": writeFile(t, "d", photo(t, 64, 64, nil)[:40]),
	} {
		if _, _, err := ConvertImage(t.Context(), source, filepath.Join(t.TempDir(), "result")); !errors.Is(err, ErrNotImage) {
			t.Errorf("%s: error = %v, want ErrNotImage", name, err)
		}
	}
}
