package moderation_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/stream"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

type request struct {
	Key            string
	Items          []struct{ Kind, Label, Text string }
	WithTranscript bool
}

func (r request) labels() string {
	labels := make([]string, 0, len(r.Items))
	for _, item := range r.Items {
		labels = append(labels, item.Label)
	}
	return strings.Join(labels, " ")
}

// answer is what the fake service returns next.
type answer struct {
	status     int
	verdict    string
	findings   string
	decision   string
	transcript string // for sound
	before     func() // runs while the check is in progress
}

type env struct {
	t        *testing.T
	ctx      context.Context
	pool     *pgxpool.Pool
	files    *storage.Storage
	service  *video.Service
	checker  *moderation.Checker
	owner    uuid.UUID
	category int16

	mu       sync.Mutex
	answer   answer
	sound    []answer // for the excerpts in turn; the last one stays
	requests []request
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, ctx: context.Background(), pool: testenv.Database(t), files: testenv.Storage(t)}
	server := httptest.NewServer(http.HandlerFunc(e.serve))
	t.Cleanup(server.Close)
	client, err := moderation.NewClient(server.URL, "key")
	if err != nil {
		t.Fatal(err)
	}
	e.service = video.NewService(e.pool, e.files)
	e.checker = moderation.NewChecker(e.pool, e.files, client, slog.New(slog.DiscardHandler))
	err = e.pool.QueryRow(e.ctx, `
		WITH u AS (INSERT INTO users (email, password_hash, display_name) VALUES ('a@example.com', 'x', 'Author') RETURNING id),
		     c AS (INSERT INTO channels (owner_id, handle, title) SELECT id, 'author', 'Author' FROM u)
		SELECT u.id, (SELECT min(id) FROM categories) FROM u`).Scan(&e.owner, &e.category)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) serve(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	got := request{Key: r.Header.Get("Idempotency-Key")}
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		e.t.Errorf("decode request: %v", err)
	}
	e.requests = append(e.requests, got)
	a := e.answer // the hook may prepare the next answer
	if len(got.Items) > 0 && got.Items[0].Kind == "audio" && len(e.sound) > 0 {
		a = e.sound[0]
		if len(e.sound) > 1 {
			e.sound = e.sound[1:]
		}
	}
	if a.before != nil {
		a.before()
	}
	if a.status != 0 {
		w.WriteHeader(a.status)
		return
	}
	raw := func(s, fallback string) json.RawMessage {
		if s == "" {
			s = fallback
		}
		return json.RawMessage(s)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": uuid.New(), "verdict": a.verdict,
		"findings": raw(a.findings, "[]"), "decision": raw(a.decision, "null"), "transcript": raw(a.transcript, "null"),
	})
}

// processed creates a video with two frames that waits for its first check.
func (e *env) processed() uuid.UUID {
	e.t.Helper()
	v, err := e.service.Create(e.ctx, e.owner, e.input("Назва"))
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = e.files.DeletePrefix(e.ctx, video.FilePrefix(v.ID)) })
	for _, name := range []string{"01.jpg", "02.jpg"} {
		e.uploadFrame(v.ID, name, 10)
	}
	if _, err := e.pool.Exec(e.ctx, "UPDATE videos SET status = 'moderation', duration_ms = 1000 WHERE id = $1", v.ID); err != nil {
		e.t.Fatal(err)
	}
	return v.ID
}

func (e *env) input(title string) video.Input {
	return video.Input{Title: title, Description: "Опис", CategoryID: e.category, Tags: []string{"море", "гори"}}
}

func (e *env) uploadFrame(id uuid.UUID, name string, size int) {
	e.t.Helper()
	path := filepath.Join(e.t.TempDir(), name)
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		e.t.Fatal(err)
	}
	if err := e.files.Upload(e.ctx, video.FilePrefix(id)+"frames/"+name, path, "image/jpeg"); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) handle(id uuid.UUID, version int32) error {
	e.t.Helper()
	return e.handleWith(e.checker.HandleVideo, id, version)
}

func (e *env) handleWith(
	handler func(context.Context, json.RawMessage) error, id uuid.UUID, version int32,
) error {
	e.t.Helper()
	payload, err := json.Marshal(outbox.VideoEvent{VideoID: id, ContentVersion: version})
	if err != nil {
		e.t.Fatal(err)
	}
	return handler(e.ctx, payload)
}

// check handles an event that must succeed.
func (e *env) check(id uuid.UUID, version int32, a answer) {
	e.t.Helper()
	e.answer = a
	if err := e.handle(id, version); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) rename(id uuid.UUID, title string) {
	e.t.Helper()
	if _, err := e.service.Update(e.ctx, e.owner, id, e.input(title)); err != nil {
		e.t.Error(err)
	}
}

func (e *env) get(id uuid.UUID) video.Video {
	e.t.Helper()
	v, err := e.service.Get(e.ctx, e.owner, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e *env) wantStatus(id uuid.UUID, want video.Status) {
	e.t.Helper()
	if got := e.get(id).Status; got != want {
		e.t.Errorf("status = %s, want %s", got, want)
	}
}

// checks describes the stored checks of the video, e.g. "1:allowed 2:pending".
func (e *env) checks(id uuid.UUID) string {
	e.t.Helper()
	var s string
	err := e.pool.QueryRow(e.ctx, `
		SELECT COALESCE(string_agg(content_version || ':' || status, ' ' ORDER BY content_version), '')
		FROM content_checks WHERE video_id = $1`, id).Scan(&s)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func TestVerdicts(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name    string
		answer  answer
		status  video.Status
		checks  string
		reason  string // what the author gets
		decided bool
	}{
		{name: "allow", answer: answer{verdict: "allow"}, status: video.StatusPublished, checks: "1:allowed", decided: true},
		{name: "review", answer: answer{verdict: "review"}, status: video.StatusReview, checks: "1:review"},
		{
			name: "reject without findings", answer: answer{verdict: "reject"},
			status: video.StatusRejected, checks: "1:rejected", reason: "video_violation", decided: true,
		},
		{
			name: "reject because of the title and less of a frame",
			answer: answer{verdict: "reject", findings: `[
				{"itemPosition":3,"category":"nudity","confidence":0.2},
				{"itemPosition":0,"category":"toxicity","confidence":0.9},
				{"itemPosition":99,"category":"toxicity","confidence":1}]`},
			status: video.StatusRejected, checks: "1:rejected", reason: "video_title", decided: true,
		},
		{
			name:   "reject because of a frame",
			answer: answer{verdict: "reject", findings: `[{"itemPosition":4,"category":"nudity","confidence":0.9}]`},
			status: video.StatusRejected, checks: "1:rejected", reason: "video_frames", decided: true,
		},
		{
			name:   "a moderator has decided already",
			answer: answer{verdict: "review", decision: `{"outcome":"reject","reason":"Реклама казино"}`},
			status: video.StatusRejected, checks: "1:rejected", reason: "Реклама казино", decided: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := e.processed()
			e.check(id, 1, tc.answer)
			v := e.get(id)
			if v.Status != tc.status || (v.PublishedAt != nil) != (tc.status == video.StatusPublished) {
				t.Errorf("status = %s, publishedAt = %v, want %s", v.Status, v.PublishedAt, tc.status)
			}
			if got := e.checks(id); got != tc.checks {
				t.Errorf("checks = %s, want %s", got, tc.checks)
			}
			if tc.reason == "" && v.Reason != nil {
				t.Errorf("reason = %q, want none", *v.Reason)
			}
			if tc.reason != "" && (v.Reason == nil || *v.Reason != tc.reason) {
				t.Errorf("reason = %v, want %q", v.Reason, tc.reason)
			}
			var hasID, decided bool
			if err := e.pool.QueryRow(e.ctx, "SELECT external_id IS NOT NULL, decided_at IS NOT NULL FROM content_checks WHERE video_id = $1", id).
				Scan(&hasID, &decided); err != nil {
				t.Fatal(err)
			}
			if !hasID || decided != tc.decided {
				t.Errorf("external ID = %t, decided = %t, want true, %t", hasID, decided, tc.decided)
			}
		})
	}
}

// The queue and the statistics read these fields without the service.
func TestCheckKeepsCategories(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name       string
		answer     answer
		categories string
		escalated  bool
	}{
		{"allow", answer{verdict: "allow"}, "", false},
		{"review", answer{verdict: "review", findings: `[
			{"itemPosition":3,"category":"unchecked","confidence":0},
			{"itemPosition":4,"category":"unchecked","confidence":0},
			{"itemPosition":0,"category":"max_links","confidence":1}]`}, "max_links unchecked", true},
		{"decided by a moderator", answer{verdict: "review", decision: `{"outcome":"allow","reason":"a"}`}, "", true},
		{"reject", answer{verdict: "reject", findings: `[{"itemPosition":0,"category":"stop_word","confidence":1}]`}, "stop_word", false},
		{"refused by the service", answer{status: http.StatusBadRequest}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := e.processed()
			e.check(id, 1, tc.answer)
			var categories string
			var escalated bool
			if err := e.pool.QueryRow(e.ctx,
				"SELECT array_to_string(categories, ' '), is_escalated FROM content_checks WHERE video_id = $1", id).
				Scan(&categories, &escalated); err != nil {
				t.Fatal(err)
			}
			if categories != tc.categories || escalated != tc.escalated {
				t.Errorf("categories = %q, escalated = %t, want %q, %t", categories, escalated, tc.categories, tc.escalated)
			}
		})
	}
}

func TestRequestHasTextsAndFrames(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	e.check(id, 1, answer{verdict: "allow"})
	r := e.requests[0]
	if r.Key != "video:"+id.String()+":1" || r.labels() != "title description tags frame frame" {
		t.Errorf("key = %s, labels = %s", r.Key, r.labels())
	}
	if r.Items[0].Text != "Назва" || r.Items[1].Text != "Опис" || r.Items[2].Text != "гори, море" || r.Items[3].Kind != "image" {
		t.Errorf("items = %+v", r.Items)
	}
}

func TestRepeatedEventChangesNothing(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	e.check(id, 1, answer{verdict: "allow"})
	before := e.get(id)
	e.check(id, 1, answer{verdict: "reject"})
	if after := e.get(id); after.Status != video.StatusPublished || !after.PublishedAt.Equal(*before.PublishedAt) {
		t.Errorf("video = %+v", after)
	}
	if len(e.requests) != 1 || e.checks(id) != "1:allowed" {
		t.Errorf("requests = %d, checks = %s", len(e.requests), e.checks(id))
	}
}

func TestVerdictForOldTextIsIgnored(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	e.check(id, 1, answer{verdict: "allow", before: func() { e.rename(id, "Нова назва") }})
	e.wantStatus(id, video.StatusModeration)

	e.check(id, 1, answer{verdict: "allow"}) // the old event comes again
	if len(e.requests) != 1 {
		t.Errorf("requests = %d, want 1", len(e.requests))
	}

	e.check(id, 2, answer{verdict: "reject"})
	e.wantStatus(id, video.StatusRejected)
	if got := e.checks(id); got != "2:rejected" {
		t.Errorf("checks = %s, want only the second version", got)
	}
	// Nobody has approved the frames, so they must go with the new text.
	if got := e.requests[1].labels(); got != "title description tags frame frame" {
		t.Errorf("labels = %s", got)
	}
}

func TestDeletedVideoIsIgnored(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	e.check(id, 1, answer{verdict: "allow", before: func() {
		if err := e.service.Delete(e.ctx, e.owner, id); err != nil {
			t.Error(err)
		}
	}})
	e.check(id, 1, answer{verdict: "allow"})
}

func TestFailureAndRecovery(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests, http.StatusUnauthorized} {
		e.answer = answer{status: status}
		if err := e.handle(id, 1); err == nil {
			t.Errorf("%d: no error, so the event would not come again", status)
		}
		e.wantStatus(id, video.StatusModeration)
		if got := e.checks(id); got != "1:pending" {
			t.Errorf("%d: checks = %s", status, got)
		}
	}
	e.check(id, 1, answer{verdict: "allow"})
	e.wantStatus(id, video.StatusPublished)
	if e.requests[0].Key != e.requests[3].Key {
		t.Error("the repeated request has another idempotency key")
	}
}

// The event goes the whole way: outbox, Redis stream, a failed try, a new try.
func TestStreamRepeatsTheCheckAfterFailure(t *testing.T) {
	e := newEnv(t)
	rdb := testenv.Redis(t)
	topic := outbox.Topic("test." + uuid.NewString())
	t.Cleanup(func() { rdb.Del(e.ctx, topic.Stream()) })
	id := e.processed()
	e.answer = answer{status: http.StatusServiceUnavailable}
	failed := make(chan struct{}, 1)
	e.answer.before = func() {
		e.answer = answer{verdict: "allow"} // the service works again after this answer
		failed <- struct{}{}
	}

	if err := database.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		return outbox.Add(e.ctx, tx, topic, outbox.VideoEvent{VideoID: id, ContentVersion: 1})
	}); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	if _, err := outbox.NewRelay(e.pool, rdb, logger).Publish(e.ctx); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(e.ctx)
	var wg sync.WaitGroup
	consumer := &stream.Consumer{
		Redis: rdb, Logger: logger, Stream: topic.Stream(), Group: "moderation", Name: "test",
		Handler: e.checker.HandleVideo, Idle: 150 * time.Millisecond,
	}
	wg.Go(func() { consumer.Run(ctx) })
	defer wg.Wait()
	defer cancel()

	select {
	case <-failed:
	case <-time.After(10 * time.Second):
		t.Fatal("the service was not called")
	}
	for deadline := time.Now().Add(10 * time.Second); e.get(id).Status != video.StatusPublished; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("status = %s, want published", e.get(id).Status)
		}
	}
}

func TestUncheckableVideoGoesToModerator(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name     string
		prepare  func(uuid.UUID)
		requests int
	}{
		{"the service refuses", func(uuid.UUID) {}, 1},
		{"a frame is too large", func(id uuid.UUID) { e.uploadFrame(id, "03.jpg", 2_000_001) }, 0},
		{"no frames", func(id uuid.UUID) { _ = e.files.DeletePrefix(e.ctx, video.FilePrefix(id)) }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := e.processed()
			tc.prepare(id)
			e.requests = nil
			e.check(id, 1, answer{status: http.StatusBadRequest})
			e.wantStatus(id, video.StatusReview)
			if e.checks(id) != "1:review" || len(e.requests) != tc.requests {
				t.Errorf("checks = %s, requests = %d, want %d", e.checks(id), len(e.requests), tc.requests)
			}
		})
	}
}

func TestNewTextOfPublishedVideo(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	e.check(id, 1, answer{verdict: "allow"})
	first := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if _, err := e.pool.Exec(e.ctx, "UPDATE videos SET published_at = $2 WHERE id = $1", id, first); err != nil {
		t.Fatal(err)
	}

	e.rename(id, "Погана назва")
	e.check(id, 2, answer{verdict: "reject"})
	e.wantStatus(id, video.StatusRejected)
	e.rename(id, "Добра назва")
	e.check(id, 3, answer{verdict: "allow"})

	if v := e.get(id); v.Status != video.StatusPublished || !v.PublishedAt.Equal(first) || v.Reason != nil {
		t.Errorf("video = %+v, want published at %s", v, first)
	}
	if got := e.checks(id); got != "1:allowed 2:rejected 3:allowed" {
		t.Errorf("checks = %s", got)
	}
	for _, r := range e.requests[1:] { // the frames are approved already
		if slices.ContainsFunc(r.Items, func(i struct{ Kind, Label, Text string }) bool { return i.Kind != "text" }) {
			t.Errorf("labels = %s, want only texts", r.labels())
		}
	}
}

func TestNewTitleDoesNotHideRejectedFrames(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	e.check(id, 1, answer{verdict: "reject", findings: `[{"itemPosition":3,"category":"nudity","confidence":0.9}]`})
	e.rename(id, "Нова назва")
	e.check(id, 2, answer{verdict: "review"})
	if got := e.requests[1].labels(); got != "title description tags frame frame" {
		t.Errorf("labels = %s, want the frames too", got)
	}
}

func TestBrokenEvent(t *testing.T) {
	checker := moderation.NewChecker(nil, nil, nil, slog.New(slog.DiscardHandler))
	for _, payload := range []string{`{`, `{}`} {
		if err := checker.HandleVideo(context.Background(), json.RawMessage(payload)); err == nil {
			t.Errorf("%s: no error", payload)
		}
	}
}

// A person has found a violation in frames that the check had allowed, so the
// earlier approval of the frames does not count any more.
func TestFramesAreCheckedAgainAfterReports(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	e.check(id, 1, answer{verdict: "allow"})
	if _, err := e.pool.Exec(e.ctx, `
		WITH closed AS (
			INSERT INTO review_cases (kind, video_id, content_version, status, reason, decided_at)
			VALUES ('report', $1, 1, 'rejected', 'Насильство', now())
		), checked AS (
			UPDATE content_checks SET overruled_status = status, status = 'rejected', reason = 'Насильство' WHERE video_id = $1
		)
		UPDATE videos SET status = 'rejected' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	e.rename(id, "Нова назва")
	e.check(id, 2, answer{verdict: "allow"})
	if got := e.requests[1].labels(); got != "title description tags frame frame" {
		t.Errorf("labels = %s, want the frames too", got)
	}
	e.wantStatus(id, video.StatusReview)
}
