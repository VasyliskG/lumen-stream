package policy

import (
	"fmt"
	"unicode"
)

// One wrong letter is forgiven in long words only, because a model writes unknown
// words by ear, but a short word is one letter away from too many ordinary ones:
// "мразі" and "разі", "уроди" and "уряди". With these limits 1787 sentences of
// FLEURS give no false alarm, and with shorter words they do. The numbers are in
// experiments/moderation.
const (
	minNearStop  = 6
	minNearHeard = 5
)

// ordinaryWords are one letter away from stop words of the same length that are used
// in practice, so they never count as a wrong letter.
var ordinaryWords = map[string]bool{
	"курень": true, "ідіоми": true, "виробок": true, "виробки": true, "брехли": true,
}

// SpeechMatch is a stop word in recognized speech. First and Last are the indexes
// of its words.
type SpeechMatch struct {
	Match
	First, Last int
	// IsExact is false when a word differs from the rule by one letter.
	IsExact bool
}

// spokenWord is a word in the form for comparison together with its source: a
// recognized word such as "онлайн-казино" has two.
type spokenWord struct {
	word
	letters []rune
	source  int
}

// MatchSpeech returns the stop words among the recognized words, each rule once.
// Limits of links and characters mean nothing in speech.
func (p Policy) MatchSpeech(heard []string) []SpeechMatch {
	var all []spokenWord
	for i, text := range heard {
		for _, w := range words(text) {
			all = append(all, spokenWord{w, w.letters(), i})
		}
	}
	var matches []SpeechMatch
	for _, stop := range p.matcher.spoken {
		if m, ok := stop.find(all); ok {
			matches = append(matches, m)
		}
	}
	return matches
}

// spokenStop is a stop word prepared for the comparison with speech.
type spokenStop struct {
	stopWord
	letters [][]rune
}

func newSpokenStop(stop stopWord) spokenStop {
	s := spokenStop{stopWord: stop}
	for _, w := range stop.words {
		s.letters = append(s.letters, w.letters())
	}
	return s
}

// find returns the first exact match or, without one, the first near match.
func (s spokenStop) find(all []spokenWord) (SpeechMatch, bool) {
	var near SpeechMatch
	found := false
	for i := 0; i+len(s.words) <= len(all); i++ {
		isExact, ok := s.standsIn(all[i:])
		if !ok || found && !isExact {
			continue
		}
		explanation := "contains the stop word %q"
		if !isExact {
			explanation = "sounds like the stop word %q"
		}
		near = SpeechMatch{
			Match:   Match{s.rule, fmt.Sprintf(explanation, s.rule.Value)},
			First:   all[i].source,
			Last:    all[i+len(s.words)-1].source,
			IsExact: isExact,
		}
		found = true
		if isExact {
			break
		}
	}
	return near, found
}

func (s spokenStop) standsIn(all []spokenWord) (isExact, ok bool) {
	isExact = true
	for i, stop := range s.words {
		if all[i].imitates(stop) {
			continue
		}
		if !isNear(all[i].letters, s.letters[i]) {
			return false, false
		}
		isExact = false
	}
	return isExact, true
}

func (w word) letters() []rune {
	var all []rune
	for _, run := range w {
		for range run.count {
			all = append(all, run.letter)
		}
	}
	return all
}

// isNear reports whether one wrong, missing or extra letter makes heard of stop.
func isNear(heard, stop []rune) bool {
	if len(stop) < minNearStop || len(heard) < minNearHeard || ordinaryWords[string(heard)] {
		return false
	}
	start := 0
	for start < min(len(heard), len(stop)) && heard[start] == stop[start] {
		start++
	}
	end := 0
	for end < min(len(heard), len(stop))-start && heard[len(heard)-1-end] == stop[len(stop)-1-end] {
		end++
	}
	heard, stop = heard[start:len(heard)-end], stop[start:len(stop)-end]
	if len(heard) > 1 || len(stop) > 1 {
		return false
	}
	// Another number is not a wrong letter.
	for _, r := range append(append([]rune{}, heard...), stop...) {
		if unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
