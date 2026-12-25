package imageprep

import (
	"bytes"
	"encoding/binary"
	"iter"
)

// turn is the EXIF orientation from 1 to 8; 1 leaves the picture as it is.
type turn uint16

// source returns the number of the stored pixel that is shown at x, y of a
// square picture.
func (t turn) source(x, y, size int) int {
	last := size - 1
	switch t {
	case 2:
		x = last - x
	case 3:
		x, y = last-x, last-y
	case 4:
		y = last - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, last-x
	case 7:
		x, y = last-y, last-x
	case 8:
		x, y = last-y, x
	}
	return y*size + x
}

// orientation finds how to turn the picture. Broken EXIF data means no turn, as
// in browsers.
func orientation(file []byte) turn {
	const tagOrientation, typeShort = 0x0112, 3
	tiff := bytes.TrimPrefix(exif(file), []byte("Exif\x00\x00"))
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.LittleEndian
	if string(tiff[:2]) == "MM" {
		order = binary.BigEndian
	}
	start := uint64(order.Uint32(tiff[4:]))
	if start+2 > uint64(len(tiff)) {
		return 1
	}
	entries := tiff[start+2:]
	for range order.Uint16(tiff[start:]) {
		if len(entries) < 12 {
			break
		}
		value := order.Uint16(entries[8:])
		if order.Uint16(entries) == tagOrientation && order.Uint16(entries[2:]) == typeShort && value >= 1 && value <= 8 {
			return turn(value)
		}
		entries = entries[12:]
	}
	return 1
}

// exif returns the EXIF block of a JPEG, PNG or WebP file.
func exif(file []byte) []byte {
	switch {
	case bytes.HasPrefix(file, []byte("\xff\xd8")):
		return jpegEXIF(file[2:])
	case bytes.HasPrefix(file, []byte("RIFF")):
		for name, data := range webpChunks(file) {
			if name == "EXIF" {
				return data
			}
		}
	default:
		for name, data := range pngChunks(file) {
			if name == "eXIf" {
				return data
			}
		}
	}
	return nil
}

func jpegEXIF(rest []byte) []byte {
	const app1, startOfScan = 0xe1, 0xda
	for len(rest) >= 4 && rest[0] == 0xff && rest[1] != startOfScan {
		if rest[1] == 0xff { // markers may have extra bytes in front
			rest = rest[1:]
			continue
		}
		size := int(binary.BigEndian.Uint16(rest[2:]))
		if size < 2 || 2+size > len(rest) {
			return nil
		}
		// The same marker is used for XMP.
		if data := rest[4 : 2+size]; rest[1] == app1 && bytes.HasPrefix(data, []byte("Exif\x00\x00")) {
			return data
		}
		rest = rest[2+size:]
	}
	return nil
}

func isAnimatedPNG(file []byte) bool {
	for name := range pngChunks(file) {
		if name == "acTL" {
			return true
		}
	}
	return false
}

func pngChunks(file []byte) iter.Seq2[string, []byte] {
	rest, isPNG := bytes.CutPrefix(file, []byte("\x89PNG\r\n\x1a\n"))
	return func(yield func(string, []byte) bool) {
		for isPNG && len(rest) >= 12 {
			size := uint64(binary.BigEndian.Uint32(rest))
			if size+12 > uint64(len(rest)) || !yield(string(rest[4:8]), rest[8:8+size]) {
				return
			}
			rest = rest[size+12:]
		}
	}
}

func webpChunks(file []byte) iter.Seq2[string, []byte] {
	return func(yield func(string, []byte) bool) {
		if len(file) < 12 {
			return
		}
		for rest := file[12:]; len(rest) >= 8; {
			size := uint64(binary.LittleEndian.Uint32(rest[4:]))
			if size+8 > uint64(len(rest)) || !yield(string(rest[:4]), rest[8:8+size]) {
				return
			}
			rest = rest[min(8+size+size%2, uint64(len(rest))):]
		}
	}
}
