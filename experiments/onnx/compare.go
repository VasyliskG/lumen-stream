package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/VasyliskG/lumen-stream/experiments/onnx/imageprep"
)

// row is one reference answer from python/reference.py.
type row struct {
	Source string   `json:"source"`
	Text   string   `json:"text"`
	Toxic  int      `json:"toxic"`
	IDs    []uint32 `json:"ids"`
	File   string   `json:"file"`
	Margin *float64 `json:"margin"`
}

func readReference(s settings) ([]row, error) {
	file, err := os.Open(filepath.Join(s.data, "reference", s.model+".jsonl"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	var rows []row
	for decoder := json.NewDecoder(bufio.NewReader(file)); ; {
		var r row
		if err := decoder.Decode(&r); errors.Is(err, io.EOF) {
			return rows, nil
		} else if err != nil {
			return nil, err
		}
		rows = append(rows, r)
	}
}

// verdict uses the default thresholds of the moderation service.
func verdict(probability float64) string {
	switch {
	case probability >= 0.9:
		return "reject"
	case probability >= 0.5:
		return "review"
	default:
		return "allow"
	}
}

// drift collects the absolute differences between two series of numbers.
type drift struct {
	count    int
	sum, max float64
}

func (d *drift) add(want, got float64) {
	delta := math.Abs(want - got)
	d.count++
	d.sum += delta
	d.max = max(d.max, delta)
}

func (d *drift) String() string {
	return fmt.Sprintf("mean %.6f, max %.6f", d.sum/float64(d.count), d.max)
}

// answerDrift compares the margins of two models for the same content.
type answerDrift struct {
	verdicts, classes     int
	margin, probabilities drift
}

func (d *answerDrift) add(want, got float64) {
	if verdict(probability(want)) != verdict(probability(got)) {
		d.verdicts++
	}
	if (want >= 0) != (got >= 0) {
		d.classes++
	}
	d.margin.add(want, got)
	d.probabilities.add(probability(want), probability(got))
}

func (d *answerDrift) String() string {
	return fmt.Sprintf("answers %d, changed verdicts %d (class %d); difference of probability: %s; of logits: %s",
		d.margin.count, d.verdicts, d.classes, &d.probabilities, &d.margin)
}

// parity compares the answers in Go with the answers of the original model.
func parity(s settings) error {
	rows, err := readReference(s)
	if err != nil {
		return err
	}
	if s.model == "image" {
		return imageParity(s, rows)
	}
	model, err := loadText(s.dir(), s.precision, s.threads)
	if err != nil {
		return err
	}
	defer func() { _ = model.close() }()
	var different int
	var result answerDrift
	for _, r := range rows {
		ids, err := model.tokens(r.Text)
		if err != nil {
			return fmt.Errorf("tokens of %q: %w", r.Text, err)
		}
		if !slices.Equal(ids, r.IDs) {
			different++
			fmt.Printf("different tokens of %.60q: want %d, got %d\n", r.Text, len(r.IDs), len(ids))
		}
		if r.Margin == nil {
			continue
		}
		got, err := model.classify(ids)
		if err != nil {
			return err
		}
		before := result.verdicts
		result.add(*r.Margin, got)
		if result.verdicts > before {
			fmt.Printf("different verdict (%s, %d tokens): want %.3f, got %.3f\n",
				r.Source, len(ids), probability(*r.Margin), probability(got))
		}
	}
	fmt.Printf("%s %s: texts %d, different tokens %d; %s\n", s.model, s.precision, len(rows), different, &result)
	if different > 0 {
		return errors.New("tokens differ from the reference")
	}
	return nil
}

func imageParity(s settings, rows []row) error {
	model, err := loadImage(s.dir(), s.precision, s.threads)
	if err != nil {
		return err
	}
	defer func() { _ = model.close() }()
	// Lossy formats are apart: their decoders may round differently.
	pixels := map[string]*drift{}
	var result answerDrift
	for _, r := range rows {
		path := filepath.Join(s.data, "images", r.File)
		file, err := os.ReadFile(path) // #nosec G304 -- the user of the probe gives the path
		if err != nil {
			return err
		}
		got, err := imageprep.Pixels(file)
		if err != nil {
			return fmt.Errorf("%s: %w", r.File, err)
		}
		want, err := readPixels(path + ".f32")
		if err != nil {
			return err
		}
		format := filepath.Ext(r.File)
		if pixels[format] == nil {
			pixels[format] = &drift{}
		}
		for i := range want {
			// In steps of the 8-bit scale.
			pixels[format].add(float64(want[i])*127.5, float64(got[i])*127.5)
		}
		margin, err := model.classify(got)
		if err != nil {
			return err
		}
		result.add(*r.Margin, margin)
	}
	for format, d := range pixels {
		fmt.Printf("%s: pixel difference (0-255) %s\n", format, d)
	}
	fmt.Printf("%s %s: %s\n", s.model, s.precision, &result)
	return nil
}

func readPixels(path string) ([]float32, error) {
	file, err := os.Open(path) // #nosec G304 -- the user of the probe gives the path
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	values := make([]float32, 3*imageprep.Size*imageprep.Size)
	return values, binary.Read(file, binary.LittleEndian, values)
}

// quality checks the labelled dataset with both precisions of a text model.
func quality(s settings) error {
	rows, err := readReference(s)
	if err != nil {
		return err
	}
	rows = slices.DeleteFunc(rows, func(r row) bool { return r.Source != "dataset" })
	answers := map[string][]float64{}
	for _, precision := range []string{"float32", "int8"} {
		if answers[precision], err = checkAll(s, precision, rows); err != nil {
			return err
		}
		var truePositive, falsePositive, falseNegative, trueNegative float64
		for i, margin := range answers[precision] {
			switch toxic := margin >= 0; {
			case toxic && rows[i].Toxic == 1:
				truePositive++
			case toxic:
				falsePositive++
			case rows[i].Toxic == 1:
				falseNegative++
			default:
				trueNegative++
			}
		}
		f1 := 2 * truePositive / (2*truePositive + falsePositive + falseNegative)
		f1Neutral := 2 * trueNegative / (2*trueNegative + falsePositive + falseNegative)
		fmt.Printf("%s %s: texts %d, precision %.3f, recall %.3f, F1 %.3f, macro F1 %.3f\n", s.model, precision, len(rows),
			truePositive/(truePositive+falsePositive), truePositive/(truePositive+falseNegative), f1, (f1+f1Neutral)/2)
	}
	var result answerDrift
	for i, margin := range answers["float32"] {
		result.add(margin, answers["int8"][i])
	}
	fmt.Printf("%s int8 against float32: %s\n", s.model, &result)
	return nil
}

// checkAll uses one thread per check and many checks at once: this is faster
// for a big set, and one session must stand parallel calls anyway.
func checkAll(s settings, precision string, rows []row) ([]float64, error) {
	model, err := loadText(s.dir(), precision, 1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = model.close() }()
	answers := make([]float64, len(rows))
	failures := make([]error, s.threads)
	var group sync.WaitGroup
	for worker := range s.threads {
		group.Go(func() {
			for i := worker; i < len(rows) && failures[worker] == nil; i += s.threads {
				answers[i], failures[worker] = model.check(rows[i].Text)
			}
		})
	}
	group.Wait()
	return answers, errors.Join(failures...)
}
