//go:build !onnx

package speech

import "github.com/VasyliskG/lumen-stream/moderation/internal/onnx"

// openEngine lets the service build without native libraries. Such a build does not
// understand sound.
func openEngine(onnx.Config) (engine, error) {
	return nil, onnx.ErrNotBuilt
}
