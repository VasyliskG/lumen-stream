package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// words brings a text to the form in which words are compared: lower case, no
// punctuation, no apostrophes. The stop word rules of the moderation service
// compare in the same way, and besides forgive some disguises that speech does
// not have.
func words(text string) []string {
	text = strings.Map(func(r rune) rune {
		if strings.ContainsRune("'’‘ʼ`´′\u0301", r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// find returns the index of the first word of the phrase in the text, or -1.
func find(text, phrase []string) int {
	return findBy(text, phrase, func(a, b string) bool { return a == b })
}

// findNear forgives one wrong, missing or extra letter in a word of five letters
// or more: a model writes unknown words by ear.
func findNear(text, phrase []string) int {
	return findBy(text, phrase, func(heard, want string) bool {
		if utf8.RuneCountInString(want) < 5 {
			return heard == want
		}
		return compare(strings.Split(want, ""), strings.Split(heard, "")).errors() <= 1
	})
}

func findBy(text, phrase []string, same func(heard, want string) bool) int {
	for i := 0; i+len(phrase) <= len(text); i++ {
		match := true
		for j, w := range phrase {
			match = match && same(text[i+j], w)
		}
		if match {
			return i
		}
	}
	return -1
}

// edits counts what turns the reference into the hypothesis.
type edits struct{ substituted, deleted, inserted, words int }

func (e *edits) add(other edits) {
	e.substituted += other.substituted
	e.deleted += other.deleted
	e.inserted += other.inserted
	e.words += other.words
}

func (e edits) errors() int { return e.substituted + e.deleted + e.inserted }

func (e edits) rate() float64 { return float64(e.errors()) / float64(max(e.words, 1)) }

// compare finds the fewest edits between two lists of words or letters (Levenshtein).
func compare(reference, hypothesis []string) edits {
	previous := make([]edits, len(hypothesis)+1)
	for j := range previous {
		previous[j].inserted = j
	}
	for i, want := range reference {
		current := make([]edits, len(hypothesis)+1)
		current[0].deleted = i + 1
		for j, got := range hypothesis {
			best := previous[j]
			if want != got {
				best.substituted++
			}
			if e := previous[j+1]; e.errors()+1 < best.errors() {
				best = e
				best.deleted++
			}
			if e := current[j]; e.errors()+1 < best.errors() {
				best = e
				best.inserted++
			}
			current[j+1] = best
		}
		previous = current
	}
	result := previous[len(hypothesis)]
	result.words = len(reference)
	return result
}
