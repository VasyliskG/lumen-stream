package main

import (
	"math"
	"slices"
	"testing"
)

func TestWords(t *testing.T) {
	got := words("Об’єкт — «Під'їзд», 25-й дім!")
	if want := []string{"обєкт", "підїзд", "25", "й", "дім"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFind(t *testing.T) {
	text := words("Найкращі ставки на спорт, ставки")
	for phrase, want := range map[string]int{"ставки на спорт": 1, "ставка": -1, "спорт ставки": 3, "ставки ставки": -1} {
		if got := find(text, words(phrase)); got != want {
			t.Errorf("%q: got %d, want %d", phrase, got, want)
		}
	}
}

func TestFindNear(t *testing.T) {
	for heard, want := range map[string]bool{"ідиот": true, "ідіота": true, "діот": true, "едиот": false} {
		if got := findNear(words("ти "+heard), words("ідіот")) == 1; got != want {
			t.Errorf("%q: got %t", heard, got)
		}
	}
	if findNear(words("тільки лог"), words("лох")) >= 0 {
		t.Error("short words must be exact")
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		reference, hypothesis string
		want                  edits
	}{
		{"а б в", "а б в", edits{words: 3}},
		{"а б в", "а г в", edits{substituted: 1, words: 3}},
		{"а б в", "а в", edits{deleted: 1, words: 3}},
		{"а б в", "а б б в", edits{inserted: 1, words: 3}},
		{"а б", "", edits{deleted: 2, words: 2}},
		{"", "а б", edits{inserted: 2}},
	} {
		if got := compare(words(c.reference), words(c.hypothesis)); got != c.want {
			t.Errorf("%q and %q: got %+v, want %+v", c.reference, c.hypothesis, got, c.want)
		}
	}
}

func tone(n int, level float64) []float32 {
	samples := make([]float32, n)
	for i := range samples {
		samples[i] = float32(level * math.Sin(float64(i)))
	}
	return samples
}

func TestVoiced(t *testing.T) {
	begin, end := voiced(slices.Concat(silence(1), tone(sampleRate, 0.5), silence(2)))
	if begin != sampleRate || end != 2*sampleRate {
		t.Errorf("got %d-%d", begin, end)
	}
}

func TestAddNoise(t *testing.T) {
	speech := slices.Concat(silence(1), tone(sampleRate, 0.1))
	mixed := addNoise(speech, tone(sampleRate/2, 0.7), 100, 10)
	// The first second has only the noise.
	ratio := 10 * math.Log10(power(speech[sampleRate:])/power(mixed[:sampleRate]))
	if math.Abs(ratio-10) > 0.1 {
		t.Errorf("speech is louder by %.2f dB, want 10", ratio)
	}
}

func TestJoinTokens(t *testing.T) {
	got := joinTokens([]string{" Ти", " ту", "пий", "?"}, []float32{0.25, 0.5, 0.7, 0.9})
	want := []word{{"Ти", 0.25}, {"тупий?", 0.5}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEvenLoudness(t *testing.T) {
	quiet := []float32{0, 0.045, -0.09}
	got := evenLoudness(quiet)
	if math.Abs(float64(got[2])+0.9) > 1e-6 || math.Abs(float64(got[1])-0.45) > 1e-6 {
		t.Errorf("a quiet recording became %v", got)
	}
	if quiet[2] != -0.09 {
		t.Error("the recording itself was changed")
	}
	if got := evenLoudness([]float32{0.0001}); math.Abs(float64(got[0])-0.01) > 1e-6 {
		t.Errorf("the gain is not limited: %v", got)
	}
	if got := evenLoudness([]float32{0, 0}); got[0] != 0 {
		t.Errorf("silence became %v", got)
	}
}
