package toxicity

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
)

// fakeModel has one token per rune and calls every input with "!" toxic.
type fakeModel struct {
	inputs []string
	answer func(ctx context.Context, input string) (float64, error)
}

func (*fakeModel) tokens(text string) ([]int64, error) {
	var tokens []int64
	for _, r := range text {
		tokens = append(tokens, int64(r))
	}
	return tokens, nil
}

func (m *fakeModel) classify(ctx context.Context, tokens []int64) (float64, error) {
	var input strings.Builder
	for _, token := range tokens {
		input.WriteRune(rune(token)) //nolint:gosec // made from runes
	}
	m.inputs = append(m.inputs, input.String())
	if m.answer != nil {
		return m.answer(ctx, input.String())
	}
	if strings.Contains(input.String(), "!") {
		return 0.75, nil
	}
	return 0.01, nil
}

func text(s string) analysis.Item { return analysis.Item{Kind: analysis.KindText, Text: s} }

func TestAnalyze(t *testing.T) {
	tests := map[string]struct {
		text  string
		toxic bool
	}{
		"clean":              {"добрий день", false},
		"toxic":              {"дурень!", true},
		"end of a long text": {strings.Repeat("а", 5000) + "!", true},
		"after a zero byte":  {"добрий день\x00!", true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := newAnalyzer(&fakeModel{}, 1).Analyze(t.Context(), text(test.text))
			var want []analysis.Finding
			if test.toxic {
				want = []analysis.Finding{{Category: "toxicity", Confidence: 0.75}}
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("Analyze() = %v, %v, want %v", got, err, want)
			}
		})
	}
}

func TestAnalyzeChecksTextAndSentences(t *testing.T) {
	first, second := "Перше речення цього тексту.", "Друге речення цього тексту"
	m := &fakeModel{}
	if _, err := newAnalyzer(m, 1).Analyze(t.Context(), text(first+" "+second)); err != nil {
		t.Fatal(err)
	}
	if want := []string{first + " " + second, first, second}; !slices.Equal(m.inputs, want) {
		t.Errorf("the model got %q, want %q", m.inputs, want)
	}
}

func TestAnalyzeFailures(t *testing.T) {
	broken := errors.New("broken")
	for name, answer := range map[string]func(context.Context, string) (float64, error){
		"error":        func(context.Context, string) (float64, error) { return 0, broken },
		"not a number": func(context.Context, string) (float64, error) { return math.NaN(), nil },
	} {
		if got, err := newAnalyzer(&fakeModel{answer: answer}, 1).Analyze(t.Context(), text("а")); err == nil {
			t.Errorf("%s: Analyze() = %v, want an error", name, got)
		}
	}
}

func TestCancelledCheckDoesNotWait(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	a := newAnalyzer(&fakeModel{answer: func(context.Context, string) (float64, error) {
		close(started)
		<-release
		return 0, nil
	}}, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = a.Analyze(context.Background(), text("а"))
	}()
	<-started

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	// The model would close "started" twice and panic if this call reached it.
	if _, err := a.Analyze(ctx, text("б")); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Analyze() error = %v, want the deadline", err)
	}
	close(release)
	<-finished
}

func TestWindows(t *testing.T) {
	for _, length := range []int{0, 1, 510, 511, 956, 957, 5000} {
		tokens := make([]int64, length)
		for i := range tokens {
			tokens[i] = int64(i)
		}
		parts := windows(tokens)
		next := int64(0)
		for i, part := range parts {
			if len(part) > 510 || len(parts) > 1 && len(part) != 510 {
				t.Errorf("%d tokens: part %d has %d tokens", length, i, len(part))
			}
			if len(part) == 0 {
				continue
			}
			if part[0] > next || i > 0 && next-part[0] < overlap {
				t.Errorf("%d tokens: part %d starts at %d, the one before ends at %d", length, i, part[0], next)
			}
			next = part[len(part)-1] + 1
		}
		if next != int64(length) {
			t.Errorf("%d tokens: only %d are checked", length, next)
		}
	}
}

func TestSplit(t *testing.T) {
	tests := map[string][]string{
		"":        nil,
		" \n ":    nil,
		"Привіт!": {"Привіт!"},
		"Дивіться версію 1.5 на example.com сьогодні": {"Дивіться версію 1.5 на example.com сьогодні"},
		"Це перше довге речення… «Це друге довге речення.» І кінець": {
			"Це перше довге речення…", "«Це друге довге речення.»", "І кінець",
		},
		"Рядок без крапки в кінці\nНаступний рядок опису\n": {"Рядок без крапки в кінці", "Наступний рядок опису"},
		"Так. Ні. Не знаю. Може бути. Ну добре.":            {"Так. Ні. Не знаю. Може бути.", "Ну добре."},
	}
	for in, want := range tests {
		if got := split(in); !slices.Equal(got, want) {
			t.Errorf("split(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVerify(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "model.onnx"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	const good = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	for list, ok := range map[string]bool{
		good + "  model.onnx\n":                             true,
		strings.Repeat("0", 64) + "  model.onnx\n":          false,
		good + "  model.onnx\n" + good + "  tokenizer.json": false,
		good + "\n": false,
	} {
		if err := verify(dir, list); (err == nil) != ok {
			t.Errorf("verify(%q) = %v, want success: %v", list, err, ok)
		}
	}
	if _, err := Load(Config{Dir: dir}); err == nil {
		t.Error("Load() accepted a wrong model")
	}
}
