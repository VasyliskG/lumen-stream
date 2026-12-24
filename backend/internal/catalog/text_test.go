package catalog

import (
	"strings"
	"testing"
)

func TestTextQuery(t *testing.T) {
	for text, want := range map[string]string{
		"Карпати":               "карпат:*",
		"Похід на Говерлу!":     "похід:* & говерл:*",
		"рецептами":             "рецепт:*",
		"Go: 1.27 & 'x' | !y":   "go & 1 & 27 & x & y",
		"на":                    "на",
		"  ":                    "",
		"?!":                    "",
		"0 b c d e f g h i j k": "0 & b & c & d & e & f & g & h & i & j",
	} {
		if got := textQuery(text); got != want {
			t.Errorf("textQuery(%q) = %q, want %q", text, got, want)
		}
	}
	if got := textQuery("гори"); got != textQuery("у горах") || !strings.Contains(got, " | гору | ") {
		t.Errorf("textQuery of a short word = %q", got)
	}
}
