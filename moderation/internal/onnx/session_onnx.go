//go:build onnx

package onnx

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	ort "github.com/yalue/onnxruntime_go"
)

// Session is a loaded classifier with two classes.
type Session struct {
	session *ort.DynamicAdvancedSession
}

// Open loads model.onnx from the directory. The inputs are the names of the
// tensors in the order in which Probability gets them.
func Open(cfg Config, inputs ...string) (*Session, error) {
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
	options, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer func() { _ = options.Destroy() }()
	if err := options.SetIntraOpNumThreads(cfg.Threads); err != nil {
		return nil, err
	}
	// By default threads without work keep a core busy for a while, and the other
	// model needs it: on 4 cores a video took more than twice as long.
	if err := options.AddSessionConfigEntry("session.intra_op.allow_spinning", "0"); err != nil {
		return nil, err
	}
	session, err := ort.NewDynamicAdvancedSession(filepath.Join(cfg.Dir, "model.onnx"), inputs, []string{"logits"}, options)
	if err != nil {
		return nil, fmt.Errorf("load the model: %w", err)
	}
	return &Session{session: session}, nil
}

// Probability returns the probability of the second class. It stops early when
// ctx is done.
func (s *Session) Probability(ctx context.Context, inputs ...Input) (float64, error) {
	tensors := make([]ort.Value, 0, len(inputs))
	defer func() {
		for _, tensor := range tensors {
			_ = tensor.Destroy()
		}
	}()
	for _, input := range inputs {
		tensor, err := newTensor(input)
		if err != nil {
			return 0, err
		}
		tensors = append(tensors, tensor)
	}
	outputs := []ort.Value{nil}
	if err := s.run(ctx, tensors, outputs); err != nil {
		return 0, err
	}
	defer func() { _ = outputs[0].Destroy() }()
	logits, ok := outputs[0].(*ort.Tensor[float32])
	if !ok || len(logits.GetData()) != 2 {
		return 0, fmt.Errorf("unexpected output of the model: %v", outputs[0].GetShape())
	}
	values := logits.GetData()
	// Softmax of two classes.
	return 1 / (1 + math.Exp(float64(values[0])-float64(values[1]))), nil
}

func newTensor(input Input) (ort.Value, error) {
	if input.Ints != nil {
		return ort.NewTensor(input.Shape, input.Ints)
	}
	return ort.NewTensor(input.Shape, input.Reals)
}

// run stops the computation when ctx is done.
func (s *Session) run(ctx context.Context, inputs, outputs []ort.Value) error {
	options, err := ort.NewRunOptions()
	if err != nil {
		return err
	}
	terminated := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(terminated)
		_ = options.Terminate()
	})
	err = s.session.RunWithOptions(inputs, outputs, options)
	if !stop() {
		<-terminated // the options must live until Terminate returns
	}
	if ctxErr := ctx.Err(); err != nil && ctxErr != nil {
		err = ctxErr
	}
	return errors.Join(err, options.Destroy())
}
