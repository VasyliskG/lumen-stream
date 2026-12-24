//go:build !onnx

package toxicity

import "errors"

// openModel lets the service build without native libraries. Such a build works
// on rules alone.
func openModel(Config) (model, error) {
	return nil, errors.New("this build has no support for models, build with -tags onnx or use the Docker image")
}
