package httpapi

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/check"
	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
	"github.com/VasyliskG/lumen-stream/moderation/internal/testenv"
)

// sound is a WAV file with the given number of seconds.
func sound(seconds int) []byte {
	size := uint32(seconds * 32000) // #nosec G115 -- small numbers of the tests
	wav := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data")
	wav = binary.LittleEndian.AppendUint32(wav, size)
	return append(wav, make([]byte, size)...)
}

func audioItem(data []byte) object {
	return object{"kind": "audio", "label": "speech", "data": data}
}

// listener is a stand-in for the speech model.
type listener func(ctx context.Context) (analysis.Transcript, error)

func (listener) Name() string { return "test-speech" }
func (l listener) Transcribe(ctx context.Context, _ []byte) (analysis.Transcript, error) {
	return l(ctx)
}

// said gives every word half a second.
func said(utterances ...string) analysis.Transcript {
	var transcript analysis.Transcript
	at := time.Second
	for _, text := range utterances {
		var u analysis.Utterance
		for word := range strings.FieldsSeq(text) {
			u = append(u, analysis.Word{Text: word, Start: at, End: at + 500*time.Millisecond})
			at += 500 * time.Millisecond
		}
		transcript = append(transcript, u)
	}
	return transcript
}

func newSpeechApp(t *testing.T, listen listener, analyzers ...analysis.Analyzer) *testApp {
	t.Helper()
	return newTestAppFrom(t, testenv.Redis(t), check.Deps{
		Dispatcher: analysis.NewDispatcher(time.Second, analyzers...).WithSpeech(listen),
	})
}

// Sound never rejects content, whatever says so: a rule, a threshold or both.
func TestSoundGivesAtMostReview(t *testing.T) {
	model := analyzer{analysis.KindText, func(_ context.Context, item analysis.Item) ([]analysis.Finding, error) {
		if strings.Contains(item.Text, "ненавиджу") {
			return []analysis.Finding{{Category: "toxicity", Confidence: 1}}, nil
		}
		return nil, nil
	}}
	app := newSpeechApp(t, func(context.Context) (analysis.Transcript, error) {
		return said("Добрий день усім", "заходь у наше казино", "ненавиджу вас"), nil
	}, model)
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeReview, client.ScopeConfigure)

	var got checkBody
	c.wantWithKey(http.StatusCreated, "model", "POST", "/v1/checks", content(audioItem(sound(8))), &got)
	want := []findingBody{{0, "test-model", "toxicity", 1, "", nil, &speechBody{"ненавиджу вас", 4500, 5500, nil}}}
	if got.Verdict != "review" || !reflect.DeepEqual(got.Findings, want) {
		t.Errorf("the threshold for reject is exceeded: %+v, want review and %+v", got, want)
	}

	var rule ruleBody
	c.want(http.StatusCreated, "POST", "/v1/rules",
		object{"kind": "stop_word", "value": "казино", "action": "reject", "isEnabled": true}, &rule)
	c.want(http.StatusCreated, "POST", "/v1/rules",
		object{"kind": "max_length", "value": "1", "action": "reject", "isEnabled": true}, nil)
	exact := true
	want = append([]findingBody{{0, "rules", "stop_word", 1, `contains the stop word "казино"`, &rule.ID,
		&speechBody{"день усім заходь у наше казино ненавиджу вас", 4000, 4500, &exact}}}, want...)
	c.wantWithKey(http.StatusCreated, "rule", "POST", "/v1/checks", content(audioItem(sound(8))), &got)
	if got.Verdict != "review" || !reflect.DeepEqual(got.Findings, want) {
		t.Errorf("the rule says reject: %+v, want review and %+v", got, want)
	}

	// The ceiling is only for sound: a text next to it is still rejected.
	c.wantWithKey(http.StatusCreated, "text", "POST", "/v1/checks", content(textItem("казино"), audioItem(sound(8))), &got)
	if got.Verdict != "reject" {
		t.Errorf("a text with a stop word next to the sound: %s, want reject", got.Verdict)
	}

	// The sound is not stored, the recognized text is.
	if keys := app.images(t, c.clientID); len(keys) != 0 {
		t.Errorf("stored files = %v, want none", keys)
	}
	var page checkPageBody
	c.want(http.StatusOK, "GET", "/v1/checks?state=awaiting_decision&category=stop_word&limit=1", nil, &page)
	if len(page.Items) != 1 {
		t.Fatalf("queue = %+v", page)
	}
	item := page.Items[0].Items[0]
	if item.Kind != "audio" || item.ImageURL != nil || item.Text == nil ||
		*item.Text != "Добрий день усім\nзаходь у наше казино\nненавиджу вас" {
		t.Errorf("stored item = %+v", item)
	}
	if !reflect.DeepEqual(page.Items[0].Findings, want) {
		t.Errorf("stored findings = %+v, want %+v", page.Items[0].Findings, want)
	}
}

func TestSoftMatchInSound(t *testing.T) {
	app := newSpeechApp(t, func(context.Context) (analysis.Transcript, error) { return said("наше казіно"), nil })
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeConfigure)
	c.want(http.StatusCreated, "POST", "/v1/rules",
		object{"kind": "stop_word", "value": "казино", "action": "reject", "isEnabled": true}, nil)
	var got checkBody
	c.wantWithKey(http.StatusCreated, "sound", "POST", "/v1/checks", content(audioItem(sound(1))), &got)
	if got.Verdict != "review" || len(got.Findings) != 1 || got.Findings[0].Speech == nil ||
		*got.Findings[0].Speech.IsExact || got.Findings[0].Explanation != `sounds like the stop word "казино"` {
		t.Errorf("one wrong letter in speech: %+v", got)
	}
	c.wantWithKey(http.StatusCreated, "text", "POST", "/v1/checks", content(textItem("наше казіно")), &got)
	if got.Verdict != "allow" {
		t.Errorf("one wrong letter in a text: %+v, want allow", got)
	}
}

// The words come only on request, and a repeated request gets them without the model.
func TestTranscript(t *testing.T) {
	heard := 0
	app := newSpeechApp(t, func(context.Context) (analysis.Transcript, error) {
		heard++
		return said("Добрий день", "усім"), nil
	})
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeReview)
	plain := content(audioItem(sound(2)))
	asked := content(audioItem(sound(2)))
	asked["withTranscript"] = true

	var got checkBody
	c.wantWithKey(http.StatusCreated, "plain", "POST", "/v1/checks", plain, &got)
	if got.Transcript != nil {
		t.Errorf("transcript = %v, nobody has asked for it", *got.Transcript)
	}
	want := [][]wordBody{{{"Добрий", 1000, 1500}, {"день", 1500, 2000}}, {{"усім", 2000, 2500}}}
	for _, status := range []int{http.StatusCreated, http.StatusOK} {
		got = checkBody{}
		c.wantWithKey(status, "asked", "POST", "/v1/checks", asked, &got)
		if got.Transcript == nil || !reflect.DeepEqual(*got.Transcript, want) {
			t.Errorf("status %d: transcript = %v, want %v", status, got.Transcript, want)
		}
	}
	if heard != 2 {
		t.Errorf("the model has listened %d times, want 2", heard)
	}
}

func TestTranscriptWithoutWords(t *testing.T) {
	asked := content(audioItem(sound(1)))
	asked["withTranscript"] = true
	silent := newSpeechApp(t, func(context.Context) (analysis.Transcript, error) { return nil, nil })
	var got checkBody
	silent.caller(t, 1000, client.ScopeCheck).wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks", asked, &got)
	if got.Transcript == nil || len(*got.Transcript) != 0 {
		t.Errorf("silence: transcript = %v, want an empty one", got.Transcript)
	}
	deaf := newTestAppFrom(t, testenv.Redis(t), check.Deps{Dispatcher: analysis.NewDispatcher(time.Second), SkipAudio: true})
	got = checkBody{}
	deaf.caller(t, 1000, client.ScopeCheck).wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks", asked, &got)
	if got.Transcript != nil {
		t.Errorf("without a model: transcript = %v, want none", *got.Transcript)
	}
}

func TestSoundWithoutSpeech(t *testing.T) {
	app := newSpeechApp(t, func(context.Context) (analysis.Transcript, error) { return nil, nil })
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeReview)
	var got checkBody
	c.wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks", content(audioItem(sound(1))), &got)
	if got.Verdict != "allow" || len(got.Findings) != 0 {
		t.Errorf("silence: %+v, want allow", got)
	}
	var page checkPageBody
	c.want(http.StatusOK, "GET", "/v1/checks", nil, &page)
	if text := page.Items[0].Items[0].Text; text == nil || *text != "" {
		t.Errorf("text of silence = %v, want an empty one", text)
	}
}

func TestSoundWithoutModel(t *testing.T) {
	for _, test := range []struct {
		skip     bool
		verdict  string
		findings int
	}{{false, "review", 1}, {true, "allow", 0}} {
		app := newTestAppFrom(t, testenv.Redis(t), check.Deps{
			Dispatcher: analysis.NewDispatcher(time.Second), SkipAudio: test.skip,
		})
		c := app.caller(t, 1000, client.ScopeCheck, client.ScopeReview)
		var got checkBody
		c.wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks", content(audioItem(sound(1))), &got)
		if string(got.Verdict) != test.verdict || len(got.Findings) != test.findings {
			t.Errorf("skip %v: %+v, want %s", test.skip, got, test.verdict)
		}
		if test.skip != strings.Contains(app.log.String(), "sound passes without a check") {
			t.Errorf("skip %v: the log is %s", test.skip, app.log.String())
		}
		var page checkPageBody
		c.want(http.StatusOK, "GET", "/v1/checks", nil, &page)
		if text := page.Items[0].Items[0].Text; text != nil {
			t.Errorf("skip %v: text = %q, want null because nobody listened", test.skip, *text)
		}
	}
}

func TestSoundFailures(t *testing.T) {
	app := newSpeechApp(t, func(ctx context.Context) (analysis.Transcript, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	c := app.caller(t, 1000, client.ScopeCheck)
	c.wantWithKey(http.StatusServiceUnavailable, "slow", "POST", "/v1/checks", content(audioItem(sound(1))), nil)

	for name, listen := range map[string]listener{
		"error": func(context.Context) (analysis.Transcript, error) { return nil, errors.New("no memory") },
		"panic": func(context.Context) (analysis.Transcript, error) { panic("index out of range") },
	} {
		app := newSpeechApp(t, listen)
		c := app.caller(t, 1000, client.ScopeCheck)
		c.wantWithKey(http.StatusServiceUnavailable, name, "POST", "/v1/checks", content(audioItem(sound(1))), nil)
		if n := count(t, app.pool, "checks"); n != 0 {
			t.Errorf("%s: %d checks are stored, want none, so that the request can be repeated", name, n)
		}
	}
}

func TestSoundValidation(t *testing.T) {
	app := newSpeechApp(t, func(context.Context) (analysis.Transcript, error) { return nil, nil })
	c := app.caller(t, 1000, client.ScopeCheck)
	withText := audioItem(sound(1))
	withText["text"] = "a"
	for field, body := range map[string]object{
		"items":        content(audioItem(sound(1)), audioItem(sound(1))),
		"items.0.data": content(audioItem(sound(61))),
		"items.0.text": content(withText),
	} {
		var got errorBody
		c.wantWithKey(http.StatusBadRequest, "k", "POST", "/v1/checks", body, &got)
		if got.Fields[field] == "" {
			t.Errorf("fields = %v, want %q", got.Fields, field)
		}
	}
	c.wantWithKey(http.StatusCreated, "longest", "POST", "/v1/checks", content(audioItem(sound(60))), nil)
}
