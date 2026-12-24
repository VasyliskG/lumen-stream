package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/daulet/tokenizers"
	ort "github.com/yalue/onnxruntime_go"

	"github.com/VasyliskG/lumen-stream/experiments/onnx/imageprep"
)

// maxTokens is the longest input of the text models.
const maxTokens = 512

func startRuntime(library string) error {
	// The official builds send usage events to Microsoft unless this is set
	// before the library loads.
	if err := os.Setenv("ORT_DISABLE_TELEMETRY", "1"); err != nil {
		return err
	}
	ort.SetSharedLibraryPath(library)
	return ort.InitializeEnvironment()
}

func newSession(path string, threads int, inputs ...string) (*ort.DynamicAdvancedSession, error) {
	options, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer func() { _ = options.Destroy() }()
	if err := options.SetIntraOpNumThreads(threads); err != nil {
		return nil, err
	}
	return ort.NewDynamicAdvancedSession(path, inputs, []string{"logits"}, options)
}

// run returns how much the logit of the second class (toxic or nsfw) is above
// the first one.
func run(session *ort.DynamicAdvancedSession, inputs ...ort.Value) (float64, error) {
	outputs := []ort.Value{nil}
	if err := session.Run(inputs, outputs); err != nil {
		return 0, err
	}
	defer func() { _ = outputs[0].Destroy() }()
	logits, ok := outputs[0].(*ort.Tensor[float32])
	if !ok || len(logits.GetData()) != 2 {
		return 0, fmt.Errorf("unexpected output %v", outputs[0].GetShape())
	}
	values := logits.GetData()
	return float64(values[1]) - float64(values[0]), nil
}

// probability turns the margin of two logits into the softmax value.
func probability(margin float64) float64 { return 1 / (1 + math.Exp(-margin)) }

type textModel struct {
	tokenizer *tokenizers.Tokenizer
	session   *ort.DynamicAdvancedSession
}

func loadText(dir, precision string, threads int) (*textModel, error) {
	config, err := os.ReadFile(filepath.Join(dir, "tokenizer.json")) // #nosec G304 -- the user of the probe gives the path
	if err != nil {
		return nil, err
	}
	tokenizer, err := tokenizers.FromBytesWithTruncation(config, maxTokens, tokenizers.TruncationDirectionRight)
	if err != nil {
		return nil, err
	}
	session, err := newSession(filepath.Join(dir, precision+".onnx"), threads, "input_ids", "attention_mask")
	if err != nil {
		return nil, errors.Join(err, tokenizer.Close())
	}
	return &textModel{tokenizer: tokenizer, session: session}, nil
}

func (m *textModel) tokens(text string) ([]uint32, error) {
	// The binding passes a C string, so everything after a zero byte would be
	// lost and could hide an insult from the model. U+FFFF, which is never a
	// real character, gives the same unknown token as the zero byte in Python.
	ids, _, err := m.tokenizer.EncodeErr(strings.ReplaceAll(text, "\x00", "\uffff"), true)
	return ids, err
}

func (m *textModel) classify(ids []uint32) (float64, error) {
	values := make([]int64, len(ids))
	mask := make([]int64, len(ids))
	for i, id := range ids {
		values[i], mask[i] = int64(id), 1
	}
	shape := ort.NewShape(1, int64(len(ids)))
	input, err := ort.NewTensor(shape, values)
	if err != nil {
		return 0, err
	}
	defer func() { _ = input.Destroy() }()
	attention, err := ort.NewTensor(shape, mask)
	if err != nil {
		return 0, err
	}
	defer func() { _ = attention.Destroy() }()
	return run(m.session, input, attention)
}

func (m *textModel) check(text string) (float64, error) {
	ids, err := m.tokens(text)
	if err != nil {
		return 0, err
	}
	return m.classify(ids)
}

func (m *textModel) close() error {
	return errors.Join(m.session.Destroy(), m.tokenizer.Close())
}

type imageModel struct{ session *ort.DynamicAdvancedSession }

func loadImage(dir, precision string, threads int) (*imageModel, error) {
	session, err := newSession(filepath.Join(dir, precision+".onnx"), threads, "pixel_values")
	if err != nil {
		return nil, err
	}
	return &imageModel{session: session}, nil
}

func (m *imageModel) classify(pixels []float32) (float64, error) {
	input, err := ort.NewTensor(ort.NewShape(1, 3, imageprep.Size, imageprep.Size), pixels)
	if err != nil {
		return 0, err
	}
	defer func() { _ = input.Destroy() }()
	return run(m.session, input)
}

func (m *imageModel) check(file []byte) (float64, error) {
	pixels, err := imageprep.Pixels(file)
	if err != nil {
		return 0, err
	}
	return m.classify(pixels)
}

func (m *imageModel) close() error { return m.session.Destroy() }
