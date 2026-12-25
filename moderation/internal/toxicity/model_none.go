//go:build !onnx

package toxicity

import "github.com/VasyliskG/lumen-stream/moderation/internal/onnx"

// openModel lets the service build without native libraries. Such a build works
// on rules alone.
func openModel(onnx.Config) (model, error) {
	return nil, onnx.ErrNotBuilt
}
