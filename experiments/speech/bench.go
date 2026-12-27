package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// minutes makes different recordings of one minute.
func minutes(s settings) ([][]float32, error) {
	var all []float32
	need := s.runs * 60 * sampleRate
	switch s.input {
	case "speech":
		list, err := recordings(s.data, "test")
		if err != nil {
			return nil, err
		}
		for i := 0; len(all) < need; i++ {
			samples, err := readAudio(s.data, "test", list[i%len(list)].file)
			if err != nil {
				return nil, err
			}
			begin, end := voiced(samples)
			// The detector skips very quiet speech, and the time would look too good.
			all = append(all, evenLoudness(samples[begin:end])...)
		}
	case "phrases":
		for i := 0; len(all) < need; i++ {
			voice := voices[i/len(phrases())%len(voices)].name
			samples, err := readAudio(s.data, "phrases", voice, fileName(i%len(phrases())))
			if err != nil {
				return nil, err
			}
			all = append(append(all, samples...), silence(1)...)
		}
	default:
		return nil, fmt.Errorf("unknown input %q", s.input)
	}
	return slices.Collect(slices.Chunk(all[:need], 60*sampleRate)), nil
}

// bench measures one model in a fresh process, so that the memory and the start
// time belong only to it.
func bench(s settings) error {
	parts, err := minutes(s)
	if err != nil {
		return err
	}
	before, err := readMemory()
	if err != nil {
		return err
	}
	started := time.Now()
	l, err := newListener(s)
	if err != nil {
		return err
	}
	defer l.close()
	if _, err := l.engine.transcribe(parts[0][:sampleRate]); err != nil {
		return err
	}
	first := time.Since(started)
	var spent []time.Duration
	var search time.Duration
	var phrases int
	for _, part := range parts {
		begin := time.Now()
		heard, err := l.listen(part)
		if err != nil {
			return err
		}
		spent = append(spent, time.Since(begin))
		phrases += len(heard)
		if l.detector != nil {
			begin = time.Now()
			l.detector.segments(part)
			search += time.Since(begin)
		}
	}
	after, err := readMemory()
	if err != nil {
		return err
	}
	slices.Sort(spent)
	fmt.Printf("%s %s threads=%d: a minute takes %.1f s (median), %.1f s (slowest of %d), %.1f segments, search of speech %.2f s; first answer %.2f s; memory %d MiB, peak %d MiB (%d before the model)\n",
		s.name(), s.input, s.threads, spent[len(spent)/2].Seconds(), spent[len(spent)-1].Seconds(), len(spent),
		float64(phrases)/float64(len(parts)), search.Seconds()/float64(len(parts)), first.Seconds(), after.current, after.peak, before.current)
	return nil
}

type memory struct{ current, peak int }

// readMemory asks the kernel, because Go does not see the memory of the models.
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
