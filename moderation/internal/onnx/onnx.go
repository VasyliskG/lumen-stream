// Package onnx runs models with ONNX Runtime. The analyzers share it, so that
// all models are checked, limited and cancelled in the same way.
package onnx

import (
	"context"
	"errors"
)

// ErrNotBuilt is the answer of a build without the tag "onnx".
var ErrNotBuilt = errors.New("this build has no support for models, build with -tags onnx or use the Docker image")

// Config tells where a model is and how much of the processor it may take.
type Config struct {
	// Dir holds the files of the model. Without it there is no analyzer.
	Dir string
	// Library is the path of the ONNX Runtime library.
	Library string
	// Threads work on one run of the model.
	Threads int
	// Parallel is how many runs may go at the same time.
	Parallel int
}

// Input is one tensor with either whole or real numbers.
type Input struct {
	Shape []int64
	Ints  []int64
	Reals []float32
}

// Slots bounds how many runs of one model go at the same time.
type Slots chan struct{}

// NewSlots returns slots for the given number of parallel runs.
func NewSlots(parallel int) Slots { return make(Slots, parallel) }

// Do calls work when a slot is free. It does not wait longer than ctx.
func (s Slots) Do(ctx context.Context, work func() error) error {
	select {
	case s <- struct{}{}:
		defer func() { <-s }()
	case <-ctx.Done():
		return ctx.Err()
	}
	// With a free slot and a done context select may take either.
	if err := ctx.Err(); err != nil {
		return err
	}
	return work()
}
