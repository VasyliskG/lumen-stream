package speech

import (
	"encoding/binary"
	"errors"
	"time"
)

const (
	// SampleRate is what the models expect.
	SampleRate = 16000
	// MaxDuration bounds one excerpt, and with it the time of a request.
	MaxDuration = 60 * time.Second

	bytesPerSample = 2
	riffHeader     = 12
	chunkHeader    = 8
	formatSize     = 16
	formatPCM      = 1
)

// MaxBytes is the size of the longest excerpt. A header can have extra chunks, but
// nobody needs more than a kilobyte of them.
const MaxBytes = int(MaxDuration/time.Second)*SampleRate*bytesPerSample + 1024

var errWave = errors.New("must be a WAV file with 16-bit PCM, mono, 16 kHz")

// Decode returns the samples of a WAV file, from -1 to 1. Only one format is
// accepted: other ones would need a decoder, and decoders of media have flaws.
func Decode(wav []byte) ([]float32, error) {
	if len(wav) > MaxBytes {
		return nil, errors.New("must be at most 60 seconds long")
	}
	if len(wav) < riffHeader || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return nil, errWave
	}
	hasFormat := false
	for rest := wav[riffHeader:]; len(rest) >= chunkHeader; {
		name, size := string(rest[:4]), uint64(binary.LittleEndian.Uint32(rest[4:8]))
		rest = rest[chunkHeader:]
		if size > uint64(len(rest)) {
			return nil, errWave
		}
		content := rest[:size]
		switch name {
		case "fmt ":
			if !isSupported(content) {
				return nil, errWave
			}
			hasFormat = true
		case "data":
			if !hasFormat {
				return nil, errWave
			}
			return samples(content)
		}
		// A chunk with an odd size has one more byte.
		rest = rest[min(size+size%2, uint64(len(rest))):]
	}
	return nil, errWave
}

func isSupported(format []byte) bool {
	if len(format) < formatSize {
		return false
	}
	number := func(at int) uint16 { return binary.LittleEndian.Uint16(format[at:]) }
	return number(0) == formatPCM && number(2) == 1 &&
		binary.LittleEndian.Uint32(format[4:]) == SampleRate && number(14) == 8*bytesPerSample
}

func samples(data []byte) ([]float32, error) {
	if len(data) == 0 || len(data)%bytesPerSample != 0 {
		return nil, errWave
	}
	all := make([]float32, len(data)/bytesPerSample)
	for i := range all {
		all[i] = float32(int16(binary.LittleEndian.Uint16(data[i*bytesPerSample:]))) / 32768 // #nosec G115 -- the bits of a signed number
	}
	return all, nil
}
