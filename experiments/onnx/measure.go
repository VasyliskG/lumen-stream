package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	warmUpRuns = 20
	// benchImage has the size of a video frame.
	benchImage = "coffee-720p.jpg"
)

// checker repeats checks of the prepared inputs, one after another.
type checker struct {
	check func(i int) error
	close func() error
}

func loadChecker(s settings) (*checker, error) {
	if s.model == "image" {
		file, err := os.ReadFile(filepath.Join(s.data, "images", benchImage)) // #nosec G304 -- the user of the probe gives the path
		if err != nil {
			return nil, err
		}
		model, err := loadImage(s.dir(), s.precision, s.threads)
		if err != nil {
			return nil, err
		}
		return &checker{close: model.close, check: func(int) error {
			_, err := model.check(file)
			return err
		}}, nil
	}
	texts, err := benchTexts(s)
	if err != nil {
		return nil, err
	}
	model, err := loadText(s.dir(), s.precision, s.threads)
	if err != nil {
		return nil, err
	}
	return &checker{close: model.close, check: func(i int) error {
		_, err := model.check(texts[i%len(texts)])
		return err
	}}, nil
}

func benchTexts(s settings) ([]string, error) {
	switch s.input {
	case "long":
		return []string{strings.Repeat("Автор пояснює, чому під'їзд закрили. ", 100)}, nil
	case "dataset", "all":
		rows, err := readReference(s)
		if err != nil {
			return nil, err
		}
		var texts []string
		for _, r := range rows {
			if s.input == "all" || r.Source == "dataset" {
				texts = append(texts, r.Text)
			}
		}
		return texts, nil
	default:
		return nil, fmt.Errorf("unknown input %q", s.input)
	}
}

// bench measures one model in a fresh process, so that the memory and the start
// time belong only to it.
func bench(s settings) error {
	started := time.Now()
	c, err := loadChecker(s)
	if err != nil {
		return err
	}
	defer func() { _ = c.close() }()
	load := time.Since(started)
	if err := c.check(0); err != nil {
		return err
	}
	first := time.Since(started)
	for i := range warmUpRuns {
		if err := c.check(i); err != nil {
			return err
		}
	}
	times := make([]time.Duration, s.runs)
	for i := range times {
		begin := time.Now()
		if err := c.check(i); err != nil {
			return err
		}
		times[i] = time.Since(begin)
	}
	memory, err := readMemory()
	if err != nil {
		return err
	}
	input := s.input
	if s.model == "image" {
		input = benchImage
	}
	fmt.Printf("%s %s %s threads=%d: p50 %.1f ms, p95 %.1f ms, max %.1f ms; load %.2f s, first answer %.2f s; memory %d MiB, peak %d MiB\n",
		s.model, s.precision, input, s.threads, ms(percentile(times, 50)), ms(percentile(times, 95)), ms(slices.Max(times)),
		load.Seconds(), first.Seconds(), memory.current, memory.peak)
	return nil
}

// percentile returns the nearest-rank percentile.
func percentile(times []time.Duration, percent int) time.Duration {
	sorted := slices.Sorted(slices.Values(times))
	return sorted[max((len(sorted)*percent+99)/100, 1)-1]
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

type memory struct{ current, peak int }

// readMemory asks the kernel, because Go does not see the memory of ONNX Runtime.
func readMemory() (memory, error) {
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return memory{}, err
	}
	var m memory
	for line := range strings.Lines(string(status)) {
		var kib int
		if _, err := fmt.Sscanf(line, "VmRSS: %d kB", &kib); err == nil {
			m.current = kib / 1024
		}
		if _, err := fmt.Sscanf(line, "VmHWM: %d kB", &kib); err == nil {
			m.peak = kib / 1024
		}
	}
	if m.current == 0 {
		return m, errors.New("no VmRSS in /proc/self/status")
	}
	return m, nil
}

// soak checks texts and images at the same time without a pause and prints the
// memory, which must stop growing.
func soak(s settings) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.duration)
	defer cancel()
	models := []string{"text", "image"}
	checkers := make([]*checker, len(models))
	for i, name := range models {
		one := s
		one.model = name
		// Texts of all lengths: memory pools grow with every new shape.
		one.input = "all"
		c, err := loadChecker(one)
		if err != nil {
			return err
		}
		defer func() { _ = c.close() }()
		checkers[i] = c
	}

	started := time.Now()
	report := func() {
		if m, err := readMemory(); err == nil {
			fmt.Printf("%4.0f s: memory %d MiB, peak %d MiB\n", time.Since(started).Seconds(), m.current, m.peak)
		}
	}
	report()
	counts := make([]int, len(models))
	failures := make([]error, len(models))
	var group sync.WaitGroup
	for i, c := range checkers {
		group.Go(func() {
			for ctx.Err() == nil {
				if failures[i] = c.check(counts[i]); failures[i] != nil {
					cancel()
					return
				}
				counts[i]++
			}
		})
	}
	ticker := time.NewTicker(max(s.duration/20, time.Second))
	defer ticker.Stop()
	for ctx.Err() == nil {
		select {
		case <-ticker.C:
			report()
		case <-ctx.Done():
		}
	}
	group.Wait()
	report()
	fmt.Printf("checks: text %d, image %d\n", counts[0], counts[1])
	return errors.Join(failures...)
}
