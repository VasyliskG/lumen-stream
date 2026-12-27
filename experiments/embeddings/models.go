package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/daulet/tokenizers"
	ort "github.com/yalue/onnxruntime_go"
)

// source is a pinned model. The revision is a commit in the Hugging Face
// repository, the sums are SHA-256. The search for secrets takes a sum next to the
// word "token" for a key, so these two lines are marked.
type source struct {
	repository string
	revision   string
	// prefix is what the authors of the model put before every text.
	prefix    string
	maxTokens uint32
	files     map[string]pinned
}

type pinned struct{ path, sum string }

const tokenizerFile = "tokenizer.json"

var models = map[string]source{
	"e5": { // MIT
		repository: "intfloat/multilingual-e5-small", revision: "614241f622f53c4eeff9890bdc4f31cfecc418b3",
		prefix: "query: ", maxTokens: 512,
		files: map[string]pinned{
			tokenizerFile: {"tokenizer.json", "0b44a9d7b51c3c62626640cda0e2c2f70fdacdc25bbbd68038369d14ebdf4c39"}, // gitleaks:allow
			"float32":     {"onnx/model.onnx", "ca456c06b3a9505ddfd9131408916dd79290368331e7d76bb621f1cba6bc8665"},
			"int8":        {"onnx/model_qint8_avx512_vnni.onnx", "dd476dd0c2514e9b9be83aeb3853fac0763e0bdf4a71645407587d77c48a2d88"},
		},
	},
	"minilm": { // Apache-2.0
		repository: "sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2", revision: "e8f8c211226b894fcb81acc59f3b34ba3efd5f42",
		maxTokens: 128,
		files: map[string]pinned{
			tokenizerFile: {"tokenizer.json", "2c3387be76557bd40970cec13153b3bbf80407865484b209e655e5e4729076b8"}, // gitleaks:allow
			"float32":     {"onnx/model.onnx", "10f7a088420252b26caf819236ca2c9d2987afd0fc06fec7553b542a5655a05a"},
			"int8":        {"onnx/model_quint8_avx2.onnx", "98a01d88b7de996cdea58c32ca71208c09968d143798814b2ea09d3439dc334f"},
		},
	},
}

// fetch downloads what is missing and checks every file.
func fetch(s settings) error {
	m := models[s.model]
	if err := os.MkdirAll(s.dir(), 0o755); err != nil { // #nosec G301 -- public models
		return err
	}
	for _, name := range []string{tokenizerFile, s.precision} {
		if _, err := m.read(s, name); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		url := "https://huggingface.co/" + m.repository + "/resolve/" + m.revision + "/" + m.files[name].path
		response, err := http.Get(url) // #nosec G107 -- the address is made of constants
		if err != nil {
			return err
		}
		body, err := io.ReadAll(response.Body)
		if err := errors.Join(err, response.Body.Close()); err != nil {
			return err
		}
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: %s", url, response.Status)
		}
		if err := m.check(name, body); err != nil {
			return err
		}
		if err := os.WriteFile(s.file(name), body, 0o644); err != nil { // #nosec G306 -- public models
			return err
		}
		fmt.Printf("%s: %.0f MB\n", s.file(name), float64(len(body))/1e6)
	}
	return nil
}

func (m source) check(name string, body []byte) error {
	if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != m.files[name].sum {
		return fmt.Errorf("%s of %s has another SHA-256", name, m.repository)
	}
	return nil
}

func (m source) read(s settings, name string) ([]byte, error) {
	body, err := os.ReadFile(s.file(name))
	if err != nil {
		return nil, err
	}
	return body, m.check(name, body)
}

func startRuntime(library string) error {
	// The official builds send usage events to Microsoft unless this is set
	// before the library loads.
	if err := os.Setenv("ORT_DISABLE_TELEMETRY", "1"); err != nil {
		return err
	}
	ort.SetSharedLibraryPath(library)
	return ort.InitializeEnvironment()
}

// encoder turns texts into vectors of length 1.
type encoder struct {
	prefix    string
	tokenizer *tokenizers.Tokenizer
	session   *ort.DynamicAdvancedSession
	inputs    []string
}

func load(s settings) (*encoder, error) {
	m := models[s.model]
	config, err := m.read(s, tokenizerFile)
	if err != nil {
		return nil, err
	}
	if config, err = withoutPadding(config); err != nil {
		return nil, err
	}
	model, err := m.read(s, s.precision)
	if err != nil {
		return nil, err
	}
	inputs, outputs, err := ort.GetInputOutputInfoWithONNXData(model)
	if err != nil {
		return nil, err
	}
	e := &encoder{prefix: m.prefix}
	for _, input := range inputs {
		e.inputs = append(e.inputs, input.Name)
	}
	options, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer func() { _ = options.Destroy() }()
	if err := options.SetIntraOpNumThreads(s.threads); err != nil {
		return nil, err
	}
	// The first output is the last hidden state of every token.
	e.session, err = ort.NewDynamicAdvancedSessionWithONNXData(model, e.inputs, []string{outputs[0].Name}, options)
	if err != nil {
		return nil, err
	}
	e.tokenizer, err = tokenizers.FromBytesWithTruncation(config, m.maxTokens, tokenizers.TruncationDirectionRight)
	if err != nil {
		return nil, errors.Join(err, e.session.Destroy())
	}
	return e, nil
}

// withoutPadding changes the file, because the Go library obeys it and would pad
// texts on its own, without a mask.
func withoutPadding(config []byte) ([]byte, error) {
	var file map[string]json.RawMessage
	if err := json.Unmarshal(config, &file); err != nil {
		return nil, err
	}
	file["padding"] = json.RawMessage("null")
	return json.Marshal(file)
}

func (e *encoder) close() error {
	return errors.Join(e.session.Destroy(), e.tokenizer.Close())
}

func (e *encoder) tokens(text string) ([]uint32, error) {
	// The binding passes a C string, so a zero byte would cut the text.
	ids, _, err := e.tokenizer.EncodeErr(e.prefix+strings.ReplaceAll(text, "\x00", " "), true)
	return ids, err
}

// encode returns one vector per text. The texts are padded to the longest one.
func (e *encoder) encode(texts [][]uint32) ([][]float32, error) {
	longest := 0
	for _, ids := range texts {
		longest = max(longest, len(ids))
	}
	ids, mask := make([]int64, len(texts)*longest), make([]int64, len(texts)*longest)
	for i, text := range texts {
		for j := range longest {
			ids[i*longest+j] = padding
			if j < len(text) {
				ids[i*longest+j], mask[i*longest+j] = int64(text[j]), 1
			}
		}
	}
	values := map[string][]int64{"input_ids": ids, "attention_mask": mask, "token_type_ids": make([]int64, len(ids))}
	shape := ort.NewShape(int64(len(texts)), int64(longest))
	inputs := make([]ort.Value, 0, len(e.inputs))
	defer func() {
		for _, input := range inputs {
			_ = input.Destroy()
		}
	}()
	for _, name := range e.inputs {
		if values[name] == nil {
			return nil, fmt.Errorf("unknown input %q", name)
		}
		input, err := ort.NewTensor(shape, values[name])
		if err != nil {
			return nil, err
		}
		inputs = append(inputs, input)
	}
	outputs := []ort.Value{nil}
	if err := e.session.Run(inputs, outputs); err != nil {
		return nil, err
	}
	defer func() { _ = outputs[0].Destroy() }()
	hidden, ok := outputs[0].(*ort.Tensor[float32])
	if !ok || len(outputs[0].GetShape()) != 3 {
		return nil, fmt.Errorf("unexpected output %v", outputs[0].GetShape())
	}
	return pool(hidden.GetData(), mask, longest), nil
}

// padding is the token <pad> of XLM-RoBERTa, both models have its tokenizer.
const padding = 1

// pool takes the mean over the real tokens of every text and makes its length 1.
func pool(hidden []float32, mask []int64, longest int) [][]float32 {
	texts := len(mask) / longest
	width := len(hidden) / len(mask)
	result := make([][]float32, texts)
	for i := range result {
		sum := make([]float64, width)
		for j := range longest {
			if mask[i*longest+j] == 0 {
				continue
			}
			for k, value := range hidden[(i*longest+j)*width : (i*longest+j+1)*width] {
				sum[k] += float64(value)
			}
		}
		length := 0.0
		for _, value := range sum {
			length += value * value
		}
		length = math.Sqrt(length)
		result[i] = make([]float32, width)
		for k, value := range sum {
			result[i][k] = float32(value / length)
		}
	}
	return result
}

// encodeAll puts texts of a similar length into one batch, so that little is
// spent on padding.
func (e *encoder) encodeAll(texts []string, batch int, progress func(done int)) ([][]float32, error) {
	tokens, order := make([][]uint32, len(texts)), make([]int, len(texts))
	for i, text := range texts {
		var err error
		if tokens[i], err = e.tokens(text); err != nil {
			return nil, err
		}
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return len(tokens[a]) - len(tokens[b]) })
	result, done := make([][]float32, len(texts)), 0
	for part := range slices.Chunk(order, batch) {
		group := make([][]uint32, len(part))
		for i, text := range part {
			group[i] = tokens[text]
		}
		vectors, err := e.encode(group)
		if err != nil {
			return nil, err
		}
		for i, text := range part {
			result[text] = vectors[i]
		}
		done += len(part)
		progress(done)
	}
	return result, nil
}
