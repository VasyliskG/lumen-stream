package media

import (
	"bytes"
	"errors"
	"fmt"
)

// codecs reads the names of the codecs as RFC 6381 writes them, for example
// "avc1.64001f,mp4a.40.2", from the first file of a fragmented MP4.
func codecs(header []byte) (string, error) {
	var name string
	// The name of a box is followed by its content: for H.264 by the version, the profile,
	// the limits and the level, for AV1 by the version and two bytes with the rest.
	if _, box, ok := bytes.Cut(header, []byte("avcC")); ok && len(box) >= 4 {
		name = fmt.Sprintf("avc1.%02x%02x%02x", box[1], box[2], box[3])
	} else if _, box, ok := bytes.Cut(header, []byte("av1C")); ok && len(box) >= 3 {
		tier, depth := "M", 8
		if box[2]&0x80 != 0 {
			tier = "H"
		}
		if box[2]&0x40 != 0 {
			depth = 10
		}
		name = fmt.Sprintf("av01.%d.%02d%s.%02d", box[1]>>5, box[1]&0x1f, tier, depth)
	} else {
		return "", errors.New("the stream has an unknown codec")
	}
	if bytes.Contains(header, []byte("mp4a")) {
		name += ",mp4a.40.2"
	}
	return name, nil
}
