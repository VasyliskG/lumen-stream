//go:build onnx

package speech

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

// TestRealModel needs the prepared model: make moderation-model-test.
func TestRealModel(t *testing.T) {
	dir := os.Getenv("TEST_SPEECH_MODEL")
	if dir == "" {
		t.Skip("TEST_SPEECH_MODEL is not set")
	}
	r, err := Load(onnx.Config{Dir: dir, Threads: 4})
	if err != nil {
		t.Fatal(err)
	}
	said, err := os.ReadFile(filepath.Join(dir, "sample.wav"))
	if err != nil {
		t.Fatal(err)
	}
	speech := resample(said)

	t.Run("speech", func(t *testing.T) {
		silence := make([]int16, 5*SampleRate)
		got, err := r.Transcribe(t.Context(), wave(SampleRate, 1, 16, append(silence, speech...)))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			t.Fatal("nothing was recognized")
		}
		var words []string
		for _, u := range got {
			for _, w := range u {
				words = append(words, strings.ToLower(w.Text))
			}
		}
		if text := strings.Join(words, " "); !strings.Contains(text, "country") {
			t.Errorf("text = %q", text)
		}
		if start := got[0][0].Start; start < 4500*time.Millisecond || start > 6*time.Second {
			t.Errorf("the first word is at %v, want about 5s", start)
		}
	})

	t.Run("no speech", func(t *testing.T) {
		random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // noise for a test
		for name, sample := range map[string]func(i int) float64{
			"silence": func(int) float64 { return 0 },
			"noise":   func(int) float64 { return 0.1 * random.NormFloat64() },
			"chord": func(i int) float64 {
				at := 2 * math.Pi * float64(i) / SampleRate
				return 0.2 * (math.Sin(220*at) + math.Sin(277*at) + math.Sin(330*at)) * (1 + math.Sin(2*at)) / 2
			},
		} {
			sound := make([]int16, 30*SampleRate)
			for i := range sound {
				sound[i] = int16(max(-1, min(1, sample(i))) * math.MaxInt16)
			}
			if got, err := r.Transcribe(t.Context(), wave(SampleRate, 1, 16, sound)); err != nil || len(got) != 0 {
				t.Errorf("%s: %v, %v, want no words", name, got, err)
			}
		}
	})

	t.Run("the longest excerpt", func(t *testing.T) {
		var sound []int16
		for len(sound) < int(MaxDuration.Seconds())*SampleRate {
			sound = append(sound, speech...)
		}
		started := time.Now()
		if _, err := r.Transcribe(t.Context(), wave(SampleRate, 1, 16, sound[:int(MaxDuration.Seconds())*SampleRate])); err != nil {
			t.Fatal(err)
		}
		took := time.Since(started)
		// The service gives a whole check 30 seconds.
		if took > 15*time.Second {
			t.Errorf("a minute of speech took %v", took)
		}
		t.Logf("a minute of speech: %v", took)
	})
}

// resample turns the sample of the model, 24 kHz, into the rate of the service.
func resample(file []byte) []int16 {
	const header, rate = 44, 24000
	data := file[header:]
	at := func(i int) float64 {
		return float64(int16(binary.LittleEndian.Uint16(data[2*min(i, len(data)/2-1):]))) //nolint:gosec // the bits of a sample
	}
	out := make([]int16, len(data)/2*SampleRate/rate)
	for i := range out {
		place := float64(i) * rate / SampleRate
		whole := int(place)
		out[i] = int16(at(whole) + (at(whole+1)-at(whole))*(place-float64(whole)))
	}
	return out
}
