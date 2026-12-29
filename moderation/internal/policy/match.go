package policy

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// lookalikes maps Latin letters to the Cyrillic ones they imitate. Text and stop
// words are both converted, so words in the Latin alphabet still match.
var lookalikes = map[rune]rune{
	'a': 'а', 'b': 'в', 'c': 'с', 'e': 'е', 'h': 'н', 'i': 'і', 'k': 'к', 'm': 'м',
	'o': 'о', 'p': 'р', 't': 'т', 'x': 'х', 'y': 'у', 'ï': 'ї', 'ë': 'ё',
}

// ownMarks are the Cyrillic letters whose mark makes another letter. All other
// accents are decoration.
const ownMarks = "йїё"

// letterRun is a letter that stands count times in a row.
type letterRun struct {
	letter rune
	count  int
}

type word []letterRun

// key is the word without repeated letters.
func (w word) key() string {
	var b strings.Builder
	for _, run := range w {
		b.WriteRune(run.letter)
	}
	return b.String()
}

// imitates reports whether w is the stop word, possibly with letters repeated
// more times. Digits must be the same, otherwise 100 would match 10.
func (w word) imitates(stop word) bool {
	if len(w) != len(stop) {
		return false
	}
	for i, run := range w {
		if run.letter != stop[i].letter || run.count < stop[i].count {
			return false
		}
		if unicode.IsDigit(run.letter) && run.count != stop[i].count {
			return false
		}
	}
	return true
}

// plainForm is the text as the matcher sees it. Two stop words with the same form
// find the same texts.
func plainForm(text string) string {
	var b strings.Builder
	for i, w := range words(text) {
		if i > 0 {
			b.WriteByte(' ')
		}
		for _, run := range w {
			for range run.count {
				b.WriteRune(run.letter)
			}
		}
	}
	return b.String()
}

// words splits a text into words in the form in which they are compared.
func words(text string) []word {
	// Invisible characters go first: they would keep a letter and its accent apart.
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
	text = strings.ToLower(norm.NFKC.String(text))

	var all []word
	var current word
	for _, r := range plainLetters(text) {
		switch {
		case strings.ContainsRune("'’‘ʼ`´′", r):
			// An apostrophe is typed in many ways.
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if n := len(current); n > 0 && current[n-1].letter == r {
				current[n-1].count++
			} else {
				current = append(current, letterRun{r, 1})
			}
		case current != nil:
			all = append(all, current)
			current = nil
		}
	}
	if current != nil {
		all = append(all, current)
	}
	return all
}

// plainLetters removes accents and replaces the lookalikes. The accents go
// first, because a Latin letter with an accent imitates a Cyrillic one too.
func plainLetters(text string) string {
	var b strings.Builder
	for _, r := range text {
		if letter, ok := lookalikes[r]; ok {
			b.WriteRune(letter)
			continue
		}
		if r < utf8.RuneSelf || strings.ContainsRune(ownMarks, r) {
			b.WriteRune(r)
			continue
		}
		for _, part := range norm.NFD.String(string(r)) {
			if letter, ok := lookalikes[part]; ok {
				part = letter
			}
			if !unicode.IsMark(part) {
				b.WriteRune(part)
			}
		}
	}
	return b.String()
}

// linkPattern finds addresses with a scheme or www, short links like bit.ly/abc
// and names in popular top-level domains.
var linkPattern = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|www\.)[^\s,;<>"'()|]+` +
	`|[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}/[^\s,;<>"'()|]+` +
	`|[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*\.` +
	`(?:(?:com|net|org|info|biz|ua|ru|io|me|tv|gg|cc|xyz|shop|site|online|top)\b|укр(?:$|\P{L}))`)

type stopWord struct {
	rule  Rule
	words []word
}

// matcher finds the rules that a text breaks.
type matcher struct {
	// stopWords are grouped by the key of the first word.
	stopWords map[string][]stopWord
	// spoken are the same stop words for the comparison with speech.
	spoken []spokenStop
	limits []limit
}

type limit struct {
	rule Rule
	max  int
}

// newMatcher prepares the enabled rules.
func newMatcher(rules []Rule) (matcher, error) {
	m := matcher{stopWords: map[string][]stopWord{}}
	for _, rule := range rules {
		if !rule.IsEnabled {
			continue
		}
		if rule.Kind == KindStopWord {
			stop := stopWord{rule, words(rule.Value)}
			if len(stop.words) == 0 {
				return matcher{}, fmt.Errorf("rule %s has no words", rule.ID)
			}
			key := stop.words[0].key()
			m.stopWords[key] = append(m.stopWords[key], stop)
			m.spoken = append(m.spoken, newSpokenStop(stop))
			continue
		}
		most, err := strconv.Atoi(rule.Value)
		if err != nil {
			return matcher{}, fmt.Errorf("rule %s: %w", rule.ID, err)
		}
		m.limits = append(m.limits, limit{rule, most})
	}
	return m, nil
}

// Match is a rule that a text breaks.
type Match struct {
	Rule        Rule
	Explanation string
}

func (m matcher) match(text string) []Match {
	var matches []Match
	for _, l := range m.limits {
		count, what := utf8.RuneCountInString(text), "characters"
		if l.rule.Kind == KindMaxLinks {
			count, what = len(linkPattern.FindAllStringIndex(text, -1)), "links"
		}
		if count > l.max {
			matches = append(matches, Match{l.rule, fmt.Sprintf("%d %s, the limit is %d", count, what, l.max)})
		}
	}
	if len(m.stopWords) == 0 {
		return matches
	}
	found := map[string]bool{} // one word may stand in the text many times
	all := words(text)
	for i, w := range all {
		for _, stop := range m.stopWords[w.key()] {
			if id := stop.rule.ID.String(); !found[id] && startsWith(all[i:], stop.words) {
				found[id] = true
				matches = append(matches, Match{stop.rule, fmt.Sprintf("contains the stop word %q", stop.rule.Value)})
			}
		}
	}
	return matches
}

func startsWith(text, phrase []word) bool {
	if len(text) < len(phrase) {
		return false
	}
	for i, stop := range phrase {
		if !text[i].imitates(stop) {
			return false
		}
	}
	return true
}
