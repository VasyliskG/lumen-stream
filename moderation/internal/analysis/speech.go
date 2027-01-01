package analysis

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/monitor"
)

// Word is a recognized word and its place in the sound.
type Word struct {
	Text       string
	Start, End time.Duration
}

// Utterance is what was said without a long pause.
type Utterance []Word

// String joins the words.
func (u Utterance) String() string {
	texts := make([]string, len(u))
	for i, w := range u {
		texts[i] = w.Text
	}
	return strings.Join(texts, " ")
}

// Transcript is the speech of one excerpt. It is empty when nobody speaks.
type Transcript []Utterance

// String gives every utterance its own line.
func (t Transcript) String() string {
	lines := make([]string, len(t))
	for i, u := range t {
		lines[i] = u.String()
	}
	return strings.Join(lines, "\n")
}

// Words returns the words of all utterances.
func (t Transcript) Words() []Word {
	var all []Word
	for _, u := range t {
		all = append(all, u...)
	}
	return all
}

// Moment is a place in the sound and what was heard there.
type Moment struct {
	Phrase     string
	Start, End time.Duration
	// IsExact tells whether a stop word was recognized letter by letter. It is nil
	// for the findings of models.
	IsExact *bool
}

// NewMoment describes the words, which must not be empty.
func NewMoment(words []Word) *Moment {
	return &Moment{Phrase: Utterance(words).String(), Start: words[0].Start, End: words[len(words)-1].End}
}

// Transcriber turns sound into text.
type Transcriber interface {
	Name() string
	// Transcribe gets the content of a WAV file.
	Transcribe(ctx context.Context, wav []byte) (Transcript, error)
}

// listen recognizes the speech of the sound items one after another: the model
// takes one at a time anyway.
func (d *Dispatcher) listen(ctx context.Context, items []Item) (map[int]Transcript, error) {
	transcripts := map[int]Transcript{}
	if d.transcriber == nil {
		return transcripts, nil
	}
	for position, item := range items {
		if item.Kind != KindAudio {
			continue
		}
		type answer struct {
			transcript Transcript
			err        error
		}
		// Native code does not stop at once when nobody waits for it any more.
		done := make(chan answer, 1)
		go func() {
			var a answer
			defer func() {
				if v := recover(); v != nil {
					a = answer{err: fmt.Errorf("panic: %v", v)}
				}
				done <- a
			}()
			started := time.Now()
			a.transcript, a.err = d.transcriber.Transcribe(ctx, item.Audio)
			monitor.Analysis(d.transcriber.Name(), started, a.err)
		}()
		select {
		case a := <-done:
			if a.err != nil {
				return nil, fmt.Errorf("%w: transcriber %s: item %d: %w", ErrFailed, d.transcriber.Name(), position, a.err)
			}
			transcripts[position] = a.transcript
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: %w", ErrFailed, ctx.Err())
		}
	}
	return transcripts, nil
}
