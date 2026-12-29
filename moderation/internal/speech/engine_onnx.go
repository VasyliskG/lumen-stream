//go:build onnx

package speech

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-linux"

	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

const (
	// maxPart is the longest speech without a pause that goes to the model at once.
	// The memory of the model depends on it.
	maxPart = 25
	// window is the number of samples that the detector takes at a time.
	window = 512
)

// sherpaEngine uses the ONNX Runtime that comes with sherpa-onnx. It is not the
// library of the other models, and both work in one process.
type sherpaEngine struct {
	detector   *sherpa.VoiceActivityDetector
	recognizer *sherpa.OfflineRecognizer
}

func openEngine(cfg onnx.Config) (engine, error) {
	// The official builds send usage events to Microsoft unless this is set.
	if err := os.Setenv("ORT_DISABLE_TELEMETRY", "1"); err != nil {
		return nil, err
	}
	file := func(name string) string { return filepath.Join(cfg.Dir, name) }

	vad := sherpa.VadModelConfig{SampleRate: SampleRate, NumThreads: 1, Provider: "cpu"}
	vad.SileroVad = sherpa.SileroVadModelConfig{
		Model: file("silero_vad.onnx"), Threshold: 0.5, WindowSize: window,
		MinSilenceDuration: 0.5, MinSpeechDuration: 0.25, MaxSpeechDuration: maxPart,
	}
	detector := sherpa.NewVoiceActivityDetector(&vad, float32(MaxDuration.Seconds()))
	if detector == nil {
		return nil, errors.New("load the speech detector")
	}

	model := sherpa.OfflineRecognizerConfig{DecodingMethod: "greedy_search"}
	model.FeatConfig.SampleRate = SampleRate
	model.FeatConfig.FeatureDim = 80
	model.ModelConfig.NumThreads = cfg.Threads
	model.ModelConfig.Provider = "cpu"
	model.ModelConfig.ModelType = "nemo_transducer"
	model.ModelConfig.Tokens = file("tokens.txt")
	model.ModelConfig.Transducer = sherpa.OfflineTransducerModelConfig{
		Encoder: file("encoder.int8.onnx"), Decoder: file("decoder.int8.onnx"), Joiner: file("joiner.int8.onnx"),
	}
	recognizer := sherpa.NewOfflineRecognizer(&model)
	if recognizer == nil {
		sherpa.DeleteVoiceActivityDetector(detector)
		return nil, errors.New("load the speech model")
	}
	return &sherpaEngine{detector, recognizer}, nil
}

func (e *sherpaEngine) detect(samples []float32) []span {
	e.detector.Reset()
	var all []span
	drain := func() {
		for ; !e.detector.IsEmpty(); e.detector.Pop() {
			found := e.detector.Front()
			all = append(all, span{found.Start, found.Start + len(found.Samples)})
		}
	}
	for i := 0; i+window <= len(samples); i += window {
		e.detector.AcceptWaveform(samples[i : i+window])
		drain()
	}
	e.detector.Flush()
	drain()
	return all
}

func (e *sherpaEngine) recognize(samples []float32) ([]token, error) {
	stream := sherpa.NewOfflineStream(e.recognizer)
	if stream == nil {
		return nil, errors.New("the speech model gave no stream")
	}
	defer sherpa.DeleteOfflineStream(stream)
	stream.AcceptWaveform(SampleRate, samples)
	e.recognizer.Decode(stream)
	result := stream.GetResult()
	if result == nil || len(result.Timestamps) != len(result.Tokens) {
		return nil, errors.New("the speech model gave no times of words")
	}
	tokens := make([]token, len(result.Tokens))
	for i, text := range result.Tokens {
		tokens[i] = token{text, time.Duration(float64(result.Timestamps[i]) * float64(time.Second))}
	}
	return tokens, nil
}
