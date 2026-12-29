package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestExamplesAreComplete(t *testing.T) {
	all, err := examples()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	kinds, violations := map[string]int{}, map[[2]bool]int{}
	for _, e := range all {
		if seen[e.id] || e.kind != kindComments && seen[e.text] {
			t.Errorf("%s is there twice", e.id)
		}
		seen[e.id], seen[e.text] = true, true
		kinds[e.kind]++
		if e.violation {
			violations[[2]bool{e.kind == kindComments, e.tuning}]++
		}
	}
	if kinds[kindComments] != 400 || len(kinds) != 7 {
		t.Errorf("kinds = %v", kinds)
	}
	if len(violations) != 4 {
		t.Errorf("a half has no violations: %v", violations)
	}
}

func TestConfirmedLabelWins(t *testing.T) {
	row := map[string]string{"id": "quote-02", "kind": "quote", "text": "а", "proposed": "violation"}
	e, err := newHard(row)
	if err != nil || !e.violation || e.confirmed || e.tuning {
		t.Fatalf("proposed: %+v, %v", e, err)
	}
	row["confirmed"] = "ok"
	if e, err = newHard(row); err != nil || e.violation || !e.confirmed {
		t.Fatalf("confirmed: %+v, %v", e, err)
	}
	row["confirmed"] = "yes"
	if _, err = newHard(row); err == nil {
		t.Fatal("an unknown label is accepted")
	}
}

func sampleOf(tp, fn, fp, tn int) []judged {
	var items []judged
	add := func(n int, violation bool, verdict string) {
		for range n {
			items = append(items, judged{example{violation: violation}, answer{verdict: verdict}})
		}
	}
	add(tp, true, reject)
	add(fn, true, allow)
	add(fp, false, review)
	add(tn, false, allow)
	return items
}

func TestMetrics(t *testing.T) {
	// The numbers of text2 int8 from 0.5 in experiments/onnx/README.md.
	items := sampleOf(57, 22, 27, 294)
	c := count(items)
	if math.Abs(c.f1()-0.699) > 0.001 || c.reviewed != 27 || c.rejectedClean != 0 || c.falseAlarms != 27 {
		t.Errorf("counts = %+v, F1 = %.4f", c, c.f1())
	}
	low, high := wilson(57, 84)
	if math.Abs(low-0.57) > 0.005 || math.Abs(high-0.77) > 0.005 {
		t.Errorf("interval of the precision = %.3f-%.3f", low, high)
	}
	low, high = bootstrapF1(items)
	again, _ := bootstrapF1(items)
	if low >= c.f1() || high <= c.f1() || low != again {
		t.Errorf("interval of F1 = %.3f-%.3f, again from %.3f", low, high, again)
	}
}

func TestPercentile(t *testing.T) {
	values := make([]float64, 100)
	for i := range values {
		values[i] = float64(i + 1)
	}
	if percentile(values, 50) != 50 || percentile(values, 99) != 99 || percentile(values[:1], 1) != 1 {
		t.Error("wrong rank")
	}
}

func TestJudge(t *testing.T) {
	actions := map[string]string{"a": review, "b": reject}
	for _, test := range []struct {
		answer answer
		want   string
	}{
		{answer{confidence: 0.49}, allow},
		{answer{confidence: 0.5}, review},
		{answer{confidence: 0.9}, reject},
		{answer{confidence: 0.2, rules: []string{"a"}}, review},
		{answer{confidence: 0.95, rules: []string{"a"}}, reject},
		{answer{rules: []string{"a", "b"}}, reject},
	} {
		if got := judge(test.answer, actions, 0.5, 0.9); got != test.want {
			t.Errorf("%+v: %s, want %s", test.answer, got, test.want)
		}
	}
}

func TestChoose(t *testing.T) {
	item := func(violation bool, confidence float64) judged {
		return judged{example{violation: violation}, answer{confidence: confidence}}
	}
	items := []judged{item(true, 0.6), item(true, 0.97), item(false, 0.93), item(false, 0.35), item(false, 0)}
	reviewAt, rejectAt, err := choose(items, nil)
	if err != nil || reviewAt != 0.4 || rejectAt != 0.95 {
		t.Errorf("review from %v, reject from %v, %v", reviewAt, rejectAt, err)
	}
	items = append(items, item(false, 1))
	if _, rejectAt, _ = choose(items, nil); rejectAt != never {
		t.Errorf("reject from %v, a good text is hidden", rejectAt)
	}
}

func TestAnswersSurviveTheFile(t *testing.T) {
	id := "x"
	a := newAnswer("quote-01", review, []finding{
		{Category: "toxicity", Confidence: 0.25},
		{Category: "stop_word", Confidence: 1, RuleID: &id, Explanation: `contains the stop word "ставки на спорт"`},
		{Category: "max_links", Confidence: 1, RuleID: &id, Explanation: "3 links, the limit is 2"},
	})
	name := filepath.Join(t.TempDir(), "a.csv")
	if err := writeAnswers(name, []answer{a}); err != nil {
		t.Fatal(err)
	}
	got, err := readAnswers(name)
	if err != nil {
		t.Fatal(err)
	}
	want := answer{"quote-01", review, 0.25, []string{"ставки на спорт", "max_links"}}
	if !reflect.DeepEqual(got["quote-01"], want) {
		t.Errorf("got %+v, want %+v", got["quote-01"], want)
	}
}

func TestClient(t *testing.T) {
	var calls []string
	status := http.StatusCreated
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("no key")
		}
		switch {
		case r.URL.Path == "/v1/checks":
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"verdict": allow})
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[{"id":"old"}]`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer server.Close()
	c := newClient(server.URL+"/", "secret")

	if err := c.configure(context.Background(), variants[0], []rule{{Value: "а"}}); err != nil {
		t.Fatal(err)
	}
	want := "GET /v1/rules, DELETE /v1/rules/old, POST /v1/rules, PUT /v1/thresholds"
	if got := strings.Join(calls, ", "); got != want {
		t.Errorf("calls: %s", got)
	}
	if verdict, _, err := c.check(context.Background(), "1", nil); err != nil || verdict != allow {
		t.Errorf("verdict %q, %v", verdict, err)
	}
	status = http.StatusOK // the service returns an earlier result
	if _, _, err := c.check(context.Background(), "1", nil); err == nil {
		t.Error("an old result is taken for a new one")
	}
}

func TestMeasure(t *testing.T) {
	times, total, err := measure(20, 4, func(int) error { time.Sleep(time.Millisecond); return nil })
	if err != nil || len(times) != 20 || times[0] < 1 || total < 5*time.Millisecond {
		t.Errorf("%v, %v, %v", times, total, err)
	}
	if _, _, err := measure(3, 2, func(int) error { return context.Canceled }); err == nil {
		t.Error("a failure is lost")
	}
}

func TestDescriptionHasTheAskedLength(t *testing.T) {
	text := description(3, descriptionRunes)
	if n := len([]rune(text)); n < descriptionRunes-1 || n > descriptionRunes || text == description(4, descriptionRunes) {
		t.Errorf("%d characters", n)
	}
}

func TestNewHeard(t *testing.T) {
	word := func(isExact bool) finding {
		f := finding{Category: "stop_word", Confidence: 1}
		f.Speech = &struct {
			IsExact *bool `json:"isExact"`
		}{&isExact}
		return f
	}
	for _, tc := range []struct {
		findings []finding
		word     string
		toxicity float64
	}{
		{nil, "", 0},
		{[]finding{word(false)}, "near", 0},
		{[]finding{word(true), word(false)}, "exact", 0},
		{[]finding{word(false), word(true)}, "exact", 0},
		{[]finding{{Category: "toxicity", Confidence: 0.4}, {Category: "toxicity", Confidence: 0.7}}, "", 0.7},
	} {
		if h := newHeard("set", "file", "review", tc.findings); h.word != tc.word || h.toxicity != tc.toxicity {
			t.Errorf("newHeard(%+v) = %+v", tc.findings, h)
		}
	}
}

func TestExcerptIsAtMostAMinute(t *testing.T) {
	file := slices.Concat([]byte("RIFF\x00\x00\x00\x00WAVEfmt "), make([]byte, 20), []byte("LIST\x04\x00\x00\x00note"),
		[]byte("data\x00\x00\x00\x00"), make([]byte, minuteSize+100))
	name := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(name, file, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := excerpt(name)
	if err != nil || len(got) != 44+minuteSize || string(got[36:40]) != "data" {
		t.Errorf("excerpt() = %d bytes, %v", len(got), err)
	}
}
