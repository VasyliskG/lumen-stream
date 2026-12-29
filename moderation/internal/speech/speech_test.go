package speech

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

// wave makes a file with the given format and samples.
func wave(rate uint32, channels, bits uint16, samples []int16, extra ...byte) []byte {
	var b bytes.Buffer
	write := func(parts ...any) {
		for _, part := range parts {
			_ = binary.Write(&b, binary.LittleEndian, part)
		}
	}
	write([]byte("RIFF"), uint32(0), []byte("WAVEfmt "), uint32(16), uint16(1), channels, rate,
		rate*uint32(channels*bits/8), channels*bits/8, bits)
	write(extra)
	write([]byte("data"), uint32(2*len(samples)), samples)
	return b.Bytes()
}

func TestDecode(t *testing.T) {
	good := wave(16000, 1, 16, []int16{0, 16384, -32768})
	list := wave(16000, 1, 16, []int16{16384}, append([]byte("LIST\x03\x00\x00\x00"), 1, 2, 3, 0)...)
	for name, want := range map[string]struct {
		wav     []byte
		samples []float32
	}{
		"right":                 {good, []float32{0, 0.5, -1}},
		"with a chunk of notes": {list, []float32{0.5}},
		"empty":                 {nil, nil},
		"no samples":            {wave(16000, 1, 16, nil), nil},
		"cut off":               {good[:len(good)-1], nil},
		"only the header":       {good[:12], nil},
		"no format":             {append(append([]byte{}, good[:12]...), good[36:]...), nil},
		"stereo":                {wave(16000, 2, 16, []int16{1, 1}), nil},
		"8 kHz":                 {wave(8000, 1, 16, []int16{1}), nil},
		"8 bits":                {wave(16000, 1, 8, []int16{1}), nil},
		"mp3":                   {[]byte("ID3 this is another format of sound"), nil},
		"longest":               {wave(16000, 1, 16, make([]int16, 60*16000)), make([]float32, 60*16000)},
		"too long":              {wave(16000, 1, 16, make([]int16, 61*16000)), nil},
	} {
		got, err := Decode(want.wav)
		if (err == nil) != (want.samples != nil) || !reflect.DeepEqual(got, want.samples) {
			t.Errorf("%s: %d samples, %v, want %d", name, len(got), err, len(want.samples))
		}
	}
}

func TestEvenLoudness(t *testing.T) {
	// Quiet speech for half a minute, one loud sound and quiet speech again.
	samples := make([]float32, 60*SampleRate)
	for i := range samples {
		samples[i] = 0.01 * float32(math.Sin(float64(i)/10))
	}
	samples[30*SampleRate] = 1
	got := evenLoudness(samples)
	peak := func(from, to int) (highest float32) {
		for _, s := range got[from*SampleRate : to*SampleRate] {
			highest = max(highest, s, -s)
		}
		return highest
	}
	if quiet := peak(0, 20); quiet < 0.85 || quiet > 0.95 {
		t.Errorf("quiet speech far from the loud sound has the peak %.2f, want 0.9", quiet)
	}
	if loudest := peak(0, 60); loudest > 1 {
		t.Errorf("the loudest sample is %.2f", loudest)
	}
	if hiss := evenLoudness([]float32{0.0001, -0.0001}); hiss[0] > 0.0101 {
		t.Errorf("silence became as loud as %.4f", hiss[0])
	}
	if got := evenLoudness(make([]float32, 100)); got[50] != 0 {
		t.Errorf("digital silence became %v", got[50])
	}
}

type fakeEngine struct {
	parts  []span
	tokens []token
	err    error
	called int
}

func (e *fakeEngine) detect([]float32) []span { return e.parts }

func (e *fakeEngine) recognize([]float32) ([]token, error) {
	e.called++
	return e.tokens, e.err
}

func TestTranscribe(t *testing.T) {
	const second = SampleRate
	wav := wave(16000, 1, 16, make([]int16, 10*second))
	e := &fakeEngine{
		parts: []span{{second, 2 * second}, {5 * second, 6 * second}},
		tokens: []token{
			{" При", 200 * time.Millisecond}, {"віт", 400 * time.Millisecond}, {",", 500 * time.Millisecond}, {"▁світ", 800 * time.Millisecond},
		},
	}
	got, err := newRecognizer(e).Transcribe(t.Context(), wav)
	// Every part begins 0.2 s before the found speech and ends 0.2 s after it.
	want := analysis.Transcript{
		{{Text: "Привіт,", Start: time.Second, End: 1600 * time.Millisecond}, {Text: "світ", Start: 1600 * time.Millisecond, End: 2200 * time.Millisecond}},
		{{Text: "Привіт,", Start: 5 * time.Second, End: 5600 * time.Millisecond}, {Text: "світ", Start: 5600 * time.Millisecond, End: 6200 * time.Millisecond}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Transcribe() = %v, %v, want %v", got, err, want)
	}
	if text := got.String(); text != "Привіт, світ\nПривіт, світ" {
		t.Errorf("text = %q", text)
	}
}

func TestNoSpeechGivesNoText(t *testing.T) {
	wav := wave(16000, 1, 16, make([]int16, SampleRate))
	silent := &fakeEngine{tokens: []token{{" Uh", 0}}}
	if got, err := newRecognizer(silent).Transcribe(t.Context(), wav); err != nil || len(got) != 0 || silent.called != 0 {
		t.Errorf("without speech: %v, %v, the model was called %d times", got, err, silent.called)
	}
	wordless := &fakeEngine{parts: []span{{0, 100}}, tokens: []token{{" ", 0}}}
	if got, err := newRecognizer(wordless).Transcribe(t.Context(), wav); err != nil || len(got) != 0 {
		t.Errorf("sounds without words: %v, %v", got, err)
	}
}

func TestTranscribeFails(t *testing.T) {
	wav := wave(16000, 1, 16, make([]int16, SampleRate))
	broken := errors.New("broken")
	e := &fakeEngine{parts: []span{{0, 100}, {200, 300}}, err: broken}
	r := newRecognizer(e)
	if _, err := r.Transcribe(t.Context(), wav); !errors.Is(err, broken) || e.called != 1 {
		t.Errorf("Transcribe() = %v after %d calls, want the error of the model", err, e.called)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Transcribe(ctx, wav); !errors.Is(err, context.Canceled) {
		t.Errorf("Transcribe() after the client has left = %v", err)
	}
	if _, err := r.Transcribe(t.Context(), []byte("not a sound")); err == nil {
		t.Error("Transcribe() accepted a broken file")
	}
}

func TestLoadRefusesAnotherModel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "decoder.int8.onnx"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(onnx.Config{Dir: dir, Threads: 1}); err == nil {
		t.Error("Load() accepted a wrong file")
	}
}
