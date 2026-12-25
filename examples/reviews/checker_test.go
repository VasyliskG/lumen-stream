package main

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestVerdicts(t *testing.T) {
	s := newSite(t)
	s.add("good", "Смачно")
	s.add("bad", "Дуже погано")
	s.add("unclear", "Ну може бути")
	s.work()
	s.expect("good", StatePublished)
	if got := s.expect("bad", StateRejected).Reasons; !slices.Equal(got, []string{"є заборонене слово"}) {
		t.Errorf("reasons = %q", got)
	}
	s.expect("unclear", StateAwaiting)
}

func TestLimitKeepsReviewAndKey(t *testing.T) {
	s := newSite(t)
	s.service.limit = 5
	ids := []string{"1", "2", "3", "4", "5", "6"}
	for _, id := range ids {
		s.add(id, "Смачно")
	}
	if wait := s.work(); wait != 42*time.Second {
		t.Fatalf("wait = %v, want the Retry-After of the service", wait)
	}
	s.expect("5", StatePublished)
	s.expect("6", StateUnchecked)

	s.service.limit = 5
	s.clock.advance(42 * time.Second)
	s.work()
	s.expect("6", StatePublished)
	if want := append(ids, "6"); !slices.Equal(s.service.keys, want) {
		t.Errorf("keys = %q, want %q", s.service.keys, want)
	}
}

func TestBrokenServiceDoesNotPublish(t *testing.T) {
	for _, status := range []int{400, 401, 403, 413, 500, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			s := newSite(t)
			s.service.failWith = status
			s.add("1", "Смачно")
			for range 3 {
				s.clock.advance(s.work())
				s.expect("1", StateUnchecked)
			}
			s.service.failWith = 0
			s.clock.advance(maxPause)
			s.work()
			s.expect("1", StatePublished)
			if len(slices.Compact(s.service.keys)) != 1 {
				t.Errorf("keys = %q, want the same one", s.service.keys)
			}
		})
	}
}

func TestUnreachableServicePausesAll(t *testing.T) {
	s := newSite(t)
	address := s.checker.moderation.baseURL
	s.checker.moderation.baseURL = "http://127.0.0.1:1/v1"
	s.add("1", "Смачно")
	s.add("2", "Смачно")
	if wait := s.work(); wait != pauseWithoutService {
		t.Fatalf("wait = %v", wait)
	}
	s.expect("1", StateUnchecked)
	s.checker.moderation.baseURL = address
	s.clock.advance(pauseWithoutService)
	s.work()
	s.expect("1", StatePublished)
	s.expect("2", StatePublished)
}

func TestLostAnswerDoesNotMakeSecondCheck(t *testing.T) {
	s := newSite(t)
	s.add("1", "Ну може бути")
	review := s.expect("1", StateUnchecked)
	// The service has stored the check, but the site stopped before the answer came.
	if _, err := s.checker.moderation.Check(t.Context(), review, nil); err != nil {
		t.Fatal(err)
	}
	s.work()
	s.expect("1", StateAwaiting)
	if len(s.service.checks) != 1 {
		t.Errorf("checks = %d, want 1", len(s.service.checks))
	}
}

func TestPollFindsDecision(t *testing.T) {
	s := newSite(t)
	s.add("1", "Ну може бути")
	s.add("2", "Теж може бути")
	s.work()
	for _, check := range s.service.checks {
		check.Decision = &Decision{Outcome: verdictReject, Reason: "Не про нас"}
	}
	before := s.service.requests
	s.clock.advance(pollInterval)
	if wait := s.work(); wait != pollInterval {
		t.Errorf("wait = %v, want one poll for all reviews per %v", wait, pollInterval)
	}
	if got := s.service.requests - before; got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
	s.clock.advance(pollInterval)
	s.work()
	s.expect("1", StateRejected)
	if got := s.expect("2", StateRejected).Reasons; !slices.Equal(got, []string{"Не про нас"}) {
		t.Errorf("reasons = %q", got)
	}
}

func TestLostCheckIsSentAgain(t *testing.T) {
	s := newSite(t)
	s.add("1", "Ну може бути")
	s.work()
	s.service.checks, s.service.byKey = nil, map[string]*Check{}
	s.clock.advance(pollInterval)
	s.work()
	s.expect("1", StateAwaiting)
	if len(s.service.checks) != 1 {
		t.Errorf("checks = %d, want a new one", len(s.service.checks))
	}
}

func TestApply(t *testing.T) {
	final := Review{State: StatePublished}
	if err := final.apply(Check{ID: "1", Verdict: verdictReview}); err != nil || final.State != StatePublished {
		t.Errorf("a late answer changed a final review: %v, %v", final.State, err)
	}
	unknown := Review{State: StateUnchecked}
	if err := unknown.apply(Check{ID: "1", Verdict: "maybe"}); err == nil || unknown.State != StateUnchecked {
		t.Errorf("unknown verdict: %v, %v", unknown.State, err)
	}
}

func TestStoreSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Add(Review{ID: "1", PhotoType: "image/png", State: StateUnchecked}, []byte("photo")); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if store, err = OpenStore(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	if photo, err := store.Photo("1"); err != nil || string(photo) != "photo" {
		t.Errorf("photo = %q, %v", photo, err)
	}
	if got := store.List(StateUnchecked); len(got) != 1 {
		t.Errorf("reviews = %v", got)
	}
}
