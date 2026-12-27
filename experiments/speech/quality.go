package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-linux"
)

//go:embed phrases.tsv
var phrasesFile string

// phrase is a sentence with a stop word from experiments/moderation/rules.json.
type phrase struct{ stop, text string }

func phrases() []phrase {
	var all []phrase
	for line := range strings.Lines(phrasesFile) {
		stop, text, _ := strings.Cut(strings.TrimSpace(line), "\t")
		all = append(all, phrase{stop, text})
	}
	return all
}

const sentences = 250

type recording struct{ file, text string }

// recordings returns one recording of each of the first sentences in a part of
// FLEURS: "test", where all voices are male, or "women" of the training part.
func recordings(data, part string) ([]recording, error) {
	file, err := os.ReadFile(filepath.Join(data, part+".tsv")) // #nosec G304 -- the user of the probe gives the path
	if err != nil {
		return nil, err
	}
	var all []recording
	seen := map[string]bool{}
	for line := range strings.Lines(string(file)) {
		// Not a CSV reader: quotes in the sentences are ordinary characters.
		row := strings.Split(line, "\t")
		if len(row) < 4 {
			return nil, fmt.Errorf("%s.tsv: unexpected line %q", part, line)
		}
		if !seen[row[0]] && len(all) < sentences {
			seen[row[0]] = true
			all = append(all, recording{row[1], row[3]})
		}
	}
	return all, nil
}

// quality counts wrong words on real voices. The sentences have no stop words, so
// it also shows how often a rule would fire by mistake.
func quality(s settings) error {
	list, err := recordings(s.data, s.part)
	if err != nil {
		return err
	}
	l, err := newListener(s)
	if err != nil {
		return err
	}
	defer l.close()
	var total edits
	var long, longFound, alarms, nearAlarms int
	var length float64
	for _, r := range list {
		samples, err := readAudio(s.data, s.part, r.file)
		if err != nil {
			return err
		}
		for i := range samples {
			samples[i] *= float32(math.Pow(10, s.gain/20))
		}
		length += seconds(len(samples))
		parts, err := l.listen(samples)
		if err != nil {
			return err
		}
		want, got := words(r.text), words(fullText(parts))
		total.add(compare(want, got))
		for _, w := range want {
			// Most stop words have four letters or more; short ones are mostly prepositions.
			if utf8.RuneCountInString(w) >= 4 {
				long++
				if slices.Contains(got, w) {
					longFound++
				}
			}
		}
		for _, p := range phrases() {
			if stop := words(p.stop); find(got, stop) >= 0 && find(want, stop) < 0 {
				alarms++
				fmt.Printf("  false %q in %q\n", p.stop, fullText(parts))
			}
			if stop := words(p.stop); findNear(got, stop) >= 0 && find(want, stop) < 0 {
				nearAlarms++
				if s.verbose {
					fmt.Printf("  nearly %q in %q\n", p.stop, fullText(parts))
				}
			}
		}
		if s.verbose {
			fmt.Printf("  want %s\n  got  %s\n", strings.Join(want, " "), strings.Join(got, " "))
		}
	}
	fmt.Printf("%s, %s, %+.0f dB: %d recordings, %.0f min, %d words: WER %.1f %% (substituted %d, deleted %d, inserted %d); exact words of 4+ letters found %.1f %%; false stop words %d, with one wrong letter allowed %d\n",
		s.name(), s.part, s.gain, len(list), length/60, total.words, 100*total.rate(), total.substituted, total.deleted, total.inserted,
		100*float64(longFound)/float64(long), alarms, nearAlarms)
	return nil
}

// voice is a style of the synthetic voice.
type voice struct {
	name    string
	speaker int
}

// The first five styles are female, the others male.
var voices = []voice{{"woman1", 0}, {"woman2", 3}, {"man1", 5}, {"man2", 8}}

// speak makes recordings of the phrases: no open set has such words.
func speak(s settings) error {
	dir := filepath.Join(s.data, "sherpa-onnx-supertonic-3-tts-int8-2026-05-11")
	config := sherpa.OfflineTtsConfig{MaxNumSentences: 1}
	config.Model.NumThreads = s.threads
	config.Model.Supertonic = sherpa.OfflineTtsSupertonicModelConfig{
		DurationPredictor: filepath.Join(dir, "duration_predictor.int8.onnx"),
		TextEncoder:       filepath.Join(dir, "text_encoder.int8.onnx"),
		VectorEstimator:   filepath.Join(dir, "vector_estimator.int8.onnx"),
		Vocoder:           filepath.Join(dir, "vocoder.int8.onnx"),
		TtsJson:           filepath.Join(dir, "tts.json"),
		UnicodeIndexer:    filepath.Join(dir, "unicode_indexer.bin"),
		VoiceStyle:        filepath.Join(dir, "voice.bin"),
	}
	tts := sherpa.NewOfflineTts(&config)
	if tts == nil {
		return errors.New("cannot load the synthetic voice")
	}
	defer sherpa.DeleteOfflineTts(tts)
	for _, v := range voices {
		out := filepath.Join(s.data, "spoken", v.name)
		if err := os.MkdirAll(out, 0o750); err != nil {
			return err
		}
		for i, p := range phrases() {
			audio := tts.GenerateWithConfig(p.text, &sherpa.GenerationConfig{
				Sid: v.speaker, Speed: 1, NumSteps: 8, SilenceScale: 0.2, Extra: json.RawMessage(`{"lang": "uk"}`),
			}, nil)
			if audio == nil || !audio.Save(filepath.Join(out, fileName(i))) {
				return fmt.Errorf("cannot speak %q", p.text)
			}
		}
	}
	return nil
}

func fileName(phrase int) string { return fmt.Sprintf("%02d.wav", phrase+1) }

// condition is the noise around a phrase.
type condition struct {
	name, noise string
	snr         float64
}

var conditions = []condition{
	{"clean", "", 0},
	{"street, 10 dB", "street1.wav", 10},
	{"street, 0 dB", "street1.wav", 0},
	{"music, 5 dB", "music1.wav", 5},
}

// ruleWords counts the phrases in which the stop word reaches the rules. Every
// directory in data/phrases is a voice, so own recordings can be added.
func ruleWords(s settings) error {
	l, err := newListener(s)
	if err != nil {
		return err
	}
	defer l.close()
	dirs, err := os.ReadDir(filepath.Join(s.data, "phrases"))
	if err != nil {
		return err
	}
	for _, c := range conditions {
		var noise []float32
		if c.noise != "" {
			if noise, err = readAudio(s.data, "nospeech", c.noise); err != nil {
				return err
			}
		}
		var found, near, all int
		var summary []string
		for _, dir := range dirs {
			var ofVoice int
			for i, p := range phrases() {
				samples, err := readAudio(s.data, "phrases", dir.Name(), fileName(i))
				if err != nil {
					return err
				}
				samples = slices.Concat(silence(1), samples, silence(1))
				if noise != nil {
					samples = addNoise(samples, noise, i*7*sampleRate, c.snr)
				}
				parts, err := l.listen(samples)
				if err != nil {
					return err
				}
				all++
				heard, stop := words(fullText(parts)), words(p.stop)
				if findNear(heard, stop) >= 0 {
					near++
				}
				if find(heard, stop) >= 0 {
					ofVoice++
				} else if s.verbose {
					fmt.Printf("  %s, %s: no %q in %q\n", c.name, dir.Name(), p.stop, fullText(parts))
				}
			}
			found += ofVoice
			summary = append(summary, fmt.Sprintf("%s %d", dir.Name(), ofVoice))
		}
		fmt.Printf("%s, %s: found %d of %d, %.0f %% (%s); with one wrong letter allowed %d, %.0f %%\n",
			s.name(), c.name, found, all, 100*float64(found)/float64(all), strings.Join(summary, ", "), near, 100*float64(near)/float64(all))
	}
	return nil
}

// noSpeech counts the words that a model hears where nobody speaks: a minute of
// every sound, ten in total.
func noSpeech(s settings) error {
	l, err := newListener(s)
	if err != nil {
		return err
	}
	defer l.close()
	sounds := []string{"music1", "music2", "music3", "music4", "street1", "forest", "rain", "digital silence", "quiet hiss", "loud hiss"}
	random := rand.New(rand.NewPCG(1, 1)) // #nosec G404 -- the same noise every time
	var total int
	var passed float64
	for _, sound := range sounds {
		samples := silence(60)
		switch sound {
		case "digital silence":
		case "quiet hiss", "loud hiss":
			level := 0.001 // -60 dB, a quiet room
			if sound == "loud hiss" {
				level = 0.05
			}
			for i := range samples {
				samples[i] = float32(level * random.NormFloat64())
			}
		default:
			file, err := readAudio(s.data, "nospeech", sound+".wav")
			if err != nil {
				return err
			}
			samples = file[:60*sampleRate]
		}
		parts, err := l.listen(samples)
		if err != nil {
			return err
		}
		var given float64
		for _, p := range parts {
			given += seconds(len(p.samples))
		}
		heard := words(fullText(parts))
		total += len(heard)
		passed += given
		if len(heard) > 0 && s.verbose {
			fmt.Printf("  %s: %.0f s to the model, %d words: %.200q\n", sound, given, len(heard), fullText(parts))
		}
	}
	fmt.Printf("%s: %d invented words in %d minutes without speech, %.0f s given to the model\n", s.name(), total, len(sounds), passed)
	return nil
}

// times puts the phrases into one recording at known places and checks the place
// that a moderator would open.
func times(s settings) error {
	l, err := newListener(s)
	if err != nil {
		return err
	}
	defer l.close()
	noise, err := readAudio(s.data, "nospeech", "street1.wav")
	if err != nil {
		return err
	}
	var samples []float32
	type place struct{ begin, end float64 }
	var places []place
	for i := range phrases() {
		spoken, err := readAudio(s.data, "phrases", voices[i%len(voices)].name, fileName(i))
		if err != nil {
			return err
		}
		samples = append(samples, silence(1.5)...)
		begin, end := voiced(spoken)
		places = append(places, place{seconds(len(samples) + begin), seconds(len(samples) + end)})
		samples = append(samples, spoken...)
	}
	samples = append(samples, silence(1.5)...)
	parts, err := l.listen(addNoise(samples, noise, 0, 10))
	if err != nil {
		return err
	}
	var starts, ends []float64
	var hits, inside int
	for i, p := range phrases() {
		for _, part := range parts {
			from, to := seconds(part.start), seconds(part.end())
			if to < places[i].begin || from > places[i].end {
				continue
			}
			starts = append(starts, from-places[i].begin)
			ends = append(ends, to-places[i].end)
			var heard []string
			var begins []float64
			for _, w := range part.words {
				for _, one := range words(w.text) {
					heard = append(heard, one)
					begins = append(begins, from+w.start)
				}
			}
			if at := find(heard, words(p.stop)); at >= 0 {
				hits++
				if begins[at] >= places[i].begin-0.3 && begins[at] <= places[i].end {
					inside++
				}
			}
			break
		}
	}
	fmt.Printf("%s: %d phrases, %d segments, %d phrases met by a segment; start of the segment %s; end %s; the time of the stop word is inside its phrase %d of %d\n",
		s.name(), len(places), len(parts), len(starts), spread(starts), spread(ends), inside, hits)
	return nil
}

func spread(values []float64) string {
	if len(values) == 0 {
		return "unknown"
	}
	slices.Sort(values)
	return fmt.Sprintf("%+.2f s (median), %+.2f..%+.2f", values[len(values)/2], values[0], values[len(values)-1])
}
