//go:build onnx

package toxicity

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/daulet/tokenizers"
	ort "github.com/yalue/onnxruntime_go"
)

type onnxModel struct {
	tokenizer *tokenizers.Tokenizer
	session   *ort.DynamicAdvancedSession
	// The service tokens around every input.
	first, last int64
}

func openModel(cfg Config) (model, error) {
	if !ort.IsInitialized() {
		// The official builds send usage events to Microsoft unless this is set
		// before the library loads.
		if err := os.Setenv("ORT_DISABLE_TELEMETRY", "1"); err != nil {
			return nil, err
		}
		ort.SetSharedLibraryPath(cfg.Library)
		if err := ort.InitializeEnvironment(ort.WithLogLevelError()); err != nil {
			return nil, fmt.Errorf("start ONNX Runtime: %w", err)
		}
	}
	tokenizer, err := tokenizers.FromFile(filepath.Join(cfg.Dir, "tokenizer.json"))
	if err != nil {
		return nil, fmt.Errorf("load the tokenizer: %w", err)
	}
	empty, _, err := tokenizer.EncodeErr(" ", true)
	if err != nil || len(empty) < 2 {
		return nil, errors.Join(fmt.Errorf("the tokenizer adds no service tokens: %v", empty), err, tokenizer.Close())
	}
	session, err := openSession(filepath.Join(cfg.Dir, "model.onnx"), cfg.Threads)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("load the model: %w", err), tokenizer.Close())
	}
	return &onnxModel{
		tokenizer: tokenizer, session: session, first: int64(empty[0]), last: int64(empty[len(empty)-1]),
	}, nil
}

func openSession(path string, threads int) (*ort.DynamicAdvancedSession, error) {
	options, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer func() { _ = options.Destroy() }()
	if err := options.SetIntraOpNumThreads(threads); err != nil {
		return nil, err
	}
	return ort.NewDynamicAdvancedSession(path, []string{"input_ids", "attention_mask"}, []string{"logits"}, options)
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
	shape := ort.NewShape(1, int64(len(input)))
	ids, err := ort.NewTensor(shape, input)
	if err != nil {
		return 0, err
	}
	defer func() { _ = ids.Destroy() }()
	attention, err := ort.NewTensor(shape, mask)
	if err != nil {
		return 0, err
	}
	defer func() { _ = attention.Destroy() }()

	outputs := []ort.Value{nil}
	if err := m.run(ctx, []ort.Value{ids, attention}, outputs); err != nil {
		return 0, err
	}
	defer func() { _ = outputs[0].Destroy() }()
	logits, ok := outputs[0].(*ort.Tensor[float32])
	if !ok || len(logits.GetData()) != 2 {
		return 0, fmt.Errorf("unexpected output of the model: %v", outputs[0].GetShape())
	}
	values := logits.GetData()
	// Softmax of two classes; the second one is "toxic".
	return 1 / (1 + math.Exp(float64(values[0])-float64(values[1]))), nil
}

// run stops the computation when ctx is done.
func (m *onnxModel) run(ctx context.Context, inputs, outputs []ort.Value) error {
	options, err := ort.NewRunOptions()
	if err != nil {
		return err
	}
	terminated := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(terminated)
		_ = options.Terminate()
	})
	err = m.session.RunWithOptions(inputs, outputs, options)
	if !stop() {
		<-terminated // the options must live until Terminate returns
	}
	if ctxErr := ctx.Err(); err != nil && ctxErr != nil {
		err = ctxErr
	}
	return errors.Join(err, options.Destroy())
}
