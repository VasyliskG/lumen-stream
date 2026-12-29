// Package speech turns the speech of short sound excerpts into text.
//
// The model is NVIDIA Parakeet TDT 0.6b v3 (CC-BY-4.0), and Silero VAD (MIT) finds
// where somebody speaks. experiments/speech compares it with other models.
package speech

import (
	"context"
	_ "embed" // for the checksums
	"fmt"
	"strings"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

// margin is added around the found speech: the detector notices a phrase a little
// too late, and the first sound of a word would be lost.
const margin = SampleRate / 5

// checksums has the format of sha256sum, so "make moderation-model" checks the
// prepared files with the same list.
//
//go:embed model.sha256
var checksums string

// span is a part of the sound, in samples.
type span struct{ start, end int }

// token is a piece of a word. A new word begins with a space.
type token struct {
	text string
	at   time.Duration // from the start of the recognized part
}

// engine is the part that needs native libraries.
type engine interface {
	// detect finds speech. The parts go in order and are short enough for recognize.
	detect(samples []float32) []span
	recognize(samples []float32) ([]token, error)
}

// Recognizer implements analysis.Transcriber.
type Recognizer struct {
	engine engine
	slots  onnx.Slots
}

// Load checks the files of the models and loads them. They stay in memory until the
// process ends.
func Load(cfg onnx.Config) (*Recognizer, error) {
	if err := onnx.Verify(cfg.Dir, checksums); err != nil {
		return nil, err
	}
	e, err := openEngine(cfg)
	if err != nil {
		return nil, err
	}
	// The first run shows whether the parts fit together, and it is slower than others.
	if _, err := e.recognize(make([]float32, SampleRate)); err != nil {
		return nil, fmt.Errorf("try the model: %w", err)
	}
	return newRecognizer(e), nil
}

func newRecognizer(e engine) *Recognizer {
	// The detector keeps its state between calls, so there is one excerpt at a time.
	return &Recognizer{engine: e, slots: onnx.NewSlots(1)}
}

// Name implements analysis.Transcriber.
func (*Recognizer) Name() string { return "speech-model" }

// Transcribe implements analysis.Transcriber.
func (r *Recognizer) Transcribe(ctx context.Context, wav []byte) (analysis.Transcript, error) {
	samples, err := Decode(wav)
	if err != nil {
		return nil, err
	}
	var transcript analysis.Transcript
	err = r.slots.Do(ctx, func() error {
		samples := evenLoudness(samples)
		for _, part := range widen(r.engine.detect(samples), len(samples)) {
			// The native code cannot be stopped, but a part takes about a second.
			if err := ctx.Err(); err != nil {
				return err
			}
			tokens, err := r.engine.recognize(samples[part.start:part.end])
			if err != nil {
				return err
			}
			if said := joinTokens(tokens, part); len(said) > 0 {
				transcript = append(transcript, said)
			}
		}
		return nil
	})
	return transcript, err
}

// widen adds the margins. The parts do not overlap after it.
func widen(found []span, length int) []span {
	var all []span
	previous := 0
	for _, s := range found {
		wide := span{max(s.start-margin, previous), min(s.end+margin, length)}
		if wide.start < wide.end {
			all = append(all, wide)
			previous = wide.end
		}
	}
	return all
}

// joinTokens makes words of tokens. A word ends where the next one begins, but no
// later than a second after its last sound.
func joinTokens(tokens []token, part span) analysis.Utterance {
	const longestTail = time.Second
	offset, end := duration(part.start), duration(part.end)
	var said analysis.Utterance
	var last time.Duration
	for _, t := range tokens {
		text := strings.ReplaceAll(t.text, "▁", " ")
		at := min(offset+t.at, end)
		if len(said) == 0 || strings.HasPrefix(text, " ") {
			if n := len(said); n > 0 {
				said[n-1].End = min(at, last+longestTail)
			}
			said = append(said, analysis.Word{Start: at})
		}
		said[len(said)-1].Text += strings.TrimSpace(text)
		last = at
	}
	if n := len(said); n > 0 {
		said[n-1].End = min(end, last+longestTail)
	}
	// A lone space gives an empty word.
	words := said[:0]
	for _, w := range said {
		if w.Text != "" {
			words = append(words, w)
		}
	}
	return words
}

func duration(samples int) time.Duration {
	return time.Duration(samples) * time.Second / SampleRate
}
