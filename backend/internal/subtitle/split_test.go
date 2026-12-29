package subtitle

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// speech gives every word 300 ms and starts at the given moment. "|" is a pause of a
// second.
func speech(startMs int32, text string) []Word {
	var words []Word
	at := startMs
	for _, word := range strings.Fields(text) {
		if word == "|" {
			at += 1000
			continue
		}
		words = append(words, Word{word, at, at + 300})
		at += 300
	}
	return words
}

func texts(lines []Line) []string {
	found := make([]string, 0, len(lines))
	for _, l := range lines {
		found = append(found, l.Text)
	}
	return found
}

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []string
	}{
		{"nothing", "", []string{}},
		{"music", "Yeah. | A", []string{}},
		{"one line", "Добрий день усім", []string{"Добрий день усім"}},
		{"unknown letters", "<unk>Касабланка<unk>, <unk> біле місто", []string{"Касабланка, біле місто"}},
		{"a pause", "Добрий день | усім глядачам", []string{"Добрий день", "усім глядачам"}},
		{"a sentence", "Сьогодні ми печемо хліб. Візьміть борошно", []string{"Сьогодні ми печемо хліб.", "Візьміть борошно"}},
		{"a short sentence stays with the next one", "Так. Візьміть борошно", []string{"Так. Візьміть борошно"}},
		{
			"a comma before the limit",
			"Спочатку просійте борошно крізь дрібне сито, потім додайте дріжджі цукор сіль і трохи теплої води",
			[]string{"Спочатку просійте борошно крізь дрібне сито,", "потім додайте дріжджі цукор сіль і трохи теплої води"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := texts(newLines([]Excerpt{{Phrases: [][]Word{speech(0, tc.text)}}})); !slices.Equal(got, tc.want) {
				t.Errorf("lines = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLinesFitTheScreen(t *testing.T) {
	long := strings.Repeat("слово ", 90) + strings.Repeat("ї", 200) + strings.Repeat(" довге-слово-що-майже-на-весь-рядок", 9) + " кінець"
	stretched := []Word{{"Гул", 0, 30_000}, {"далі", 30_000, 30_000}, {"і", 30_000, 30_000}, {" ", 30_100, 30_200}}
	for name, words := range map[string][]Word{"long": speech(0, long), "stretched": stretched} {
		lines := newLines([]Excerpt{{Phrases: [][]Word{words}}})
		if len(lines) == 0 {
			t.Fatalf("%s: no lines", name)
		}
		for i, l := range lines {
			parts := rows(l.Text)
			if len(parts) == 0 || len(parts) > maxRows ||
				slices.ContainsFunc(parts, func(row string) bool { return utf8.RuneCountInString(row) > maxRowChars }) {
				t.Errorf("%s: line %d has rows %q", name, i, parts)
			}
			if l.EndMs <= l.StartMs || l.EndMs-l.StartMs > maxLineMs {
				t.Errorf("%s: line %d is from %d to %d", name, i, l.StartMs, l.EndMs)
			}
			if i > 0 && (l.StartMs <= lines[i-1].StartMs || l.StartMs < lines[i-1].EndMs) {
				t.Errorf("%s: line %d starts at %d, the previous one is from %d to %d", name, i, l.StartMs, lines[i-1].StartMs, lines[i-1].EndMs)
			}
		}
		letters := func(s string) string { return strings.Join(strings.Fields(s), "") }
		want := ""
		for _, w := range words {
			want += letters(w.Text)
		}
		if got := letters(strings.Join(texts(lines), "")); got != want {
			t.Errorf("%s: the text has changed: %q", name, got)
		}
	}
}

func TestShortLineStaysLongEnough(t *testing.T) {
	lines := newLines([]Excerpt{{Phrases: [][]Word{{{"Так", 100, 300}, {"Ні", 5000, 5100}, {"Ні", 5750, 5800}}}}})
	var got []string
	for _, l := range lines {
		got = append(got, fmt.Sprintf("%d-%d", l.StartMs, l.EndMs))
	}
	if want := []string{"100-1100", "5000-5750", "5750-6750"}; !slices.Equal(got, want) {
		t.Errorf("times = %v, want %v", got, want)
	}
}

func TestMerge(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second []Word // the second excerpt starts at 58 s, its times are its own
		want          string
	}{
		{
			"the same words in both", speech(57_400, "перед самою межею стоять слова"),
			speech(0, "самою межею стоять слова далі"), "перед самою межею стоять слова далі",
		},
		{
			"a word is cut on both borders", []Word{{"межею", 58_600, 58_900}, {"стоя", 59_800, 60_000}},
			[]Word{{"жею", 0, 100}, {"Межею,", 700, 1000}, {"стоять", 1800, 2300}}, "межею стоять",
		},
		{
			"nothing in common", []Word{{"раз", 58_100, 58_400}, {"зва", 59_700, 60_000}},
			[]Word{{"рас", 100, 400}, {"два", 1700, 2000}}, "раз два",
		},
		{"the second is silent", speech(57_000, "кінець"), nil, "кінець"},
		{"the first is silent", nil, speech(0, "початок"), "початок"},
		{"a word repeats", speech(57_800, "так так так так так"), speech(0, "так так так так"), "так так так так так"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			words := merge([]Excerpt{{Phrases: [][]Word{tc.first}}, {StartMs: 58_000, Phrases: [][]Word{tc.second}}})
			if got := join(words); got != tc.want {
				t.Errorf("text = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWebVTT(t *testing.T) {
	got := webVTT([]Line{
		{StartMs: 0, EndMs: 1500, Text: "Якщо a < b && b --> c"},
		{StartMs: 3_723_004, EndMs: 3_725_000, Text: "Спочатку просійте борошно крізь дрібне сито, потім додайте"},
	})
	want := `WEBVTT

00:00:00.000 --> 00:00:01.500
Якщо a &lt; b &amp;&amp; b --&gt; c

01:02:03.004 --> 01:02:05.000
Спочатку просійте борошно крізь
дрібне сито, потім додайте
`
	if got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}
