//go:build onnx

package toxicity

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/daulet/tokenizers"

	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

type onnxModel struct {
	tokenizer *tokenizers.Tokenizer
	session   *onnx.Session
	// The service tokens around every input.
	first, last int64
}

func openModel(cfg onnx.Config) (model, error) {
	tokenizer, err := tokenizers.FromFile(filepath.Join(cfg.Dir, "tokenizer.json"))
	if err != nil {
		return nil, fmt.Errorf("load the tokenizer: %w", err)
	}
	empty, _, err := tokenizer.EncodeErr(" ", true)
	if err != nil || len(empty) < 2 {
		return nil, errors.Join(fmt.Errorf("the tokenizer adds no service tokens: %v", empty), err, tokenizer.Close())
	}
	session, err := onnx.Open(cfg, "input_ids", "attention_mask")
	if err != nil {
		return nil, errors.Join(err, tokenizer.Close())
	}
	return &onnxModel{
		tokenizer: tokenizer, session: session, first: int64(empty[0]), last: int64(empty[len(empty)-1]),
	}, nil
}

func (m *onnxModel) tokens(text string) ([]int64, error) {
	ids, _, err := m.tokenizer.EncodeErr(text, false)
	if err != nil {
		return nil, err
	}
	tokens := make([]int64, len(ids))
	for i, id := range ids {
		tokens[i] = int64(id)
	}
	return tokens, nil
}

func (m *onnxModel) classify(ctx context.Context, tokens []int64) (float64, error) {
	input := make([]int64, 0, len(tokens)+2)
	input = append(append(append(input, m.first), tokens...), m.last)
	mask := make([]int64, len(input))
	for i := range mask {
		mask[i] = 1
	}
	shape := []int64{1, int64(len(input))}
	return m.session.Probability(ctx, onnx.Input{Shape: shape, Ints: input}, onnx.Input{Shape: shape, Ints: mask})
}
