package subtitle

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits of one line on the screen. Longer ones cannot be read in time.
const (
	maxRowChars = 42
	maxRows     = 2
	maxLineMs   = 6000
)

const (
	// minLineMs keeps a short word on the screen long enough to read it.
	minLineMs = 1000
	// pauseMs always ends a line, softPauseMs is only a good place to break a long one.
	pauseMs     = 600
	softPauseMs = 250
	// sentenceChars is the shortest line that ends with its sentence. Otherwise "So."
	// would get a line of its own.
	sentenceChars = 20
	// minWords is the shortest speech that gets subtitles. In music without words the
	// model hears a single "Yeah." or "A" now and then.
	minWords = 3
	// overlapMs is how much of the sound two neighbour excerpts share.
	overlapMs = 2000
	// sameWordMs is how far apart two excerpts can place the same word.
	sameWordMs = 400
)

const unknown = "<unk>"

// Word is a recognized word. The times count from the start of its excerpt.
type Word struct {
	Text    string `json:"text"`
	StartMs int32  `json:"startMs"`
	EndMs   int32  `json:"endMs"`
}

// Excerpt is what was recognized in a part of the sound: phrases of words.
type Excerpt struct {
	StartMs int32
	Phrases [][]Word
}

// newLines turns the excerpts, which stand in the order of time, into lines.
func newLines(excerpts []Excerpt) []Line {
	words := merge(excerpts)
	if len(words) < minWords {
		return nil
	}
	return spread(split(words))
}

// merge puts the words of all excerpts on the time of the video. The words of an
// overlap are in both excerpts, and the one that stands on a border is often cut
// there. So the text changes over at a word that both have, near the middle.
func merge(excerpts []Excerpt) []Word {
	var all []Word
	for _, e := range excerpts {
		var next []Word
		for _, phrase := range e.Phrases {
			for _, w := range phrase {
				if w.Text = known(w.Text); w.Text != "" {
					next = append(next, Word{w.Text, w.StartMs + e.StartMs, w.EndMs + e.StartMs})
				}
			}
		}
		middle := e.StartMs + overlapMs/2
		keep, skip, best := -1, 0, int32(overlapMs)
		for i := len(all) - 1; i >= 0 && all[i].EndMs > e.StartMs; i-- {
			for j, w := range next {
				if w.StartMs > e.StartMs+overlapMs {
					break
				}
				fromMiddle := distance(w.StartMs, middle)
				if fromMiddle < best && distance(all[i].StartMs, w.StartMs) <= sameWordMs && normal(all[i].Text) == normal(w.Text) {
					keep, skip, best = i+1, j+1, fromMiddle
				}
			}
		}
		if keep < 0 {
			keep, skip = len(all), 0
			// One of the excerpts can miss a word that the other one has heard.
			isShared := len(all) > 0 && all[len(all)-1].EndMs > e.StartMs &&
				len(next) > 0 && next[0].StartMs < e.StartMs+overlapMs
			isBefore := func(w Word) bool { return w.StartMs/2+w.EndMs/2 < middle }
			for isShared && keep > 0 && !isBefore(all[keep-1]) {
				keep--
			}
			for isShared && skip < len(next) && isBefore(next[skip]) {
				skip++
			}
		}
		all = append(all[:keep], next[skip:]...)
	}
	return all
}

// known removes the mark that the model puts instead of an unknown letter, and the
// signs that are left alone without it.
func known(word string) string {
	rest := strings.ReplaceAll(word, unknown, "")
	if rest != word && normal(rest) == "" {
		return ""
	}
	return strings.Join(strings.Fields(rest), " ")
}

func distance(a, b int32) int32 { return max(a-b, b-a) }

// normal leaves only what two recognitions of a word have in common.
func normal(word string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, word)
}

// split groups the words into lines that fit the limits.
func split(words []Word) []Line {
	var lines []Line
	var current []Word
	flush := func(n int) {
		if n > 0 {
			lines = append(lines, Line{StartMs: current[0].StartMs, EndMs: current[n-1].EndMs, Text: join(current[:n])})
			current = slices.Clone(current[n:])
		}
	}
	for _, w := range slices.Concat(cutAll(words)...) {
		if n := len(current); n > 0 {
			last := current[n-1]
			if w.StartMs-last.EndMs >= pauseMs ||
				endsWith(last.Text, ".!?…") && utf8.RuneCountInString(join(current)) >= sentenceChars {
				flush(n)
			}
		}
		// The rest of a broken line can still be too long together with the new word.
		for len(current) > 0 && !fits(append(slices.Clone(current), w)) {
			flush(breakPoint(current, w))
		}
		current = append(current, w)
	}
	flush(len(current))
	return lines
}

func fits(words []Word) bool {
	return words[len(words)-1].EndMs-words[0].StartMs <= maxLineMs && len(rows(join(words))) <= maxRows
}

// breakPoint returns how many words stay in a line that has no place for the next
// word. The best place is after a comma or a pause, unless the line gets too short.
func breakPoint(words []Word, next Word) int {
	for n := len(words); n > len(words)/3 && n > 0; n-- {
		following := next
		if n < len(words) {
			following = words[n]
		}
		if endsWith(words[n-1].Text, ".!?…,;:") || following.StartMs-words[n-1].EndMs >= softPauseMs {
			return n
		}
	}
	return len(words)
}

func endsWith(word, marks string) bool {
	last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(word, `"'»”)`))
	return strings.ContainsRune(marks, last)
}

func join(words []Word) string {
	texts := make([]string, 0, len(words))
	for _, w := range words {
		texts = append(texts, w.Text)
	}
	return strings.Join(texts, " ")
}

// cutAll breaks the words that are longer than a row and shortens the endless ones:
// the model can stretch a word over a long noise.
func cutAll(words []Word) [][]Word {
	all := make([][]Word, 0, len(words))
	for _, w := range words {
		w.EndMs = min(max(w.EndMs, w.StartMs+1), w.StartMs+maxLineMs)
		parts := slices.Collect(slices.Chunk([]rune(w.Text), maxRowChars))
		count := int32(len(parts)) //nolint:gosec // a minute of speech has few letters
		length := (w.EndMs - w.StartMs) / count
		cut := make([]Word, 0, count)
		for i, part := range parts {
			start := w.StartMs + int32(i)*length //nolint:gosec // less than count
			cut = append(cut, Word{string(part), start, start + length})
		}
		all = append(all, cut)
	}
	return all
}

// spread gives every line its own start and enough time where the next line allows it.
func spread(lines []Line) []Line {
	for i := range lines {
		if i > 0 {
			lines[i].StartMs = max(lines[i].StartMs, lines[i-1].StartMs+1)
			lines[i-1].EndMs = min(lines[i-1].EndMs, lines[i].StartMs)
		}
		lines[i].EndMs = max(lines[i].EndMs, lines[i].StartMs+minLineMs)
	}
	return lines
}

// rows breaks a text into rows of maxRowChars. Two rows get a similar length, because
// it is easier to read.
func rows(text string) []string {
	var greedy []string
	words := strings.Fields(text)
	for _, word := range words {
		if n := len(greedy); n > 0 && utf8.RuneCountInString(greedy[n-1])+1+utf8.RuneCountInString(word) <= maxRowChars {
			greedy[n-1] += " " + word
		} else {
			greedy = append(greedy, word)
		}
	}
	if len(greedy) != 2 {
		return greedy
	}
	best := greedy
	difference := func(rows []string) int {
		d := utf8.RuneCountInString(rows[0]) - utf8.RuneCountInString(rows[1])
		return max(d, -d)
	}
	for i := 1; i < len(words); i++ {
		candidate := []string{strings.Join(words[:i], " "), strings.Join(words[i:], " ")}
		isShort := utf8.RuneCountInString(candidate[0]) <= maxRowChars && utf8.RuneCountInString(candidate[1]) <= maxRowChars
		if isShort && cmp.Less(difference(candidate), difference(best)) {
			best = candidate
		}
	}
	return best
}
