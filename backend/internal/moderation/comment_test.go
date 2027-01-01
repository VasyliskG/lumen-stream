package moderation_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

type commentEnv struct {
	*env
	comments *comment.Service
	author   video.Viewer
	video    uuid.UUID
}

// newCommentEnv has a published video, so comments can be added to it.
func newCommentEnv(t *testing.T) *commentEnv {
	t.Helper()
	e := newEnv(t)
	c := &commentEnv{env: e, comments: comment.NewService(e.pool), author: video.Viewer{ID: &e.owner}, video: e.processed()}
	if _, err := e.pool.Exec(e.ctx, "UPDATE videos SET status = 'published', published_at = now() WHERE id = $1", c.video); err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *commentEnv) add(body string) uuid.UUID {
	e.t.Helper()
	c, err := e.comments.Add(e.ctx, e.author, comment.Target{VideoID: &e.video}, body, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return c.ID
}

func (e *commentEnv) edit(id uuid.UUID, body string) {
	e.t.Helper()
	if _, err := e.comments.Update(e.ctx, e.author, id, body); err != nil {
		e.t.Error(err)
	}
}

func (e *commentEnv) handleComment(id uuid.UUID, version int32) error {
	e.t.Helper()
	payload, err := json.Marshal(outbox.CommentEvent{CommentID: id, ContentVersion: version})
	if err != nil {
		e.t.Fatal(err)
	}
	return e.checker.HandleComment(e.ctx, payload)
}

// checkComment handles an event that must succeed.
func (e *commentEnv) checkComment(id uuid.UUID, version int32, a answer) {
	e.t.Helper()
	e.answer = a
	if err := e.handleComment(id, version); err != nil {
		e.t.Fatal(err)
	}
}

// list returns the statuses of the comments that the viewer sees.
func (e *commentEnv) list(viewer video.Viewer) map[uuid.UUID]comment.Status {
	e.t.Helper()
	comments, _, err := e.comments.List(e.ctx, viewer, comment.Target{VideoID: &e.video}, nil, 100)
	if err != nil {
		e.t.Fatal(err)
	}
	statuses := map[uuid.UUID]comment.Status{}
	for _, c := range comments {
		statuses[c.ID] = c.Status
	}
	return statuses
}

// wantComment checks the status and that only a published comment is public.
func (e *commentEnv) wantComment(id uuid.UUID, want comment.Status) {
	e.t.Helper()
	if got := e.list(e.author)[id]; got != want {
		e.t.Errorf("status = %s, want %s", got, want)
	}
	if _, public := e.list(video.Viewer{})[id]; public != (want == comment.StatusPublished) {
		e.t.Errorf("a guest sees the comment: %t, status %s", public, want)
	}
}

func (e *commentEnv) commentChecks(id uuid.UUID) string {
	e.t.Helper()
	var s string
	err := e.pool.QueryRow(e.ctx, `
		SELECT COALESCE(string_agg(content_version || ':' || status, ' ' ORDER BY content_version), '')
		FROM content_checks WHERE comment_id = $1`, id).Scan(&s)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func TestCommentVerdicts(t *testing.T) {
	e := newCommentEnv(t)
	for _, tc := range []struct {
		name    string
		answer  answer
		status  comment.Status
		checks  string
		reason  string
		decided bool
	}{
		{name: "allow", answer: answer{verdict: "allow"}, status: comment.StatusPublished, checks: "1:allowed", decided: true},
		{name: "review", answer: answer{verdict: "review"}, status: comment.StatusReview, checks: "1:review"},
		{
			name: "reject without findings", answer: answer{verdict: "reject"},
			status: comment.StatusRejected, checks: "1:rejected", reason: "comment_violation", decided: true,
		},
		{
			name:   "reject with a finding",
			answer: answer{verdict: "reject", findings: `[{"itemPosition":0,"category":"toxicity","confidence":0.9}]`},
			status: comment.StatusRejected, checks: "1:rejected", reason: "comment_violation", decided: true,
		},
		{
			name:   "a moderator has decided already",
			answer: answer{verdict: "review", decision: `{"outcome":"reject","reason":"Реклама казино"}`},
			status: comment.StatusRejected, checks: "1:rejected", reason: "Реклама казино", decided: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := e.add("Текст")
			e.requests = nil
			e.checkComment(id, 1, tc.answer)
			e.wantComment(id, tc.status)
			if got := e.commentChecks(id); got != tc.checks {
				t.Errorf("checks = %s, want %s", got, tc.checks)
			}
			var hasID, decided, edited bool
			var reason string
			if err := e.pool.QueryRow(e.ctx, `
				SELECT k.external_id IS NOT NULL, k.decided_at IS NOT NULL, COALESCE(k.reason, ''), c.updated_at <> c.created_at
				FROM content_checks k JOIN comments c ON c.id = k.comment_id WHERE c.id = $1`, id).
				Scan(&hasID, &decided, &reason, &edited); err != nil {
				t.Fatal(err)
			}
			if !hasID || decided != tc.decided || edited {
				t.Errorf("external ID = %t, decided = %t, edited = %t, want true, %t, false", hasID, decided, edited, tc.decided)
			}
			if (reason == "") != (tc.reason == "") || !strings.Contains(reason, tc.reason) {
				t.Errorf("reason = %q, want %q", reason, tc.reason)
			}
			r := e.requests[0]
			if r.Key != "comment:"+id.String()+":1" || r.labels() != "comment" || r.Items[0].Kind != "text" || r.Items[0].Text != "Текст" {
				t.Errorf("request = %+v", r)
			}
		})
	}
}

func TestRepeatedCommentEventChangesNothing(t *testing.T) {
	e := newCommentEnv(t)
	id := e.add("Текст")
	e.checkComment(id, 1, answer{verdict: "allow"})
	e.checkComment(id, 1, answer{verdict: "reject"})
	e.wantComment(id, comment.StatusPublished)
	if len(e.requests) != 1 || e.commentChecks(id) != "1:allowed" {
		t.Errorf("requests = %d, checks = %s", len(e.requests), e.commentChecks(id))
	}
}

func TestVerdictForOldCommentIsIgnored(t *testing.T) {
	e := newCommentEnv(t)
	id := e.add("Добрий текст")
	e.checkComment(id, 1, answer{verdict: "allow", before: func() { e.edit(id, "Поганий текст") }})
	e.wantComment(id, comment.StatusModeration)

	e.checkComment(id, 1, answer{verdict: "allow"}) // the old event comes again
	if len(e.requests) != 1 {
		t.Errorf("requests = %d, want 1", len(e.requests))
	}

	e.checkComment(id, 2, answer{verdict: "reject"})
	e.wantComment(id, comment.StatusRejected)
	if got := e.commentChecks(id); got != "2:rejected" {
		t.Errorf("checks = %s, want only the second version", got)
	}
	if got := e.requests[1].Items[0].Text; got != "Поганий текст" {
		t.Errorf("text = %s, want the new one", got)
	}
}

func TestEditedCommentIsCheckedAgain(t *testing.T) {
	e := newCommentEnv(t)
	id := e.add("Поганий текст")
	e.checkComment(id, 1, answer{verdict: "reject"})
	e.edit(id, "Добрий текст")
	e.wantComment(id, comment.StatusModeration)
	e.checkComment(id, 2, answer{verdict: "allow"})
	e.wantComment(id, comment.StatusPublished)
	if got := e.commentChecks(id); got != "1:rejected 2:allowed" {
		t.Errorf("checks = %s", got)
	}
}

func TestDeletedCommentIsIgnored(t *testing.T) {
	e := newCommentEnv(t)
	for _, tc := range []struct {
		name   string
		remove func(uuid.UUID) error
	}{
		{"comment", func(id uuid.UUID) error { return e.comments.Delete(e.ctx, e.author, id) }},
		{"video", func(uuid.UUID) error { return e.service.Delete(e.ctx, e.owner, e.video) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := e.add("Текст")
			e.requests = nil
			e.checkComment(id, 1, answer{verdict: "allow", before: func() {
				if err := tc.remove(id); err != nil {
					t.Error(err)
				}
			}})
			e.checkComment(id, 1, answer{verdict: "allow"}) // deleted before the check
			if len(e.requests) != 1 || e.commentChecks(id) != "" {
				t.Errorf("requests = %d, checks = %s", len(e.requests), e.commentChecks(id))
			}
		})
	}
}

func TestCommentFailureAndRecovery(t *testing.T) {
	e := newCommentEnv(t)
	id := e.add("Текст")
	failures := []int{http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusTooManyRequests, http.StatusUnauthorized}
	for _, status := range failures {
		e.answer = answer{status: status}
		if err := e.handleComment(id, 1); err == nil {
			t.Errorf("%d: no error, so the event would not come again", status)
		}
		e.wantComment(id, comment.StatusModeration)
		if got := e.commentChecks(id); got != "1:pending" {
			t.Errorf("%d: checks = %s", status, got)
		}
	}
	e.checkComment(id, 1, answer{verdict: "allow"})
	e.wantComment(id, comment.StatusPublished)
	if e.requests[0].Key != e.requests[len(failures)].Key {
		t.Error("the repeated request has another idempotency key")
	}
}

func TestUncheckableCommentGoesToModerator(t *testing.T) {
	e := newCommentEnv(t)
	id := e.add("Текст")
	e.checkComment(id, 1, answer{status: http.StatusBadRequest})
	e.wantComment(id, comment.StatusReview)
	if got := e.commentChecks(id); got != "1:review" {
		t.Errorf("checks = %s", got)
	}
}

func TestBrokenCommentEvent(t *testing.T) {
	checker := moderation.NewChecker(nil, nil, nil, slog.New(slog.DiscardHandler))
	for _, payload := range []string{`{`, `{}`} {
		if err := checker.HandleComment(context.Background(), json.RawMessage(payload)); err == nil {
			t.Errorf("%s: no error", payload)
		}
	}
}
