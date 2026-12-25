//go:build !onnx

package onnx

import "context"

// Session lets the service build without native libraries. Such a build works
// without models.
type Session struct{}

// Open always fails in this build.
func Open(Config, ...string) (*Session, error) { return nil, ErrNotBuilt }

// Probability always fails in this build.
func (*Session) Probability(context.Context, ...Input) (float64, error) { return 0, ErrNotBuilt }
