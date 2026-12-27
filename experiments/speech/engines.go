package main

import (
	"fmt"
	"path/filepath"
	"strings"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-linux"
)

// word is a recognized word and the second in which it begins.
type word struct {
	text  string
	start float64
}

// transcript is what a model heard. Not every model gives the time of words.
type transcript struct {
	text  string
	words []word
}

type engine interface {
	transcribe(samples []float32) (transcript, error)
	close()
}

// loadEngine takes names like "whisper-small", "cpp-small" or "parakeet".
func loadEngine(data, model string, threads int) (engine, error) {
	if size, ok := strings.CutPrefix(model, "cpp-"); ok {
		return loadWhisperCpp(filepath.Join(data, "ggml-"+size+"-q8_0.bin"), threads)
	}
	config := sherpa.OfflineRecognizerConfig{DecodingMethod: "greedy_search"}
	config.FeatConfig.SampleRate = sampleRate
	config.FeatConfig.FeatureDim = 80
	config.ModelConfig.NumThreads = threads
	config.ModelConfig.Provider = "cpu"
	if size, ok := strings.CutPrefix(model, "whisper-"); ok {
		dir := filepath.Join(data, "sherpa-onnx-whisper-"+size)
		config.ModelConfig.Whisper = sherpa.OfflineWhisperModelConfig{
			Encoder:  filepath.Join(dir, size+"-encoder.int8.onnx"),
			Decoder:  filepath.Join(dir, size+"-decoder.int8.onnx"),
			Language: "uk", Task: "transcribe", TailPaddings: -1,
		}
		config.ModelConfig.Tokens = filepath.Join(dir, size+"-tokens.txt")
	} else if model == "parakeet" {
		dir := filepath.Join(data, "sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8")
		config.ModelConfig.Transducer = sherpa.OfflineTransducerModelConfig{
			Encoder: filepath.Join(dir, "encoder.int8.onnx"),
			Decoder: filepath.Join(dir, "decoder.int8.onnx"),
			Joiner:  filepath.Join(dir, "joiner.int8.onnx"),
		}
		config.ModelConfig.Tokens = filepath.Join(dir, "tokens.txt")
		config.ModelConfig.ModelType = "nemo_transducer"
	} else {
		return nil, fmt.Errorf("unknown model %q", model)
	}
	recognizer := sherpa.NewOfflineRecognizer(&config)
	if recognizer == nil {
		return nil, fmt.Errorf("cannot load %s", model)
	}
	return &sherpaEngine{recognizer}, nil
}

type sherpaEngine struct{ recognizer *sherpa.OfflineRecognizer }

func (e *sherpaEngine) transcribe(samples []float32) (transcript, error) {
	stream := sherpa.NewOfflineStream(e.recognizer)
	defer sherpa.DeleteOfflineStream(stream)
	stream.AcceptWaveform(sampleRate, samples)
	e.recognizer.Decode(stream)
	result := stream.GetResult()
	heard := transcript{text: strings.TrimSpace(result.Text)}
	if len(result.Timestamps) > 0 && len(result.Timestamps) == len(result.Tokens) {
		heard.words = joinTokens(result.Tokens, result.Timestamps)
	}
	return heard, nil
}

func (e *sherpaEngine) close() { sherpa.DeleteOfflineRecognizer(e.recognizer) }

// joinTokens makes words of tokens: a new word begins with a space.
func joinTokens(tokens []string, times []float32) []word {
	var all []word
	for i, token := range tokens {
		text := strings.ReplaceAll(token, "▁", " ")
		if len(all) == 0 || strings.HasPrefix(text, " ") {
			all = append(all, word{start: float64(times[i])})
		}
		all[len(all)-1].text += strings.TrimSpace(text)
	}
	return all
}

// segment is a part of a recording in which the detector heard speech.
type segment struct {
	start   int // in samples
	samples []float32
}

func (s segment) end() int { return s.start + len(s.samples) }

type detector struct{ vad *sherpa.VoiceActivityDetector }

func loadDetector(data string) (*detector, error) {
	config := sherpa.VadModelConfig{SampleRate: sampleRate, NumThreads: 1, Provider: "cpu"}
	config.SileroVad = sherpa.SileroVadModelConfig{
		Model: filepath.Join(data, "silero_vad.onnx"), Threshold: 0.5, WindowSize: 512,
		MinSilenceDuration: 0.5, MinSpeechDuration: 0.25,
		// Whisper hears at most 30 s at once.
		MaxSpeechDuration: 25,
	}
	vad := sherpa.NewVoiceActivityDetector(&config, 60)
	if vad == nil {
		return nil, fmt.Errorf("cannot load the speech detector")
	}
	return &detector{vad}, nil
}

func (d *detector) close() { sherpa.DeleteVoiceActivityDetector(d.vad) }

// segments cuts out the speech with a margin: the detector notices a phrase a
// little too late, and the first sound of a word would be lost.
func (d *detector) segments(samples []float32) []segment {
	const margin, window = sampleRate / 5, 512
	d.vad.Reset()
	var all []segment
	drain := func() {
		for ; !d.vad.IsEmpty(); d.vad.Pop() {
			found := d.vad.Front()
			begin, end := max(found.Start-margin, 0), min(found.Start+len(found.Samples)+margin, len(samples))
			if n := len(all); n > 0 {
				begin = max(begin, all[n-1].end())
			}
			if begin < end {
				all = append(all, segment{begin, samples[begin:end]})
			}
		}
	}
	for i := 0; i+window <= len(samples); i += window {
		d.vad.AcceptWaveform(samples[i : i+window])
		drain()
	}
	d.vad.Flush()
	drain()
	return all
}

// chunks cuts a recording without looking for speech, for comparison.
func chunks(samples []float32) []segment {
	const size = 25 * sampleRate
	var all []segment
	for i := 0; i < len(samples); i += size {
		all = append(all, segment{i, samples[i:min(i+size, len(samples))]})
	}
	return all
}

// listener is the whole path from sound to text.
type listener struct {
	engine   engine
	detector *detector // nil: everything goes to the model
	level    bool
}

func newListener(s settings) (*listener, error) {
	l := &listener{level: s.level}
	var err error
	if s.vad {
		if l.detector, err = loadDetector(s.data); err != nil {
			return nil, err
		}
	}
	l.engine, err = loadEngine(s.data, s.model, s.threads)
	return l, err
}

func (l *listener) close() {
	l.engine.close()
	if l.detector != nil {
		l.detector.close()
	}
}

// heardSegment is a phrase with its place in the recording.
type heardSegment struct {
	segment
	transcript
}

func (l *listener) listen(samples []float32) ([]heardSegment, error) {
	if l.level {
		samples = evenLoudness(samples)
	}
	var parts []segment
	if l.detector != nil {
		parts = l.detector.segments(samples)
	} else {
		parts = chunks(samples)
	}
	all := make([]heardSegment, 0, len(parts))
	for _, part := range parts {
		heard, err := l.engine.transcribe(part.samples)
		if err != nil {
			return nil, err
		}
		all = append(all, heardSegment{part, heard})
	}
	return all, nil
}

func fullText(parts []heardSegment) string {
	texts := make([]string, len(parts))
	for i, p := range parts {
		texts[i] = p.text
	}
	return strings.Join(texts, " ")
}
