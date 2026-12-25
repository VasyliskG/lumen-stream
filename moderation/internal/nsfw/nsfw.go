// Package nsfw finds sexually explicit images with a vision model.
package nsfw

import (
	"context"
	_ "embed" // for the checksums
	"fmt"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/imageprep"
	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

// Category is the category of all findings of the analyzer.
const Category = "nsfw"

// minConfidence keeps neutral images free of findings. A threshold of a client
// below it has no effect.
const minConfidence = 0.1

// checksums has the format of sha256sum, so "make moderation-model" checks the
// prepared file with the same list.
//
//go:embed model.sha256
var checksums string

// model returns the probability that the prepared image is explicit.
type model func(ctx context.Context, pixels []float32) (float64, error)

// Analyzer implements analysis.Analyzer.
type Analyzer struct {
	model model
	slots onnx.Slots
}

// Load checks the file model.onnx and loads it. The model stays in memory until
// the process ends.
func Load(cfg onnx.Config) (*Analyzer, error) {
	if err := onnx.Verify(cfg.Dir, checksums); err != nil {
		return nil, err
	}
	session, err := onnx.Open(cfg, "pixel_values")
	if err != nil {
		return nil, err
	}
	a := newAnalyzer(func(ctx context.Context, pixels []float32) (float64, error) {
		return session.Probability(ctx, onnx.Input{Shape: []int64{1, 3, imageprep.Size, imageprep.Size}, Reals: pixels})
	}, cfg.Parallel)
	// The first run shows whether the model fits, and it is slower than others.
	if _, err := a.model(context.Background(), make([]float32, 3*imageprep.Size*imageprep.Size)); err != nil {
		return nil, fmt.Errorf("try the model: %w", err)
	}
	return a, nil
}

func newAnalyzer(m model, parallel int) *Analyzer {
	return &Analyzer{model: m, slots: onnx.NewSlots(parallel)}
}

// Name implements analysis.Analyzer.
func (*Analyzer) Name() string { return "nsfw-model" }

// Kinds implements analysis.Analyzer.
func (*Analyzer) Kinds() []analysis.Kind { return []analysis.Kind{analysis.KindImage} }

// Analyze implements analysis.Analyzer.
func (a *Analyzer) Analyze(ctx context.Context, item analysis.Item) ([]analysis.Finding, error) {
	var confidence float64
	// An unpacked image is large, so unpacking waits for a slot too.
	err := a.slots.Do(ctx, func() error {
		pixels, err := imageprep.Pixels(item.Image)
		if err != nil {
			return fmt.Errorf("%w: %w", analysis.ErrUnreadable, err)
		}
		confidence, err = a.model(ctx, pixels)
		return err
	})
	// NaN is not below the limit, and the dispatcher refuses it.
	if err != nil || confidence < minConfidence {
		return nil, err
	}
	return []analysis.Finding{{Category: Category, Confidence: float32(confidence)}}, nil
}
