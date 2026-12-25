package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
)

// fakeSettings is the part of fakeModeration that keeps rules and thresholds.
type fakeSettings struct {
	rules      []ruleBody
	thresholds []thresholdBody
	// When set, changes answer with this and are not stored.
	refusal *refusal
	// When set, runs before a change is stored.
	changing func()
}

type refusal struct {
	status int
	body   any
}

func (f *fakeModeration) handleSettings(t *testing.T, handle func(string, func(http.ResponseWriter, *http.Request))) {
	read := func(list func() any) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, _ *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()
			writeJSON(w, http.StatusOK, list())
		}
	}
	// apply returns the status and the body of the answer.
	change := func(in func() any, apply func(r *http.Request, in any) (int, any)) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) {
			body := in()
			if body != nil {
				if err := json.NewDecoder(r.Body).Decode(body); err != nil {
					t.Error(err)
				}
			}
			f.mu.Lock()
			refused, changing := f.refusal, f.changing
			f.mu.Unlock()
			if refused != nil {
				writeJSON(w, refused.status, refused.body)
				return
			}
			if changing != nil {
				changing()
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			status, answer := apply(r, body)
			if status == http.StatusNoContent {
				w.WriteHeader(status)
				return
			}
			writeJSON(w, status, answer)
		}
	}
	newRule := func() any { return &ruleBody{} }
	index := func(r *http.Request) int {
		return slices.IndexFunc(f.rules, func(rule ruleBody) bool { return rule.ID.String() == r.PathValue("id") })
	}

	handle("GET /v1/rules", read(func() any { return append([]ruleBody{}, f.rules...) }))
	handle("POST /v1/rules", change(newRule, func(_ *http.Request, in any) (int, any) {
		rule := *in.(*ruleBody)
		rule.ID, rule.CreatedAt = uuid.New(), time.Now()
		f.rules = append(f.rules, rule)
		return http.StatusCreated, rule
	}))
	handle("PUT /v1/rules/{id}", change(newRule, func(r *http.Request, in any) (int, any) {
		i := index(r)
		if i < 0 {
			return http.StatusNotFound, errorBody{Error: "rule not found"}
		}
		rule := *in.(*ruleBody)
		rule.ID, rule.CreatedAt = f.rules[i].ID, f.rules[i].CreatedAt
		f.rules[i] = rule
		return http.StatusOK, rule
	}))
	handle("DELETE /v1/rules/{id}", change(func() any { return nil }, func(r *http.Request, _ any) (int, any) {
		i := index(r)
		if i < 0 {
			return http.StatusNotFound, errorBody{Error: "rule not found"}
		}
		f.rules = slices.Delete(f.rules, i, i+1)
		return http.StatusNoContent, nil
	}))
	handle("GET /v1/thresholds", read(func() any { return append([]thresholdBody{}, f.thresholds...) }))
	handle("PUT /v1/thresholds", change(func() any { return &[]thresholdBody{} }, func(_ *http.Request, in any) (int, any) {
		f.thresholds = *in.(*[]thresholdBody)
		return http.StatusOK, f.thresholds
	}))
}

func (f *fakeModeration) settings(t *testing.T, app *testApp) *moderation.Settings {
	t.Helper()
	client, err := moderation.NewClient(f.url, "key")
	if err != nil {
		t.Fatal(err)
	}
	return moderation.NewSettings(app.pool, client, app.logger)
}

type auditEntry struct {
	Actor                    uuid.UUID
	Action, Target, TargetID string
	Before, After            string
}

// settingsAudit returns the entries about rules and thresholds, the oldest first.
func (a *testApp) settingsAudit(t *testing.T) []auditEntry {
	t.Helper()
	rows, err := a.pool.Query(t.Context(), `
		SELECT actor_id, action, target_type, target_id,
		       CASE WHEN target_type = 'moderation_rule' THEN details->'before'->>'value' ELSE details->>'before' END,
		       CASE WHEN target_type = 'moderation_rule' THEN details->'after'->>'value' ELSE details->>'after' END
		FROM audit_log WHERE target_type LIKE 'moderation_%' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	entries := []auditEntry{}
	for rows.Next() {
		var e auditEntry
		var before, after *string
		if err := rows.Scan(&e.Actor, &e.Action, &e.Target, &e.TargetID, &before, &after); err != nil {
			t.Fatal(err)
		}
		if before != nil {
			e.Before = *before
		}
		if after != nil {
			e.After = *after
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return entries
}

func stopWord(value string) object {
	return object{"kind": "stop_word", "value": value, "action": "reject", "isEnabled": true}
}

func (c *client) addRule(value string) ruleBody {
	c.t.Helper()
	var rule ruleBody
	c.want(http.StatusCreated, "POST", "/moderation/rules", stopWord(value), &rule)
	return rule
}

func TestModerationSettingsAccess(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	viewer := app.client(t)
	viewer.register(newEmail())
	moderator, _ := app.moderator(t)
	admin, _ := app.admin(t)
	rule := moderator.addRule("казино")
	app.moderation.set(func() { app.moderation.calls = nil })

	requests := func(who *client, id uuid.UUID, statuses [6]int) {
		t.Helper()
		who.want(statuses[0], "GET", "/moderation/rules", nil, nil)
		who.want(statuses[1], "POST", "/moderation/rules", stopWord("слово"), nil)
		who.want(statuses[2], "PUT", "/moderation/rules/"+id.String(), stopWord("інше"), nil)
		who.want(statuses[3], "DELETE", "/moderation/rules/"+id.String(), nil, nil)
		who.want(statuses[4], "GET", "/moderation/thresholds", nil, nil)
		who.want(statuses[5], "PUT", "/moderation/thresholds", []object{}, nil)
	}
	requests(app.client(t), rule.ID, [6]int{401, 401, 401, 401, 401, 401})
	requests(viewer, rule.ID, [6]int{403, 403, 403, 403, 403, 403})
	requests(owner, rule.ID, [6]int{403, 403, 403, 403, 403, 403})
	if calls := app.moderation.calls; len(calls) != 0 {
		t.Errorf("calls to the service = %v, want none", calls)
	}
	requests(moderator, rule.ID, [6]int{200, 201, 200, 204, 200, 200})
	requests(admin, moderator.addRule("казино").ID, [6]int{200, 201, 200, 204, 200, 200})
}

func TestModerationRules(t *testing.T) {
	app := newTestApp(t)
	moderator, user := app.moderator(t)
	var rules []ruleBody
	moderator.want(http.StatusOK, "GET", "/moderation/rules", nil, &rules)
	if rules == nil || len(rules) != 0 {
		t.Errorf("rules = %v, want an empty list", rules)
	}

	rule := moderator.addRule("казино")
	path := "/moderation/rules/" + rule.ID.String()
	var updated ruleBody
	for range 2 { // a repeated request changes nothing
		moderator.want(http.StatusOK, "PUT", path, stopWord("лотерея"), &updated)
	}
	if updated.ID != rule.ID || updated.Value != "лотерея" || updated.Kind != "stop_word" ||
		updated.Action != moderation.VerdictReject || !updated.IsEnabled {
		t.Errorf("rule = %+v", updated)
	}
	moderator.want(http.StatusOK, "GET", "/moderation/rules", nil, &rules)
	if len(rules) != 1 || rules[0].Value != "лотерея" {
		t.Errorf("rules = %+v", rules)
	}
	moderator.want(http.StatusNoContent, "DELETE", path, nil, nil)
	moderator.want(http.StatusNotFound, "DELETE", path, nil, nil)
	moderator.want(http.StatusNotFound, "PUT", path, stopWord("казино"), nil)
	moderator.want(http.StatusNotFound, "DELETE", "/moderation/rules/abc", nil, nil)

	id := rule.ID.String()
	want := []auditEntry{
		{user.ID, "moderation.rule.create", "moderation_rule", id, "", "казино"},
		{user.ID, "moderation.rule.update", "moderation_rule", id, "казино", "лотерея"},
		{user.ID, "moderation.rule.delete", "moderation_rule", id, "лотерея", ""},
	}
	if got := app.settingsAudit(t); !slices.Equal(got, want) {
		t.Errorf("audit = %+v\nwant    %+v", got, want)
	}
}

func TestModerationThresholds(t *testing.T) {
	app := newTestApp(t)
	moderator, user := app.moderator(t)
	var got []thresholdBody
	moderator.want(http.StatusOK, "GET", "/moderation/thresholds", nil, &got)
	if got == nil || len(got) != 0 {
		t.Errorf("thresholds = %v, want an empty list", got)
	}
	for range 2 {
		moderator.want(http.StatusOK, "PUT", "/moderation/thresholds",
			[]object{{"category": "nudity", "reviewAt": 0.35, "rejectAt": 0.8}}, &got)
	}
	want := []thresholdBody{{"nudity", 0.35, 0.8}}
	if !slices.Equal(got, want) || !slices.Equal(app.moderation.thresholds, want) {
		t.Errorf("thresholds = %v, the service has %v", got, app.moderation.thresholds)
	}
	saved := `[{"category": "nudity", "rejectAt": 0.8, "reviewAt": 0.35}]`
	if got := app.settingsAudit(t); !slices.Equal(got, []auditEntry{
		{user.ID, "moderation.thresholds.update", "moderation_settings", "thresholds", "[]", saved},
	}) {
		t.Errorf("audit = %+v", got)
	}
}

func TestModerationSettingsRefused(t *testing.T) {
	app := newTestApp(t)
	moderator, _ := app.moderator(t)
	rule := moderator.addRule("казино")
	before := app.settingsAudit(t)

	// Values that must not get lost on the way are checked before the call.
	for path, body := range map[string]any{
		"/moderation/rules/" + rule.ID.String(): object{"kind": "stop_word", "value": "а", "action": "reject"},
		"/moderation/thresholds":                []object{{"category": "nudity", "reviewAt": 0.5}},
	} {
		var got errorBody
		moderator.want(http.StatusBadRequest, "PUT", path, body, &got)
		if len(got.Fields) != 1 {
			t.Errorf("%s: fields = %v", path, got.Fields)
		}
	}
	moderator.want(http.StatusBadRequest, "PUT", "/moderation/thresholds", json.RawMessage("null"), nil)

	invalid := object{"error": "invalid input", "fields": object{"value": "must be a whole number"}}
	unavailable := moderation.ErrUnavailable.Error()
	for _, tc := range []struct {
		name   string
		answer refusal
		// rule is the expected status for a known rule, other for the other changes.
		rule, other int
		message     string
	}{
		{"invalid input", refusal{400, invalid}, 400, 400, "invalid input"},
		{"400 without fields", refusal{400, object{"error": "secret"}}, 502, 502, unavailable},
		{"conflict", refusal{409, object{"error": "secret"}}, 409, 409, moderation.ErrRuleConflict.Error()},
		{"wrong key", refusal{401, object{"error": "secret"}}, 502, 502, unavailable},
		{"no scope", refusal{403, object{"error": "secret"}}, 502, 502, unavailable},
		{"unknown", refusal{404, object{"error": "secret"}}, 404, 502, ""},
		{"rate limit", refusal{429, object{"error": "secret"}}, 502, 502, unavailable},
		{"failure", refusal{500, object{"error": "secret"}}, 502, 502, unavailable},
		{"not a rule", refusal{200, object{}}, 502, 502, unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app.moderation.set(func() { app.moderation.refusal = &tc.answer })
			for _, request := range []struct {
				method, path string
				status       int
				body         any
			}{
				{"POST", "/moderation/rules", tc.other, stopWord("слово")},
				{"PUT", "/moderation/rules/" + rule.ID.String(), tc.rule, stopWord("слово")},
				{"PUT", "/moderation/thresholds", tc.other, []object{}},
			} {
				if tc.answer.status == 409 && request.path == "/moderation/thresholds" {
					continue // the contract of the service has no conflict here
				}
				var got errorBody
				moderator.want(request.status, request.method, request.path, request.body, &got)
				if tc.message != "" && got.Error != tc.message {
					t.Errorf("%s %s: error = %q, want %q", request.method, request.path, got.Error, tc.message)
				}
				if tc.answer.status == 400 && request.status == 400 && got.Fields["value"] != "must be a whole number" {
					t.Errorf("%s %s: fields = %v", request.method, request.path, got.Fields)
				}
			}
			// A deletion has no answer to check, and by its contract the service does not
			// refuse it as invalid or as a conflict.
			if !slices.Contains([]int{200, 400, 409}, tc.answer.status) {
				moderator.want(tc.rule, "DELETE", "/moderation/rules/"+rule.ID.String(), nil, nil)
			}
		})
	}
	if got := app.settingsAudit(t); !slices.Equal(got, before) {
		t.Errorf("audit = %+v, want no new entries", got)
	}
}

func TestModerationSettingsWithoutService(t *testing.T) {
	app := newTestApp(t)
	moderator, _ := app.moderator(t)
	check := func() {
		t.Helper()
		moderator.want(http.StatusBadGateway, "GET", "/moderation/rules", nil, nil)
		moderator.want(http.StatusBadGateway, "GET", "/moderation/thresholds", nil, nil)
		moderator.want(http.StatusBadGateway, "POST", "/moderation/rules", stopWord("казино"), nil)
		moderator.want(http.StatusBadGateway, "PUT", "/moderation/rules/"+uuid.NewString(), stopWord("казино"), nil)
		moderator.want(http.StatusBadGateway, "DELETE", "/moderation/rules/"+uuid.NewString(), nil, nil)
		moderator.want(http.StatusBadGateway, "PUT", "/moderation/thresholds", []object{}, nil)
	}
	for _, status := range []int{400, 401, 403, 404, 429, 500, 503} {
		app.moderation.set(func() { app.moderation.status = status })
		check()
	}

	srv := httptest.NewServer(withContract(t, NewRouter(Deps{
		Logger: app.logger, Identity: app.identity, Limiter: app.limiter, TrustedProxies: 1,
		Rules: moderation.NewSettings(app.pool, nil, app.logger),
	})))
	t.Cleanup(srv.Close)
	app.url = srv.URL
	moderator, _ = app.moderator(t)
	check()
	if got := app.settingsAudit(t); len(got) != 0 {
		t.Errorf("audit = %+v, want no entries", got)
	}
}

func TestModerationSettingsWithoutAuditLog(t *testing.T) {
	app := newTestApp(t)
	var log bytes.Buffer
	app.logger = slog.New(slog.NewTextHandler(&log, nil))
	srv := httptest.NewServer(withContract(t, NewRouter(Deps{
		Logger: slog.New(slog.DiscardHandler), Identity: app.identity, Limiter: app.limiter, TrustedProxies: 1,
		Rules: app.moderation.settings(t, app),
	})))
	t.Cleanup(srv.Close)
	app.url = srv.URL
	moderator, user := app.moderator(t)
	if _, err := app.pool.Exec(t.Context(), "ALTER TABLE audit_log RENAME TO broken"); err != nil {
		t.Fatal(err)
	}
	moderator.want(http.StatusInternalServerError, "POST", "/moderation/rules", stopWord("казино"), nil)
	for _, want := range []string{"not in the audit log", user.ID.String(), "moderation.rule.create"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log = %q, want %q", log.String(), want)
		}
	}
}

// Every entry must continue the previous one, even when the changes overlap.
func TestModerationSettingsAtTheSameTime(t *testing.T) {
	app := newTestApp(t)
	moderator, _ := app.moderator(t)
	rule := moderator.addRule("0")
	app.moderation.set(func() { app.moderation.changing = func() { time.Sleep(10 * time.Millisecond) } })
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Go(func() {
			resp := moderator.do("PUT", "/moderation/rules/"+rule.ID.String(), stopWord(fmt.Sprint(i+1)), nil)
			if resp.StatusCode != http.StatusOK {
				t.Errorf("status = %d", resp.StatusCode)
			}
		})
	}
	wg.Wait()
	entries := app.settingsAudit(t)
	if len(entries) != 6 {
		t.Fatalf("audit = %+v, want 6 entries", entries)
	}
	for i, e := range entries[1:] {
		if e.Before != entries[i].After {
			t.Errorf("entry %d starts from %q, want %q", i+1, e.Before, entries[i].After)
		}
	}
}
