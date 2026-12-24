package policy

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func newTestPolicy(t *testing.T, rules ...RuleInput) Policy {
	t.Helper()
	var all []Rule
	for _, in := range rules {
		in.IsEnabled, in.Action = true, VerdictReject
		in, err := cleanRule(in)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, Rule{RuleInput: in, ID: uuid.New()})
	}
	p, err := New(nil, all)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStopWords(t *testing.T) {
	tests := []struct {
		stop, text string
		want       bool
	}{
		{"привіт", "Ну, привіт!", true},
		{"привіт", "ПРИВІТ", true},
		{"привіт", "прррривіііт", true},
		{"привіт", "пpивiт", true}, // Latin p and i
		{"ПРИВІТ", "ПPИBIT", true}, // Latin P, B, I and T
		{"пpивіт", "привіт", true}, // Latin p in the rule
		{"привіт", "при\u200bвіт", true},
		{"привіт", "при\u00adвіт", true},
		{"привіт", "п\u0336ривіт", true},
		{"казино", "к\u00e1зин\u00f3", true}, // Latin a and o with accents, one character each
		{"казино", "ка\u0301зино", true},
		{"привіт", "пр\u045dвіт", true}, // Cyrillic и with a grave accent
		{"мій", "мии", false},
		{"привіт", "привітання", false},
		{"привіт", "неприві т", false},
		{"їжак", "ïжак", true},        // Latin i with two dots
		{"йога", "и\u0306ога", true},  // й as two characters
		{"п'ять", "п’ять", true},      // another apostrophe
		{"манна", "манна каша", true}, // the word itself has a double letter
		{"манна", "маннна", true},
		{"манна", "мана", false},
		{"spam", "SPAAAM", true},
		{"ｓｐａｍ", "spam", true},
		{"казино", "онлайн-казино", true},
		{"швидкі гроші", "Швидкі,  грошіі тут", true},
		{"швидкі гроші", "швидкі та гроші", false},
		{"швидкі гроші", "швидкі", false},
		{"10", "100", false},
		{"18+", "лише 18", true},
	}
	for _, test := range tests {
		got := newTestPolicy(t, RuleInput{Kind: KindStopWord, Value: test.stop}).Match(test.text)
		if (len(got) == 1) != test.want {
			t.Errorf("stop word %q in %q: %v, want a match: %v", test.stop, test.text, got, test.want)
		}
	}
	twice := newTestPolicy(t, RuleInput{Kind: KindStopWord, Value: "спам"}).Match("спам спам")
	if len(twice) != 1 {
		t.Errorf("a repeated word gives %d matches, want 1", len(twice))
	}
}

func TestLinks(t *testing.T) {
	tests := map[string]int{
		"без посилань, т.д./і 1.5/2":                           0,
		"https://a.example/x.html?y=b.com та http://b.example": 2,
		"https://a.example,https://b.example":                  2,
		"WWW.example.com, bit.ly/abc":                          2,
		"site.com.ua приклад.укр":                              2,
		"tg://resolve?domain=x":                                1,
	}
	for text, links := range tests {
		for limit, want := range map[string]bool{"0": links > 0, "1": links > 1, "2": links > 2} {
			got := newTestPolicy(t, RuleInput{Kind: KindMaxLinks, Value: limit}).Match(text)
			if (len(got) == 1) != want {
				t.Errorf("%q with the limit %s: %v, want %d links", text, limit, got, links)
			}
		}
	}
}

func TestMaxLength(t *testing.T) {
	p := newTestPolicy(t, RuleInput{Kind: KindMaxLength, Value: "5"})
	if got := p.Match("слово"); len(got) != 0 {
		t.Errorf("five letters: %v, want no matches", got)
	}
	if got := p.Match(strings.Repeat("ї", 6)); len(got) != 1 {
		t.Errorf("six letters: %v, want one match", got)
	}
}

func TestDisabledRule(t *testing.T) {
	p, err := New(nil, []Rule{{RuleInput: RuleInput{Kind: KindStopWord, Value: "спам", Action: VerdictReject}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Match("спам"); len(got) != 0 {
		t.Errorf("Match() = %v, want nothing", got)
	}
}

func TestJudge(t *testing.T) {
	p, err := New([]Threshold{{"spam", 0.2, 0.3}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		category   string
		confidence float32
		want       Verdict
	}{
		{"spam", 0.19, VerdictAllow}, {"spam", 0.2, VerdictReview}, {"spam", 0.3, VerdictReject},
		{"toxicity", 0.49, VerdictAllow}, {"toxicity", 0.5, VerdictReview},
		{"toxicity", 0.89, VerdictReview}, {"toxicity", 0.9, VerdictReject},
	}
	for _, test := range tests {
		if got := p.Judge(test.category, test.confidence); got != test.want {
			t.Errorf("Judge(%s, %v) = %s, want %s", test.category, test.confidence, got, test.want)
		}
	}
	if Stricter(VerdictReview, VerdictReject) != VerdictReject || Stricter(VerdictReview, VerdictAllow) != VerdictReview {
		t.Error("Stricter() must return the stricter verdict")
	}
}
