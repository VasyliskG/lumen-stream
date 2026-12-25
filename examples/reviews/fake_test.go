package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testKey = "test-key"

// fakeService behaves as api/moderation.yaml says: texts with "погано" are rejected,
// texts with "може" and all photos wait for a decision.
type fakeService struct {
	t   *testing.T
	url string

	mu       sync.Mutex
	failWith int // status for every request, 0 when the service works
	limit    int // successful requests left, negative without a limit
	checks   []*Check
	byKey    map[string]*Check
	keys     []string // Idempotency-Key of every POST, failed ones too
	requests int
	last     map[string]any
}

func newFakeService(t *testing.T) *fakeService {
	t.Helper()
	f := &fakeService{t: t, limit: -1, byKey: map[string]*Check{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/checks", f.create)
	mux.HandleFunc("GET /v1/checks", f.list)
	mux.HandleFunc("GET /v1/checks/{id}", f.get)
	mux.HandleFunc("PUT /v1/checks/{id}/decision", f.decide)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.requests++
		if r.Method == http.MethodPost {
			f.keys = append(f.keys, r.Header.Get("Idempotency-Key"))
		}
		switch {
		case r.Header.Get("Authorization") != "Bearer "+testKey:
			fail(w, http.StatusUnauthorized)
		case f.failWith != 0:
			fail(w, f.failWith)
		case f.limit == 0:
			w.Header().Set("Retry-After", "42")
			fail(w, http.StatusTooManyRequests)
		default:
			f.limit--
			mux.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(server.Close)
	f.url = server.URL
	return f
}

func fail(w http.ResponseWriter, status int) { answer(w, status, map[string]string{"error": "no"}) }

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (f *fakeService) create(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	f.last = nil
	if err := json.Unmarshal(data, &f.last); err != nil {
		f.t.Errorf("request is not JSON: %v", err)
	}
	key := r.Header.Get("Idempotency-Key")
	if check, ok := f.byKey[key]; ok {
		answer(w, http.StatusOK, check)
		return
	}
	check := &Check{ID: fmt.Sprintf("check-%d", len(f.checks)+1), Verdict: verdictAllow, Findings: []Finding{}}
	switch content := string(data); {
	case strings.Contains(content, "погано"):
		check.Verdict = verdictReject
		check.Findings = []Finding{{Category: "stop_word", Confidence: 1, Explanation: "погано"}}
	case strings.Contains(content, "може"), strings.Contains(content, `"image"`):
		check.Verdict = verdictReview
		check.Findings = []Finding{{Category: "unchecked"}}
	}
	f.checks = append(f.checks, check)
	f.byKey[key] = check
	answer(w, http.StatusCreated, check)
}

func (f *fakeService) list(w http.ResponseWriter, _ *http.Request) {
	items := []*Check{}
	for _, check := range f.checks {
		if check.Verdict == verdictReview && check.Decision == nil {
			items = append(items, check)
		}
	}
	answer(w, http.StatusOK, map[string]any{"items": items, "nextCursor": nil})
}

func (f *fakeService) find(id string) *Check {
	for _, check := range f.checks {
		if check.ID == id {
			return check
		}
	}
	return nil
}

func (f *fakeService) get(w http.ResponseWriter, r *http.Request) {
	if check := f.find(r.PathValue("id")); check != nil {
		answer(w, http.StatusOK, check)
		return
	}
	fail(w, http.StatusNotFound)
}

func (f *fakeService) decide(w http.ResponseWriter, r *http.Request) {
	var decision struct {
		Decision
		ModeratorRef string `json:"moderatorRef"`
	}
	_ = json.NewDecoder(r.Body).Decode(&decision)
	check := f.find(r.PathValue("id"))
	switch {
	case check == nil:
		fail(w, http.StatusNotFound)
	case decision.Reason == "" || decision.ModeratorRef == "":
		fail(w, http.StatusBadRequest)
	case check.Decision != nil && check.Decision.Outcome != decision.Outcome:
		fail(w, http.StatusConflict)
	default:
		check.Decision = &decision.Decision
		answer(w, http.StatusOK, check)
	}
}

// change runs with the lock, because the server reads the same fields.
func (f *fakeService) change(edit func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	edit()
}

type clock struct{ time time.Time }

func (c *clock) now() time.Time           { return c.time }
func (c *clock) advance(by time.Duration) { c.time = c.time.Add(by) }

type site struct {
	t       *testing.T
	service *fakeService
	store   *Store
	checker *Checker
	clock   *clock
	handler http.Handler
}

const testPassword = "owner password"

func newSite(t *testing.T) *site {
	t.Helper()
	service := newFakeService(t)
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	moderation := NewModeration(service.url, testKey)
	checker := NewChecker(store, moderation)
	c := &clock{time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	checker.now = c.now
	handler, err := NewServer(store, moderation, checker, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	return &site{t, service, store, checker, c, handler}
}

// work lets the checker do everything that is due now and returns the time to wait.
func (s *site) work() time.Duration {
	s.t.Helper()
	for range 100 {
		if wait := s.checker.step(s.t.Context()); wait > 0 {
			return wait
		}
	}
	s.t.Fatal("the checker never rests")
	return 0
}

func (s *site) add(id, text string) {
	s.t.Helper()
	if err := s.store.Add(Review{ID: id, Name: "Олена", Text: text, State: StateUnchecked}, nil); err != nil {
		s.t.Fatal(err)
	}
}

func (s *site) expect(id string, state State) Review {
	s.t.Helper()
	review, err := s.store.Get(id)
	if err != nil {
		s.t.Fatal(err)
	}
	if review.State != state {
		s.t.Fatalf("review %s is %s, want %s", id, review.State, state)
	}
	return review
}
