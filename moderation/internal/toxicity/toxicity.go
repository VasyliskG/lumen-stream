// Package toxicity finds insults in Ukrainian texts with a language model.
package toxicity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
)

// Category is the category of all findings of the analyzer.
const Category = "toxicity"

const (
	// maxTokens is the longest input of the model, with two service tokens.
	maxTokens = 512
	// overlap keeps a phrase whole when it stands on the border of two windows.
	overlap = 64
	// minPieceRunes bounds the number of model runs for a text of tiny sentences.
	minPieceRunes = 20
	// minConfidence keeps clean texts free of findings. A threshold of a client
	// below it has no effect.
	minConfidence = 0.1
)

// Config tells where the model is and how much of the processor it may take.
type Config struct {
	// Dir holds model.onnx and tokenizer.json. Without it there is no analyzer.
	Dir string
	// Library is the path of the ONNX Runtime library.
	Library string
	// Threads work on one run of the model.
	Threads int
	// Parallel is how many runs may go at the same time.
	Parallel int
}

// model is the part that needs native libraries.
type model interface {
	// tokens returns the tokens of the text between the start and the end token.
	tokens(text string) ([]int64, error)
	// classify returns the probability that the tokens are toxic. It stops early
	// when ctx is done.
	classify(ctx context.Context, tokens []int64) (float64, error)
}

// Analyzer implements analysis.Analyzer.
type Analyzer struct {
	model model
	slots chan struct{}
}

// Load checks the files of the model and loads it. The model stays in memory
// until the process ends.
func Load(cfg Config) (*Analyzer, error) {
	if err := verify(cfg.Dir, checksums); err != nil {
		return nil, err
	}
	m, err := openModel(cfg)
	if err != nil {
		return nil, err
	}
	a := newAnalyzer(m, cfg.Parallel)
	// The first run shows whether the parts fit together, and it is slower than others.
	if _, err := a.score(context.Background(), "Добрий день"); err != nil {
		return nil, fmt.Errorf("try the model: %w", err)
	}
	return a, nil
}

func newAnalyzer(m model, parallel int) *Analyzer {
	return &Analyzer{model: m, slots: make(chan struct{}, parallel)}
}

// Name implements analysis.Analyzer.
func (*Analyzer) Name() string { return "toxicity-model" }

// Kinds implements analysis.Analyzer.
func (*Analyzer) Kinds() []analysis.Kind { return []analysis.Kind{analysis.KindText} }

// Analyze implements analysis.Analyzer.
func (a *Analyzer) Analyze(ctx context.Context, item analysis.Item) ([]analysis.Finding, error) {
	confidence, err := a.score(ctx, item.Text)
	if err != nil || confidence < minConfidence {
		return nil, err
	}
	return []analysis.Finding{{Category: Category, Confidence: float32(confidence)}}, nil
}

// score returns the highest probability among the whole text and its sentences.
// The sentences are needed because the model misses an insult that stands among
// many neutral words.
func (a *Analyzer) score(ctx context.Context, text string) (float64, error) {
	// The tokenizer gets a C string, so everything after a zero byte would be
	// lost and could hide an insult. U+FFFF is never a real character.
	text = strings.ReplaceAll(text, "\x00", "\uffff")
	parts := []string{text}
	if sentences := split(text); len(sentences) > 1 {
		parts = append(parts, sentences...)
	}
	highest := 0.0
	for _, part := range parts {
		tokens, err := a.model.tokens(part)
		if err != nil {
			return 0, fmt.Errorf("split into tokens: %w", err)
		}
		for _, window := range windows(tokens) {
			probability, err := a.classify(ctx, window)
			if err != nil {
				return 0, err
			}
			if !(probability >= 0 && probability <= 1) { // also catches NaN, which max would pass on
				return 0, errors.New("the model gave no probability")
			}
			highest = max(highest, probability)
		}
	}
	return highest, nil
}

func (a *Analyzer) classify(ctx context.Context, tokens []int64) (float64, error) {
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	// With a free slot and a done context select may take either.
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return a.model.classify(ctx, tokens)
}

// windows cuts the tokens into parts that fit into the model. The last part is
// as long as the others, so that the end of the text keeps its context.
func windows(tokens []int64) [][]int64 {
	const size = maxTokens - 2
	var parts [][]int64
	for start := 0; start+size < len(tokens); start += size - overlap {
		parts = append(parts, tokens[start:start+size])
	}
	return append(parts, tokens[max(len(tokens)-size, 0):])
}

// split cuts the text after sentences and lines. Short sentences stay together
// with the next one.
func split(text string) []string {
	var parts []string
	start, letters := 0, 0
	isEnd := false
	for i, r := range text {
		if r == '\n' || isEnd && unicode.IsSpace(r) {
			if letters >= minPieceRunes {
				parts = append(parts, strings.TrimSpace(text[start:i]))
				start, letters = i+utf8.RuneLen(r), 0
			}
			isEnd = false
			continue
		}
		isEnd = strings.ContainsRune(".!?…", r) || isEnd && strings.ContainsRune("\"»”’)", r)
		if !unicode.IsSpace(r) {
			letters++
		}
	}
	if letters > 0 {
		parts = append(parts, strings.TrimSpace(text[start:]))
	}
	return parts
}
