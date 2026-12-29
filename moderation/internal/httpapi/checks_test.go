package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/testenv"
)

// The first bytes are enough to recognise the type.
var (
	pngImage  = []byte("\x89PNG\r\n\x1a\nimage")
	jpegImage = []byte("\xff\xd8\xff\xe0image")
	webpImage = []byte("RIFF\x00\x00\x00\x00WEBPVP8 image")
)

func textItem(text string) object  { return object{"kind": "text", "label": "title", "text": text} }
func imageItem(data []byte) object { return object{"kind": "image", "label": "frame", "data": data} }

func content(items ...object) object { return object{"items": items} }

// analyzer is a stand-in for a model.
type analyzer struct {
	kind    analysis.Kind
	analyze func(ctx context.Context, item analysis.Item) ([]analysis.Finding, error)
}

func (analyzer) Name() string             { return "test-model" }
func (a analyzer) Kinds() []analysis.Kind { return []analysis.Kind{a.kind} }
func (a analyzer) Analyze(ctx context.Context, item analysis.Item) ([]analysis.Finding, error) {
	return a.analyze(ctx, item)
}

func count(t *testing.T, pool *pgxpool.Pool, table string) (n int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCheckText(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeConfigure)
	other := app.caller(t, 1000, client.ScopeCheck)
	rule := func(kind, value, action string, isEnabled bool) ruleBody {
		t.Helper()
		var created ruleBody
		c.want(http.StatusCreated, "POST", "/v1/rules",
			object{"kind": kind, "value": value, "action": action, "isEnabled": isEnabled}, &created)
		return created
	}
	stop := rule("stop_word", "привіт", "reject", true)
	links := rule("max_links", "0", "review", true)
	rule("max_length", "3", "reject", false)

	var allowed checkBody
	body := content(textItem("Добрий день"))
	body["reference"] = "video:1"
	c.wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks", body, &allowed)
	if allowed.Verdict != "allow" || allowed.Findings == nil || len(allowed.Findings) != 0 || allowed.Decision != nil ||
		allowed.Reference == nil || *allowed.Reference != "video:1" || allowed.CreatedAt.IsZero() {
		t.Errorf("clean text: %+v", allowed)
	}

	var review checkBody
	c.wantWithKey(http.StatusCreated, "2", "POST", "/v1/checks", content(textItem("example.com")), &review)
	if review.Verdict != "review" || review.Reference != nil {
		t.Errorf("text with a link: %+v", review)
	}

	// The strictest result wins, positions start from 0.
	var rejected checkBody
	c.wantWithKey(http.StatusCreated, "3", "POST", "/v1/checks",
		content(textItem("Опис"), textItem("https://example.com"), textItem("ПPИВІІТ")), &rejected)
	want := []findingBody{
		{1, "rules", "max_links", 1, "1 links, the limit is 0", &links.ID, nil},
		{2, "rules", "stop_word", 1, `contains the stop word "привіт"`, &stop.ID, nil},
	}
	if rejected.Verdict != "reject" || !reflect.DeepEqual(rejected.Findings, want) {
		t.Errorf("two broken rules: %+v, want reject and %+v", rejected, want)
	}

	// The rules of one client do not touch another one.
	var foreign checkBody
	other.wantWithKey(http.StatusCreated, "3", "POST", "/v1/checks", content(textItem("привіт")), &foreign)
	if foreign.Verdict != "allow" {
		t.Errorf("another client: %+v, want allow", foreign)
	}

	path := "/v1/checks/" + rejected.ID.String()
	var got checkBody
	c.want(http.StatusOK, "GET", path, nil, &got)
	if !reflect.DeepEqual(got, rejected) {
		t.Errorf("GET = %+v, want %+v", got, rejected)
	}
	other.want(http.StatusNotFound, "GET", path, nil, nil)
	c.want(http.StatusNotFound, "GET", "/v1/checks/7", nil, nil)

	// Findings outlive their rule.
	c.want(http.StatusNoContent, "DELETE", "/v1/rules/"+stop.ID.String(), nil, nil)
	c.want(http.StatusOK, "GET", path, nil, &got)
	if len(got.Findings) != 2 || got.Findings[1].RuleID != nil {
		t.Errorf("after deleting the rule: %+v", got.Findings)
	}
}

func TestIdempotency(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeConfigure)
	other := app.caller(t, 1000, client.ScopeCheck)

	var first, again, foreign checkBody
	c.wantWithKey(http.StatusCreated, "key", "POST", "/v1/checks", content(textItem("спам")), &first)
	c.want(http.StatusCreated, "POST", "/v1/rules",
		object{"kind": "stop_word", "value": "спам", "action": "reject", "isEnabled": true}, nil)
	c.wantWithKey(http.StatusOK, "key", "POST", "/v1/checks", content(textItem("спам"), imageItem(pngImage)), &again)
	if !reflect.DeepEqual(first, again) {
		t.Errorf("repeated request = %+v, want %+v", again, first)
	}
	if keys := app.images(t, c.clientID); len(keys) != 0 {
		t.Errorf("a repeated request stored %v", keys)
	}
	other.wantWithKey(http.StatusCreated, "key", "POST", "/v1/checks", content(textItem("спам")), &foreign)
	if foreign.ID == first.ID {
		t.Error("two clients share an idempotency key")
	}

	c.wantField("Idempotency-Key", "POST", "/v1/checks", content(textItem("спам")))
	var got errorBody
	c.wantWithKey(http.StatusBadRequest, strings.Repeat("k", 201), "POST", "/v1/checks", content(textItem("спам")), &got)
	if got.Fields["Idempotency-Key"] == "" {
		t.Errorf("long key: fields = %v", got.Fields)
	}
}

func TestParallelChecks(t *testing.T) {
	// All requests pass the first lookup before any of them is stored. The
	// dispatcher runs one analysis per processor, so more would never meet.
	parallel := min(6, runtime.GOMAXPROCS(0))
	var ready sync.WaitGroup
	ready.Add(parallel)
	app := newTestAppWith(t, testenv.Redis(t), false, analyzer{analysis.KindImage,
		func(context.Context, analysis.Item) ([]analysis.Finding, error) {
			ready.Done()
			ready.Wait()
			return nil, nil
		}})
	c := app.caller(t, 1000, client.ScopeCheck)

	var mu sync.Mutex
	statuses, ids := map[int]int{}, map[uuid.UUID]bool{}
	var wg sync.WaitGroup
	for range parallel {
		wg.Go(func() {
			status, body := c.send("same", content(imageItem(pngImage)))
			mu.Lock()
			defer mu.Unlock()
			statuses[status]++
			ids[body.ID] = true
		})
	}
	wg.Wait()
	if statuses[http.StatusCreated] != 1 || statuses[http.StatusOK] != parallel-1 || len(ids) != 1 {
		t.Errorf("statuses = %v, checks = %v, want one 201 and the same check for all", statuses, ids)
	}
	if n := count(t, app.pool, "checks"); n != 1 {
		t.Errorf("%d checks are stored, want 1", n)
	}
	if keys := app.images(t, c.clientID); len(keys) != 1 {
		t.Errorf("stored images = %v, want one", keys)
	}
}

// send posts a check without stopping the test, so goroutines can use it.
func (c *caller) send(key string, body any) (int, checkBody) {
	c.t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		c.t.Error(err)
	}
	req, err := http.NewRequest("POST", c.url+"/v1/checks", bytes.NewReader(payload))
	if err != nil {
		c.t.Error(err)
		return 0, checkBody{}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Idempotency-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Error(err)
		return 0, checkBody{}
	}
	defer func() { _ = resp.Body.Close() }()
	var got checkBody
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		c.t.Error(err)
	}
	return resp.StatusCode, got
}

func TestCheckImages(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeReview)

	var got checkBody
	c.wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks",
		content(textItem("Назва"), imageItem(pngImage), imageItem(jpegImage), imageItem(webpImage)), &got)
	if got.Verdict != "review" || len(got.Findings) != 3 {
		t.Fatalf("images without an analyzer: %+v, want review and three findings", got)
	}
	if f := got.Findings[0]; f.ItemPosition != 1 || f.Category != "unchecked" || f.Confidence != 0 || f.RuleID != nil {
		t.Errorf("finding = %+v", f)
	}

	var page checkPageBody
	c.want(http.StatusOK, "GET", "/v1/checks", nil, &page)
	items := page.Items[0].Items
	if len(items) != 4 || items[0].Text == nil || *items[0].Text != "Назва" || items[0].ImageURL != nil ||
		items[1].Text != nil || items[1].Label != "frame" || items[1].Kind != "image" || items[3].Position != 3 {
		t.Fatalf("items = %+v", items)
	}
	for i, want := range []struct {
		data        []byte
		contentType string
	}{{pngImage, "image/png"}, {jpegImage, "image/jpeg"}, {webpImage, "image/webp"}} {
		link := *items[i+1].ImageURL
		resp, err := http.Get(link)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || !bytes.Equal(data, want.data) || resp.Header.Get("Content-Type") != want.contentType {
			t.Errorf("image %d: %d, %q, %q, %v", i, resp.StatusCode, resp.Header.Get("Content-Type"), data, err)
		}
		unsigned, _, _ := strings.Cut(link, "?")
		if resp, err = http.Get(unsigned); err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("image without a signature: %d, want 403", resp.StatusCode)
		}
	}
}

func TestSkipImages(t *testing.T) {
	app := newTestAppWith(t, testenv.Redis(t), true)
	c := app.caller(t, 1000, client.ScopeCheck)
	var got checkBody
	c.wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks", content(imageItem(pngImage)), &got)
	if got.Verdict != "allow" || len(got.Findings) != 0 {
		t.Errorf("skipped image: %+v, want allow", got)
	}
	if !strings.Contains(app.log.String(), "images pass without a check") {
		t.Error("the log has no warning")
	}
}

func TestAnalyzers(t *testing.T) {
	model := analyzer{analysis.KindImage, func(ctx context.Context, item analysis.Item) ([]analysis.Finding, error) {
		switch item.Label {
		case "broken":
			return nil, errors.New("model is not loaded")
		case "slow":
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return []analysis.Finding{{Category: "violence", Confidence: 0.6, Explanation: "a fight"}}, nil
	}}
	app := newTestAppWith(t, testenv.Redis(t), false, model)
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeConfigure)

	var got checkBody
	c.wantWithKey(http.StatusCreated, "default", "POST", "/v1/checks", content(imageItem(pngImage)), &got)
	want := []findingBody{{0, "test-model", "violence", 0.6, "a fight", nil, nil}}
	if got.Verdict != "review" || !reflect.DeepEqual(got.Findings, want) {
		t.Errorf("default thresholds: %+v, want review and %+v", got, want)
	}
	c.want(http.StatusOK, "PUT", "/v1/thresholds", []thresholdBody{{"violence", 0.1, 0.6}}, nil)
	c.wantWithKey(http.StatusCreated, "own", "POST", "/v1/checks", content(imageItem(pngImage)), &got)
	if got.Verdict != "reject" {
		t.Errorf("own thresholds: %s, want reject", got.Verdict)
	}

	// A failure is not stored, so the request can be repeated.
	for _, label := range []string{"broken", "slow"} {
		item := imageItem(pngImage)
		item["label"] = label
		c.wantWithKey(http.StatusServiceUnavailable, label, "POST", "/v1/checks", content(item), nil)
		c.wantWithKey(http.StatusCreated, label, "POST", "/v1/checks", content(imageItem(pngImage)), nil)
	}
	if keys := app.images(t, c.clientID); len(keys) != 4 {
		t.Errorf("stored images = %v, want only those of the four checks", keys)
	}
	if !strings.Contains(app.log.String(), "model is not loaded") {
		t.Error("the log does not tell why the analysis failed")
	}
}

func TestUnreadableImageWaitsForModerator(t *testing.T) {
	model := analyzer{analysis.KindImage, func(context.Context, analysis.Item) ([]analysis.Finding, error) {
		return nil, fmt.Errorf("%w: cut off", analysis.ErrUnreadable)
	}}
	app := newTestAppWith(t, testenv.Redis(t), true, model) // skipping has no effect with a model
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeConfigure)
	// Even thresholds that let everything pass do not help.
	c.want(http.StatusOK, "PUT", "/v1/thresholds", []thresholdBody{{"unchecked", 1, 1}}, nil)
	var got checkBody
	c.wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks", content(textItem("Назва"), imageItem(pngImage)), &got)
	want := []findingBody{{1, "test-model", "unchecked", 0, "the content cannot be read: cut off", nil, nil}}
	if got.Verdict != "review" || !reflect.DeepEqual(got.Findings, want) {
		t.Errorf("broken image: %+v, want review and %+v", got, want)
	}
}

func TestCheckValidation(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeCheck)
	both := textItem("a")
	both["data"] = pngImage
	many := make([]object, 21)
	for i := range many {
		many[i] = textItem("a")
	}
	longLabel := textItem("a")
	longLabel["label"] = strings.Repeat("l", 51)
	badReference := content(textItem("a"))
	badReference["reference"] = "a\x00"
	for field, body := range map[string]object{
		"items":         content(),
		"items.0.text":  content(textItem("")),
		"items.1.text":  content(textItem("a"), textItem(strings.Repeat("ї", 20001))),
		"items.2.text":  content(textItem("a"), textItem("a"), textItem("a\x00b")),
		"items.0.data":  content(imageItem([]byte("GIF89a"))),
		"items.1.data":  content(textItem("a"), imageItem(append(bytes.Clone(pngImage), make([]byte, 2_000_000)...))),
		"items.2.data":  content(textItem("a"), textItem("a"), both),
		"items.0.kind":  content(object{"kind": "sound"}),
		"items.0.label": content(longLabel),
		"items.3.data":  content(textItem("a"), textItem("a"), textItem("a"), audioItem([]byte("ID3 not a WAV"))),
		"reference":     badReference,
	} {
		var got errorBody
		c.wantWithKey(http.StatusBadRequest, "k", "POST", "/v1/checks", body, &got)
		if got.Fields[field] == "" {
			t.Errorf("fields = %v, want %q", got.Fields, field)
		}
	}
	var got errorBody
	c.wantWithKey(http.StatusBadRequest, "k", "POST", "/v1/checks", content(many...), &got)
	if got.Fields["items"] == "" {
		t.Errorf("21 items: fields = %v", got.Fields)
	}
	c.wantWithKey(http.StatusBadRequest, "k", "POST", "/v1/checks", `{"items":[{"kind":"image","data":"%%%"}]}`, nil)
	for _, body := range []string{`{"items":{}}`, `{"items":"a"}`, `{"items":[{"kind":"text","text":"a","extra":1}]}`} {
		c.wantWithKey(http.StatusBadRequest, "k", "POST", "/v1/checks", body, nil)
	}
	c.wantField("items", "POST", "/v1/checks", `{"items":null}`)
	// Only the first items are read, so the answer stays small.
	got = errorBody{}
	c.wantWithKey(http.StatusBadRequest, "k", "POST", "/v1/checks",
		`{"items":[`+strings.Repeat("{},", 1_000_000)+`{}]}`, &got)
	if got.Fields["items"] == "" || len(got.Fields) > 100 {
		t.Errorf("a million items: %d fields, want items and few others", len(got.Fields))
	}
	if n := count(t, app.pool, "checks"); n != 0 {
		t.Errorf("%d checks are stored, want none", n)
	}
}

func TestCheckSize(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeConfigure)

	// The largest check that the contract allows.
	image := append(bytes.Clone(pngImage), make([]byte, 2_000_000-len(pngImage))...)
	items := make([]object, 20)
	for i := range items {
		items[i] = imageItem(image)
		items[i]["label"] = strings.Repeat("ї", 50)
	}
	c.wantWithKey(http.StatusCreated, "large", "POST", "/v1/checks", content(items...), nil)

	huge := `{"reference":"` + strings.Repeat("a", maxCheckBytes) + `"}`
	if status, _ := c.send("huge", json.RawMessage(huge)); status != http.StatusRequestEntityTooLarge {
		t.Errorf("a body over the limit: %d, want 413", status)
	}
	// The other operations keep a small limit.
	c.want(http.StatusRequestEntityTooLarge, "POST", "/v1/rules", `{"value":"`+strings.Repeat("a", maxBodyBytes)+`"}`, nil)
}

func TestQueue(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeReview, client.ScopeConfigure)
	other := app.caller(t, 1000, client.ScopeReview)
	c.want(http.StatusCreated, "POST", "/v1/rules",
		object{"kind": "stop_word", "value": "спам", "action": "review", "isEnabled": true}, nil)
	c.want(http.StatusCreated, "POST", "/v1/rules",
		object{"kind": "max_links", "value": "0", "action": "review", "isEnabled": true}, nil)

	ids := map[string]string{}
	for i, text := range []string{"спам", "добре", "a.com", "спам b.com", "спам"} {
		var created checkBody
		c.wantWithKey(http.StatusCreated, fmt.Sprint(i), "POST", "/v1/checks", content(textItem(text)), &created)
		ids[created.ID.String()] = fmt.Sprint(i)
	}
	// read follows the cursors and returns the checks as a string of numbers.
	read := func(c *caller, query string) string {
		t.Helper()
		var order, cursor string
		for range 10 {
			var page checkPageBody
			c.want(http.StatusOK, "GET", "/v1/checks?limit=2&cursor="+cursor+query, nil, &page)
			if page.Items == nil {
				t.Error("items = null, want an array")
			}
			for _, item := range page.Items {
				order += ids[item.ID.String()]
			}
			if page.NextCursor == nil {
				return order
			}
			cursor = *page.NextCursor
		}
		t.Fatal("the list does not end")
		return ""
	}
	for query, want := range map[string]string{
		"": "43210", "&state=all": "43210", "&state=awaiting_decision": "0234",
		"&category=max_links": "32", "&state=awaiting_decision&category=stop_word": "034", "&category=nothing": "",
	} {
		if got := read(c, query); got != want {
			t.Errorf("checks with %q = %q, want %q", query, got, want)
		}
	}

	// A client asks for the checks it knows with one request.
	byNumber := map[string]string{}
	for id, number := range ids {
		byNumber[number] = id
	}
	chosen := "&id=" + byNumber["1"] + "&id=" + byNumber["3"] + "&id=" + byNumber["4"] + "&id=" + uuid.NewString()
	for query, want := range map[string]string{
		chosen: "431", chosen + "&state=awaiting_decision": "34", chosen + "&category=max_links": "3",
		"&id=" + uuid.NewString(): "",
	} {
		if got := read(c, query); got != want {
			t.Errorf("checks with %q = %q, want %q", query, got, want)
		}
	}
	if got := read(other, chosen); got != "" {
		t.Errorf("another client sees %q by ID", got)
	}
	c.wantField("id", "GET", "/v1/checks?id=7", nil)
	c.wantField("id", "GET", "/v1/checks?"+strings.Repeat("id="+uuid.NewString()+"&", 101), nil)

	if got := read(other, ""); got != "" {
		t.Errorf("another client sees %q", got)
	}
	c.wantField("state", "GET", "/v1/checks?state=new", nil)
	c.wantField("limit", "GET", "/v1/checks?limit=101", nil)
	c.wantField("cursor", "GET", "/v1/checks?cursor=abc", nil)
	c.wantField("category", "GET", "/v1/checks?category=%00", nil)
}

func TestDecision(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeCheck, client.ScopeReview)
	other := app.caller(t, 1000, client.ScopeReview)
	var allowed, review checkBody
	c.wantWithKey(http.StatusCreated, "1", "POST", "/v1/checks", content(textItem("добре")), &allowed)
	c.wantWithKey(http.StatusCreated, "2", "POST", "/v1/checks", content(imageItem(pngImage)), &review)
	path := "/v1/checks/" + review.ID.String() + "/decision"
	decision := object{"outcome": "reject", "reason": "Насильство\nу кадрі", "moderatorRef": "user:7"}

	other.want(http.StatusNotFound, "PUT", path, decision, nil)
	c.want(http.StatusNotFound, "PUT", "/v1/checks/"+uuid.NewString()+"/decision", decision, nil)
	c.want(http.StatusConflict, "PUT", "/v1/checks/"+allowed.ID.String()+"/decision", decision, nil)
	c.wantField("outcome", "PUT", path, object{"outcome": "review", "reason": "a", "moderatorRef": "b"})
	c.wantField("reason", "PUT", path, object{"outcome": "allow", "reason": " ", "moderatorRef": "b"})
	c.wantField("moderatorRef", "PUT", path, object{"outcome": "allow", "reason": "a"})

	var decided, again, got checkBody
	c.want(http.StatusOK, "PUT", path, decision, &decided)
	if decided.Verdict != "review" || decided.Decision == nil || decided.Decision.Outcome != "reject" ||
		decided.Decision.Reason != "Насильство\nу кадрі" || decided.Decision.ModeratorRef != "user:7" {
		t.Errorf("decided check = %+v", decided)
	}
	c.want(http.StatusOK, "PUT", path, decision, &again)
	decision["outcome"] = "allow"
	c.want(http.StatusConflict, "PUT", path, decision, nil)
	c.wantWithKey(http.StatusOK, "2", "POST", "/v1/checks", content(imageItem(pngImage)), &got)
	if !reflect.DeepEqual(decided, again) || !reflect.DeepEqual(decided, got) {
		t.Errorf("repeated decision = %+v, read = %+v, want %+v", again, got, decided)
	}
	var page checkPageBody
	c.want(http.StatusOK, "GET", "/v1/checks?state=awaiting_decision", nil, &page)
	if len(page.Items) != 0 {
		t.Errorf("queue = %+v, want it empty", page.Items)
	}
}

// A stop word is found in any case and with imitated letters, so another way to
// write it is the same rule.
func TestSameStopWord(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeConfigure)
	other := app.caller(t, 1000, client.ScopeConfigure)
	const path = "/v1/rules"
	input := func(value string, isEnabled bool) object {
		return object{"kind": "stop_word", "value": value, "action": "review", "isEnabled": isEnabled}
	}
	var word, phrase ruleBody
	c.want(http.StatusCreated, "POST", path, input("казино", true), &word)
	for _, same := range []string{"КАЗИНО", "«Казино»", "кaзинo", "ка\u0301зино"} { // the third one has Latin a and o
		c.want(http.StatusConflict, "POST", path, input(same, true), nil)
	}
	other.want(http.StatusCreated, "POST", path, input("КАЗИНО", true), nil)
	c.want(http.StatusCreated, "POST", path, input("казинно", true), nil) // needs both letters
	c.want(http.StatusCreated, "POST", path, input("онлайн казино", true), &phrase)
	c.want(http.StatusConflict, "POST", path, input("Онлайн-Казино", true), nil)
	c.want(http.StatusConflict, "PUT", path+"/"+phrase.ID.String(), input("КАЗИНО", true), nil)
	c.want(http.StatusOK, "PUT", path+"/"+word.ID.String(), input("Казино", true), nil)
	c.want(http.StatusNotFound, "PUT", path+"/"+uuid.NewString(), input("нове", true), nil)

	// The older version let such copies in. They must not block other changes.
	var copyID uuid.UUID
	if err := app.pool.QueryRow(context.Background(), `INSERT INTO rules (client_id, kind, value, action)
		VALUES ($1, 'stop_word', 'КАЗИНО', 'review') RETURNING id`, c.clientID).Scan(&copyID); err != nil {
		t.Fatal(err)
	}
	c.want(http.StatusOK, "PUT", path+"/"+copyID.String(), input("КАЗИНО", false), nil)
	c.want(http.StatusOK, "PUT", path+"/"+phrase.ID.String(), input("покер", true), nil)
	c.want(http.StatusConflict, "PUT", path+"/"+phrase.ID.String(), input("казинО", true), nil)
	c.want(http.StatusNoContent, "DELETE", path+"/"+copyID.String(), nil, nil)
}

func TestParallelSameStopWord(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeConfigure)
	service := policy.NewService(app.pool)
	errs := make(chan error, 4)
	for _, value := range []string{"казино", "КАЗИНО", "Казино", "казинО"} {
		go func() {
			_, err := service.CreateRule(context.Background(), c.clientID,
				policy.RuleInput{Kind: policy.KindStopWord, Value: value, Action: policy.VerdictReview, IsEnabled: true})
			errs <- err
		}()
	}
	created := 0
	for range 4 {
		if err := <-errs; err == nil {
			created++
		} else if !errors.Is(err, policy.ErrRuleExists) {
			t.Error(err)
		}
	}
	if created != 1 {
		t.Errorf("%d rules are created, want 1", created)
	}
}

func TestRules(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeConfigure)
	other := app.caller(t, 1000, client.ScopeConfigure)
	const path = "/v1/rules"
	input := func(kind, value string) object {
		return object{"kind": kind, "value": value, "action": "review", "isEnabled": true}
	}

	var word, limit, updated ruleBody
	c.want(http.StatusCreated, "POST", path, input("stop_word", " Спам "), &word)
	c.want(http.StatusCreated, "POST", path, input("max_links", "05"), &limit)
	if word.Value != "Спам" || word.Kind != "stop_word" || word.Action != "review" || !word.IsEnabled || limit.Value != "5" {
		t.Errorf("created rules = %+v, %+v", word, limit)
	}
	c.want(http.StatusConflict, "POST", path, input("max_links", "5"), nil)
	c.want(http.StatusConflict, "PUT", path+"/"+word.ID.String(), input("max_links", "5"), nil)
	c.want(http.StatusOK, "PUT", path+"/"+word.ID.String(),
		object{"kind": "stop_word", "value": "реклама", "action": "reject", "isEnabled": false}, &updated)
	if updated.ID != word.ID || updated.Value != "реклама" || updated.Action != "reject" || updated.IsEnabled {
		t.Errorf("updated rule = %+v", updated)
	}
	var list []ruleBody
	c.want(http.StatusOK, "GET", path, nil, &list)
	if !reflect.DeepEqual(list, []ruleBody{updated, limit}) {
		t.Errorf("rules = %+v", list)
	}

	other.want(http.StatusOK, "GET", path, nil, &list)
	if list == nil || len(list) != 0 {
		t.Errorf("another client sees %+v, want []", list)
	}
	other.want(http.StatusNotFound, "PUT", path+"/"+word.ID.String(), input("stop_word", "a"), nil)
	other.want(http.StatusNotFound, "DELETE", path+"/"+word.ID.String(), nil, nil)

	for _, bad := range []object{
		input("stop_word", ""), input("stop_word", "!!!"), input("stop_word", strings.Repeat("a", 201)),
		input("max_links", "-1"), input("max_links", "many"), input("max_length", "0"), input("max_length", "20001"),
	} {
		c.wantField("value", "POST", path, bad)
	}
	c.wantField("kind", "POST", path, input("regexp", "a"))
	c.wantField("action", "POST", path, object{"kind": "stop_word", "value": "a", "action": "allow", "isEnabled": true})
	c.wantField("isEnabled", "POST", path, object{"kind": "stop_word", "value": "a", "action": "review"})

	c.want(http.StatusNoContent, "DELETE", path+"/"+word.ID.String(), nil, nil)
	c.want(http.StatusNotFound, "DELETE", path+"/"+word.ID.String(), nil, nil)

	if _, err := app.pool.Exec(context.Background(), `INSERT INTO rules (client_id, kind, value, action)
		SELECT $1, 'stop_word', n::text, 'review' FROM generate_series(1, 999) n`, c.clientID); err != nil {
		t.Fatal(err)
	}
	c.want(http.StatusConflict, "POST", path, input("stop_word", "one too many"), nil)
}
