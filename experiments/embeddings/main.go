// Command embeddings turns texts into vectors with a small multilingual model.
// It is a part of the experiment about new films, see README.md.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type settings struct {
	data      string
	model     string
	precision string
	threads   int
	batch     int
	input     string
	output    string
	runs      int
}

func (s settings) dir() string { return filepath.Join(s.data, s.model) }

func (s settings) file(name string) string {
	if name == tokenizerFile {
		return filepath.Join(s.dir(), name)
	}
	return filepath.Join(s.dir(), name+".onnx")
}

var commands = map[string]func(settings) error{
	"fetch":   fetch,
	"vectors": vectors,
	"bench":   bench,
	"demo":    demo,
}

func main() {
	if err := start(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "embeddings:", err)
		os.Exit(1)
	}
}

func start(args []string) error {
	var command func(settings) error
	if len(args) > 0 {
		command = commands[args[0]]
	}
	if command == nil {
		return errors.New("usage: embeddings fetch|vectors|bench|demo [flags]")
	}
	var s settings
	var library string
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.StringVar(&s.data, "data", "/data", "directory with the models")
	flags.StringVar(&library, "library", "/lib/libonnxruntime.so.1.31.0", "ONNX Runtime library")
	flags.StringVar(&s.model, "model", "e5", "e5 or minilm")
	flags.StringVar(&s.precision, "precision", "float32", "float32 or int8")
	flags.IntVar(&s.threads, "threads", runtime.NumCPU(), "threads for one inference")
	flags.IntVar(&s.batch, "batch", 32, "vectors: texts in one inference")
	flags.StringVar(&s.input, "in", "", "vectors: file with one text per line; demo and bench: demo.tsv")
	flags.StringVar(&s.output, "out", "", "vectors: file for the result")
	flags.IntVar(&s.runs, "runs", 300, "bench: number of measured texts")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if _, known := models[s.model]; !known || s.precision != "float32" && s.precision != "int8" {
		return fmt.Errorf("unknown model %q or precision %q", s.model, s.precision)
	}
	if s.batch < 1 || s.runs < 1 || s.threads < 1 {
		return errors.New("-batch, -runs and -threads must be at least 1")
	}
	if args[0] != "fetch" {
		if err := startRuntime(library); err != nil {
			return err
		}
	}
	return command(s)
}

// header is the first line of the result; receval checks it.
type header struct {
	Model       string `json:"model"`
	Revision    string `json:"revision"`
	ModelSHA256 string `json:"modelSha256"`
	Precision   string `json:"precision"`
	TextsSHA256 string `json:"textsSha256"`
	Rows        int    `json:"rows"`
	Width       int    `json:"width"`
}

func vectors(s settings) error {
	input, err := os.ReadFile(s.input)
	if err != nil {
		return err
	}
	texts := strings.Split(strings.TrimSuffix(string(input), "\n"), "\n")
	e, err := load(s)
	if err != nil {
		return err
	}
	defer func() { _ = e.close() }()
	started := time.Now()
	result, err := e.encodeAll(texts, s.batch, func(done int) {
		if done%(s.batch*500) == 0 {
			fmt.Printf("%d of %d, %.0f s\n", done, len(texts), time.Since(started).Seconds())
		}
	})
	if err != nil {
		return err
	}
	took := time.Since(started)

	sum := sha256.Sum256(input)
	m := models[s.model]
	first, err := json.Marshal(header{
		Model: m.repository, Revision: m.revision, ModelSHA256: m.files[s.precision].sum, Precision: s.precision,
		TextsSHA256: hex.EncodeToString(sum[:]), Rows: len(result), Width: len(result[0]),
	})
	if err != nil {
		return err
	}
	var out bytes.Buffer
	writer := bufio.NewWriter(&out)
	_, _ = writer.Write(append(first, '\n'))
	for _, row := range result {
		if err := binary.Write(writer, binary.LittleEndian, row); err != nil {
			return err
		}
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	if err := os.WriteFile(s.output, out.Bytes(), 0o644); err != nil { // #nosec G306 -- nothing secret
		return err
	}
	peak, err := peakMemory()
	if err != nil {
		return err
	}
	fmt.Printf("%d texts in %.0f s, %.1f ms per text, peak memory %d MiB\n",
		len(texts), took.Seconds(), ms(took)/float64(len(texts)), peak)
	return nil
}

// bench measures one video at a time, as the worker would do it.
func bench(s settings) error {
	videos, err := readVideos(s.input)
	if err != nil {
		return err
	}
	started := time.Now()
	e, err := load(s)
	if err != nil {
		return err
	}
	defer func() { _ = e.close() }()
	encode := func(i int) (int, error) {
		ids, err := e.tokens(videos[i%len(videos)].text())
		if err != nil {
			return 0, err
		}
		_, err = e.encode([][]uint32{ids})
		return len(ids), err
	}
	if _, err := encode(0); err != nil {
		return err
	}
	first := time.Since(started)
	times, lengths := make([]time.Duration, s.runs), make([]int, s.runs)
	for i := range times {
		begin := time.Now()
		if lengths[i], err = encode(i); err != nil {
			return err
		}
		times[i] = time.Since(begin)
	}
	peak, err := peakMemory()
	if err != nil {
		return err
	}
	slices.Sort(times)
	slices.Sort(lengths)
	fmt.Printf("%s %s, threads %d: median %.1f ms, 95 %% within %.1f ms, median %d tokens; first answer after %.2f s, peak memory %d MiB\n",
		s.model, s.precision, s.threads, ms(times[len(times)/2]), ms(times[len(times)*95/100]), lengths[len(lengths)/2], first.Seconds(), peak)
	return nil
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

// peakMemory asks the kernel, because Go does not see the memory of ONNX Runtime.
func peakMemory() (int, error) {
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0, err
	}
	for line := range strings.Lines(string(status)) {
		var kib int
		if _, err := fmt.Sscanf(line, "VmHWM: %d kB", &kib); err == nil {
			return kib / 1024, nil
		}
	}
	return 0, errors.New("no VmHWM in /proc/self/status")
}
