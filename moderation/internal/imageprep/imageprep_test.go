package imageprep

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"runtime"
	"slices"
	"testing"
)

// Pillow made these files; Go has no WebP encoder.
const (
	// Red on the left, blue on the right, 32x16, EXIF says to turn it clockwise.
	turnedWebP = "UklGRn4AAABXRUJQVlA4WAoAAAAIAAAAHwAADwAAVlA4ID4AAACQAgCdASogABAAAoBCJaACdMoRwN6B+Kv4AARGMAD+7U3f9TO2ZU3/7m2WKv7o/+Ww+g7/Yr/fWy4538AAAEVYSUYaAAAATU0AKgAAAAgAAQESAAMAAAABAAYAAAAAAAA="
	// Black, 16x16, the left half is transparent.
	transparentWebP = "UklGRlAAAABXRUJQVlA4WAoAAAAQAAAADwAADwAAQUxQSBIAAAABDzD/ERFCLJjMX7o7g4j+hy5WUDggGAAAADABAJ0BKhAAEAACgEIlpAADcAD++dBAAA=="
	animatedWebP    = "UklGRgIBAABXRUJQVlA4WAoAAAACAAAAHwAADwAAQU5JTQYAAAAAAAAAAABBTk1GaAAAAAAAAAAAAB8AAA8AAGQAAAJWUDggUAAAAFABAJ0BKiAAEAABQCYloAAD2UAA/vBsr//8pX/xu/3ZdBv//5l5//ziL//nEX/mXn/HST//toH//toH/20D/7Us//6rH//1WP/1WP/1goAAQU5NRmYAAAAAAAAAAAAfAAAPAABkAAAAVlA4IE4AAABUAQCdASogABAAAAAmJaAAA9lAAP75fb///mXn//OIv/+cRf+Zef/oV6y++ka/0DWc//9uR//9uR/+3I//bkf//U6f/+p0/+p0/+nOAAA="
)

func decode64(t *testing.T, text string) []byte {
	t.Helper()
	file, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var file bytes.Buffer
	if err := png.Encode(&file, img); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

// pngChunk adds a chunk after the header of a PNG file.
func pngChunk(file []byte, name string, data []byte) []byte {
	const afterHeader = 8 + 25
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	chunk = append(append(chunk, name...), data...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	return slices.Insert(bytes.Clone(file), afterHeader, chunk...)
}

// tiff is an EXIF block with the orientation after another tag.
func tiff(order binary.AppendByteOrder, mark string, orientation uint16) []byte {
	b := order.AppendUint16([]byte(mark), 42)
	b = order.AppendUint32(b, 8)
	b = order.AppendUint16(b, 2)
	for _, entry := range [][2]uint16{{0x0100, 7}, {0x0112, orientation}} {
		b = order.AppendUint16(b, entry[0])
		b = order.AppendUint16(b, 3)
		b = order.AppendUint32(b, 1)
		b = order.AppendUint16(b, entry[1])
		b = order.AppendUint16(b, 0)
	}
	return order.AppendUint32(b, 0)
}

// at returns the color of the model input, x and y are from 0 to 1.
func at(pixels []float32, x, y float64) color.RGBA {
	i := int(y*Size)*Size + int(x*Size)
	channel := func(c int) uint8 { return uint8((pixels[c*Size*Size+i]*0.5+0.5)*255 + 0.5) }
	return color.RGBA{channel(0), channel(1), channel(2), 255}
}

func near(a, b color.RGBA) bool {
	diff := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return diff(a.R, b.R) < 40 && diff(a.G, b.G) < 40 && diff(a.B, b.B) < 40
}

// The expected bytes come from Pillow 13: Image.resize(size, Image.BILINEAR).
func TestShrinkMatchesPillow(t *testing.T) {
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
			src := image.NewNRGBA(image.Rect(0, 0, tt.srcWidth, tt.srcHeight))
			for i := range tt.srcWidth * tt.srcHeight {
				value := func(c int) uint8 { n := 3*i + c; return uint8((n*n*7 + n*31) % 256) }
				src.SetNRGBA(i%tt.srcWidth, i/tt.srcWidth, color.NRGBA{value(0), value(1), value(2), 255})
			}
			if got := shrink(src, false, tt.width, tt.height); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestVideoColorsUseTheFullRange(t *testing.T) {
	for _, tt := range []struct{ luma, want uint8 }{{16, 0}, {235, 255}, {0, 0}, {255, 255}} {
		if r, g, b := videoToRGB(tt.luma, 128, 128); r != tt.want || g != tt.want || b != tt.want {
			t.Errorf("brightness %d: got %d, %d, %d, want %d", tt.luma, r, g, b, tt.want)
		}
	}
}

func TestPixelsAreScaledPlanes(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for i := range 6 {
		img.SetNRGBA(i%3, i/3, color.NRGBA{255, 0, 51, 255})
	}
	pixels, err := Pixels(encodePNG(t, img))
	if err != nil {
		t.Fatal(err)
	}
	for c, want := range []float32{1, -1, -0.6} {
		if got := pixels[c*Size*Size+7]; max(got-want, want-got) > 1e-6 {
			t.Errorf("plane %d: got %v, want %v", c, got, want)
		}
	}
}

// A picture can be drawn with transparency alone, so it must not be dropped.
func TestTransparentPartsAreWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := range 256 {
		if i%16 >= 8 {
			img.SetNRGBA(i%16, i/16, color.NRGBA{A: 255})
		}
	}
	for name, file := range map[string][]byte{"PNG": encodePNG(t, img), "WebP": decode64(t, transparentWebP)} {
		pixels, err := Pixels(file)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		left, right := at(pixels, 0.2, 0.5), at(pixels, 0.8, 0.5)
		if !near(left, color.RGBA{255, 255, 255, 255}) || !near(right, color.RGBA{0, 0, 0, 255}) {
			t.Errorf("%s: left %v, right %v, want white and black", name, left, right)
		}
	}
}

func TestOrientation(t *testing.T) {
	colors := map[rune]color.RGBA{
		'A': {250, 20, 20, 255}, 'B': {20, 200, 20, 255}, 'C': {20, 20, 250, 255}, 'D': {240, 240, 20, 255},
	}
	stored := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			stored.SetRGBA(x, y, colors[rune("ABCD"[y/16*2+x/32])])
		}
	}
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, stored, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	// Corners as a person sees them: top left, top right, bottom left, bottom right.
	for i, want := range []string{"ABCD", "BADC", "DCBA", "CDAB", "ACBD", "CADB", "DBCA", "BDAC"} {
		orientation := uint16(i + 1)
		block := append([]byte("Exif\x00\x00"), tiff(binary.BigEndian, "MM", orientation)...)
		segment := append(binary.BigEndian.AppendUint16([]byte("\xff\xe1"), uint16(len(block)+2)), block...)
		for name, file := range map[string][]byte{
			"JPEG": slices.Insert(bytes.Clone(plain.Bytes()), 2, segment...),
			"PNG":  pngChunk(encodePNG(t, stored), "eXIf", tiff(binary.LittleEndian, "II", orientation)),
		} {
			pixels, err := Pixels(file)
			if err != nil {
				t.Fatal(err)
			}
			for corner, letter := range want {
				got := at(pixels, 0.25+0.5*float64(corner%2), 0.25+0.5*float64(corner/2))
				if !near(got, colors[letter]) {
					t.Errorf("%s, orientation %d, corner %d: got %v, want %c", name, orientation, corner, got, letter)
				}
			}
		}
	}

	pixels, err := Pixels(decode64(t, turnedWebP))
	if err != nil {
		t.Fatal(err)
	}
	if top, bottom := at(pixels, 0.5, 0.2), at(pixels, 0.5, 0.8); !near(top, colors['A']) || !near(bottom, colors['C']) {
		t.Errorf("WebP: top %v, bottom %v, want red and blue", top, bottom)
	}
}

func TestBrokenEXIFMeansNoTurn(t *testing.T) {
	good := tiff(binary.LittleEndian, "II", 6)
	file := encodePNG(t, image.NewGray(image.Rect(0, 0, 2, 2)))
	const end = 8 + 2 + 2*12 // of the entry with the orientation
	for length := range end {
		if got := orientation(pngChunk(file, "eXIf", good[:length])); got != 1 {
			t.Errorf("first %d bytes: orientation = %d, want 1", length, got)
		}
	}
	for name, block := range map[string][]byte{
		"unknown value": tiff(binary.LittleEndian, "II", 9),
		"far offset":    []byte("II*\x00\xff\xff\xff\xff\x00\x00"),
	} {
		if got := orientation(pngChunk(file, "eXIf", block)); got != 1 {
			t.Errorf("%s: orientation = %d, want 1", name, got)
		}
	}
}

func TestPixelsRefuses(t *testing.T) {
	small := encodePNG(t, image.NewGray(image.Rect(0, 0, 8, 8)))
	sized := func(width, height uint32) []byte {
		file := bytes.Clone(small)
		binary.BigEndian.PutUint32(file[16:], width)
		binary.BigEndian.PutUint32(file[20:], height)
		binary.BigEndian.PutUint32(file[29:], crc32.ChecksumIEEE(file[12:29]))
		return file
	}
	animated := pngChunk(small, "acTL", make([]byte, 8))
	for name, file := range map[string][]byte{
		"nothing":       nil,
		"not an image":  []byte("not an image"),
		"cut off":       small[:len(small)-20],
		"animated PNG":  animated,
		"animated WebP": decode64(t, animatedWebP),
	} {
		if _, err := Pixels(file); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := Pixels(animated); !errors.Is(err, errAnimated) {
		t.Errorf("animated PNG: %v, want %v", err, errAnimated)
	}

	// Unpacking would need from 64 MB to gigabytes, the refusal must not.
	for _, size := range [][2]uint32{{4001, 4000}, {60_000, 60_000}, {16_385, 1}, {1, 16_385}} {
		file := sized(size[0], size[1])
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := Pixels(file)
		runtime.ReadMemStats(&after)
		if err == nil {
			t.Errorf("%dx%d: want an error", size[0], size[1])
		}
		allocated := after.TotalAlloc - before.TotalAlloc
		if allocated > 100_000 {
			t.Errorf("%dx%d: the refusal took %d bytes", size[0], size[1], allocated)
		}
	}
}
