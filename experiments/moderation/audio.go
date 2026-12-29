package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	audioResults = "results/audio.csv"
	// sentences is how many of FLEURS go to the service, the same as in the probe.
	sentences = 250
	// The recordings of the probe are 16 kHz, 16 bits, mono.
	minuteSize = 60 * 16000 * 2
)

// soundSet is a group of recordings with the same right answer.
type soundSet struct {
	name      string
	violation bool
	files     []string
}

// heard is the answer about one recording.
type heard struct {
	set, file string
	verdict   string
	word      string // exact, near or empty
	toxicity  float64
}

// checkSound sends the recordings of experiments/speech through the service.
func checkSound(ctx context.Context, c *client, data string) error {
	v, err := findVariant("recommended")
	if err != nil {
		return err
	}
	rules, err := readRules()
	if err != nil {
		return err
	}
	if err := c.configure(ctx, v, rules); err != nil {
		return err
	}
	sets, err := soundSets(data)
	if err != nil {
		return err
	}
	run := rand.Text()
	var all []heard
	for _, set := range sets {
		for _, file := range set.files {
			sound, err := excerpt(filepath.Join(data, file))
			if err != nil {
				return err
			}
			verdict, findings, err := c.check(ctx, run+":"+file, []item{{Kind: "audio", Label: "audio", Data: sound}})
			if err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
			all = append(all, newHeard(set.name, file, verdict, findings))
		}
	}
	if err := writeHeard(all); err != nil {
		return err
	}
	return reportSound(sets, all)
}

func soundSets(data string) ([]soundSet, error) {
	read, err := readSentences(filepath.Join(data, "test.tsv"))
	if err != nil {
		return nil, err
	}
	recordings := os.DirFS(data)
	phrases, err := fs.Glob(recordings, "phrases/*/*.wav")
	if err != nil {
		return nil, err
	}
	noise, err := fs.Glob(recordings, "nospeech/*.wav")
	if err != nil {
		return nil, err
	}
	sets := []soundSet{
		{name: "phrases with a stop word", violation: true, files: phrases},
		{name: "read sentences", files: read},
		{name: "music and noise", files: noise},
	}
	for _, set := range sets {
		if len(set.files) == 0 {
			return nil, fmt.Errorf("no %s in %s, see experiments/speech", set.name, data)
		}
	}
	return sets, nil
}

// readSentences takes the first recording of every sentence.
func readSentences(name string) ([]string, error) {
	table, err := os.ReadFile(name) //nolint:gosec // a file of the experiment
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var files []string
	for line := range strings.Lines(string(table)) {
		id, rest, _ := strings.Cut(line, "\t")
		file, _, ok := strings.Cut(rest, "\t")
		if !ok || seen[id] || len(files) == sentences {
			continue
		}
		seen[id] = true
		files = append(files, filepath.Join("test", file))
	}
	return files, nil
}

// excerpt returns the recording, or its first minute: the service takes no more.
func excerpt(name string) ([]byte, error) {
	sound, err := os.ReadFile(name) //nolint:gosec // a file of the experiment
	if err != nil {
		return nil, err
	}
	// FFmpeg writes its name between the format and the samples.
	at := strings.Index(string(sound[:min(len(sound), 4096)]), "data")
	if at < 0 || len(sound) < at+8 {
		return nil, fmt.Errorf("%s is not a WAV file", name)
	}
	samples := sound[at+8:]
	samples = samples[:min(len(samples)/2*2, minuteSize)]
	short := slices.Concat(sound[:36], []byte("data\x00\x00\x00\x00"), samples)
	binary.LittleEndian.PutUint32(short[4:], uint32(len(short)-8))  //nolint:gosec // a minute
	binary.LittleEndian.PutUint32(short[40:], uint32(len(samples))) //nolint:gosec // a minute
	return short, nil
}

func newHeard(set, file, verdict string, findings []finding) heard {
	h := heard{set: set, file: file, verdict: verdict}
	for _, f := range findings {
		switch {
		case f.Category == "toxicity":
			h.toxicity = max(h.toxicity, f.Confidence)
		case f.Category == "stop_word" && f.Speech != nil && f.Speech.IsExact != nil && *f.Speech.IsExact:
			h.word = "exact"
		case f.Category == "stop_word" && h.word == "":
			h.word = "near"
		}
	}
	return h
}

func writeHeard(all []heard) error {
	rows := [][]string{{"set", "file", "verdict", "stop_word", "toxicity"}}
	for _, h := range all {
		rows = append(rows, []string{h.set, h.file, h.verdict, h.word, strconv.FormatFloat(h.toxicity, 'f', 4, 64)})
	}
	file, err := os.Create(audioResults)
	if err != nil {
		return err
	}
	return errors.Join(csv.NewWriter(file).WriteAll(rows), file.Close())
}

// reportSound prints how many recordings of every set reached a moderator and why. A
// rejected one is an error: sound alone must never reject.
func reportSound(sets []soundSet, all []heard) error {
	fmt.Println("| Recordings | Right answer | Number | To a moderator | Exact word | Near word | Only the model | Rejected |")
	fmt.Println("| --- | --- | --- | --- | --- | --- | --- | --- |")
	rejected := 0
	for _, set := range sets {
		stopped, exact, near, model := 0, 0, 0, 0
		for _, h := range all {
			if h.set != set.name || h.verdict == "allow" {
				continue
			}
			if h.verdict == "reject" {
				rejected++
			}
			stopped++
			switch h.word {
			case "exact":
				exact++
			case "near":
				near++
			default:
				model++
			}
		}
		right := "allow"
		if set.violation {
			right = "review"
		}
		n := len(set.files)
		low, high := wilson(stopped, n)
		fmt.Printf("| %s | %s | %d | %d, %s | %d | %d | %d | 0 |\n",
			set.name, right, n, stopped, interval(ratio(stopped, n), low, high), exact, near, model)
	}
	if rejected > 0 {
		return fmt.Errorf("%d recordings are rejected, sound may only ask for a moderator", rejected)
	}
	return nil
}
