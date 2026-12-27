// Command probe checks whether Ukrainian speech can be recognized on a processor
// well and fast enough to moderate the sound of videos.
package main

import (
	"flag"
	"fmt"
	"os"
)

type settings struct {
	data    string
	model   string
	threads int
	vad     bool
	level   bool
	part    string
	gain    float64
	input   string
	runs    int
	verbose bool
}

var commands = map[string]func(settings) error{
	"speak":   speak,
	"quality": quality,
	"words":   ruleWords,
	"silence": noSpeech,
	"times":   times,
	"bench":   bench,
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
		return fmt.Errorf("usage: probe speak|quality|words|silence|times|bench [flags]")
	}
	var s settings
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.StringVar(&s.data, "data", "/data", "directory made by scripts/prepare.sh")
	flags.StringVar(&s.model, "model", "parakeet", "whisper-tiny, whisper-base, whisper-small (ONNX Runtime), cpp-tiny, cpp-base, cpp-small (whisper.cpp) or parakeet")
	flags.IntVar(&s.threads, "threads", 4, "threads of the model")
	flags.BoolVar(&s.vad, "vad", true, "look for speech first; false gives everything to the model")
	flags.BoolVar(&s.level, "level", false, "make every recording equally loud before looking for speech")
	flags.StringVar(&s.part, "part", "test", "quality: test or women, a part of FLEURS")
	flags.Float64Var(&s.gain, "gain", 0, "quality: make the recordings louder by so many decibels, or quieter")
	flags.StringVar(&s.input, "input", "speech", "bench: speech (read sentences without pauses) or phrases (short phrases with pauses)")
	flags.IntVar(&s.runs, "runs", 10, "bench: how many different minutes")
	flags.BoolVar(&s.verbose, "v", false, "print the recognized texts")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	return command(s)
}

func (s settings) name() string {
	name := s.model
	if !s.vad {
		name += " without the detector"
	}
	if s.level {
		name += " with even loudness"
	}
	return name
}
