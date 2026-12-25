// Command probe checks whether the moderation models can run in Go: it compares
// the answers with the original models and measures time and memory.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type settings struct {
	data      string
	model     string
	precision string
	threads   int
	input     string
	labels    string
	runs      int
	duration  time.Duration
}

func (s settings) dir() string { return filepath.Join(s.data, s.model) }

var commands = map[string]func(settings) error{
	"parity":  parity,
	"quality": quality,
	"bench":   bench,
	"soak":    soak,
	"images":  images,
}

func main() {
	if err := start(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}

func start(args []string) error {
	var command func(settings) error
	if len(args) > 0 {
		command = commands[args[0]]
	}
	if command == nil {
		return fmt.Errorf("usage: probe parity|quality|bench|soak|images [flags]")
	}
	var s settings
	var library string
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.StringVar(&s.data, "data", "/data", "directory with models and reference answers")
	flags.StringVar(&library, "library", "/lib/libonnxruntime.so.1.31.0", "ONNX Runtime library")
	flags.StringVar(&s.model, "model", "text", "text, text2 or image")
	flags.StringVar(&s.precision, "precision", "int8", "float32 or int8")
	flags.IntVar(&s.threads, "threads", runtime.NumCPU(), "threads for one inference")
	flags.StringVar(&s.input, "input", "dataset", "bench of a text model: dataset (real comments) or long (512 tokens)")
	flags.StringVar(&s.labels, "labels", "", "quality: CSV file with the columns toxic and text instead of the crowdsourced dataset")
	flags.IntVar(&s.runs, "runs", 300, "bench: number of measured checks")
	flags.DurationVar(&s.duration, "duration", 10*time.Minute, "soak: how long to work")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if err := startRuntime(library); err != nil {
		return err
	}
	return command(s)
}
