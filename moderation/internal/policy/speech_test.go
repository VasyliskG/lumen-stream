package policy

import (
	"strings"
	"testing"
)

func TestStopWordsInSpeech(t *testing.T) {
	const none, near, exact = "none", "near", "exact"
	for _, test := range []struct{ stop, speech, want string }{
		{"казино", "Заходь у наше казино.", exact},
		{"казино", "Заходь у наше казіно.", near},
		{"казино", "Заходь у наше казин.", near},
		{"казино", "Заходь у наше кказзино.", exact},
		{"казино", "Заходь у наше казинно й далі", exact},
		{"казино", "Заходь у наше казіну.", none},
		{"казино", "це онлайн-казіно", near},
		{"казино", "казіно, тобто казино", exact},
		{"мразі", "у крайньому разі", none},
		{"мразі", "ці мразі", exact},
		{"мразі", "ці мрасі", none}, // too short for a wrong letter
		{"дурень", "козацький курень", none},
		{"дурень", "цей дурінь", near},
		{"ідіоти", "сталі ідіоми мови", none},
		{"ставки на спорт", "найкращі ставкі на спорт", near},
		{"ставки на спорт", "найкращі ставки на порт", none},
		{"ставки на спорт", "ставки спорт", none},
		{"100000", "100001 гривня", none},
		{"100000", "100000 гривень", exact},
	} {
		got := newTestPolicy(t, RuleInput{Kind: KindStopWord, Value: test.stop}).MatchSpeech(strings.Fields(test.speech))
		found := none
		if len(got) == 1 {
			found = near
			if got[0].IsExact {
				found = exact
			}
		}
		if len(got) > 1 || found != test.want {
			t.Errorf("%q in the speech %q: %+v, want %s", test.stop, test.speech, got, test.want)
		}
	}
}

func TestSpeechMatchPlace(t *testing.T) {
	p := newTestPolicy(t, RuleInput{Kind: KindStopWord, Value: "ставки на спорт"},
		RuleInput{Kind: KindMaxLength, Value: "1"}, RuleInput{Kind: KindMaxLinks, Value: "0"})
	// The limits are for written texts.
	got := p.MatchSpeech([]string{"дивіться", "a.com:", "онлайн-ставки", "на", "спорт!", "тут"})
	if len(got) != 1 || got[0].First != 2 || got[0].Last != 4 || got[0].Explanation != `contains the stop word "ставки на спорт"` {
		t.Errorf("MatchSpeech() = %+v, want one match in the words 2-4", got)
	}
}

func TestTextsStayExact(t *testing.T) {
	p := newTestPolicy(t, RuleInput{Kind: KindStopWord, Value: "казино"})
	if got := p.Match("Заходь у наше казіно"); len(got) != 0 {
		t.Errorf("Match() = %+v, want no soft comparison for texts", got)
	}
}
