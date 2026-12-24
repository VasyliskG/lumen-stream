package catalog

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxWords  = 10
	minStem   = 3
	minPrefix = 4
)

// endings are the common endings of Ukrainian words, longest first.
var endings = []string{
	"ами", "ями", "ого", "ому", "ими", "ові", "еві",
	"ах", "ях", "ам", "ям", "ом", "ем", "єм", "ою", "ею", "єю", "ої", "ій", "ий", "их", "им", "ів", "їв",
	"а", "я", "о", "е", "є", "и", "і", "ї", "у", "ю", "ь",
}

// particles say nothing about the topic, so a video may lack them.
var particles = strings.Fields(`а але в від для до з за зі із й і на не о об по при про та у це чи що як
	a an and in of on the to`)

// textQuery turns what a person typed into a tsquery where every word must
// match. PostgreSQL has no Ukrainian dictionary, so other forms of a word are
// covered here: "карпати" finds "Карпатах" and "горах" finds "гори". The result is empty when the text has no words.
func textQuery(text string) string {
	// The words have only letters and digits, so they need no quotes in a tsquery.
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if topical := slices.DeleteFunc(slices.Clone(words), isParticle); len(topical) > 0 {
		words = topical
	}
	terms := make([]string, 0, min(len(words), maxWords))
	for _, word := range words[:min(len(words), maxWords)] {
		terms = append(terms, forms(word))
	}
	return strings.Join(terms, " & ")
}

func isParticle(word string) bool {
	return slices.Contains(particles, word)
}

// forms returns the part of a tsquery that matches a word with any ending.
func forms(word string) string {
	base := stem(word)
	if utf8.RuneCountInString(base) >= minPrefix {
		return base + ":*"
	}
	if base == word {
		return word
	}
	// A short prefix would match too much: "гор" is also in "город" and "горіх".
	return "(" + base + " | " + base + strings.Join(endings, " | "+base) + ")"
}

// stem cuts the longest known ending that leaves enough of the word.
func stem(word string) string {
	for _, ending := range endings {
		rest, found := strings.CutSuffix(word, ending)
		if found && utf8.RuneCountInString(rest) >= minStem {
			return rest
		}
	}
	return word
}
