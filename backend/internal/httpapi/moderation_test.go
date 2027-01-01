package httpapi

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

type storedDecision struct {
	Outcome      string `json:"outcome"`
	Reason       string `json:"reason"`
	ModeratorRef string `json:"moderatorRef"`
}

type storedCheck struct {
	ID       uuid.UUID       `json:"id"`
	Verdict  string          `json:"verdict"`
	Findings []object        `json:"findings"`
	Items    []object        `json:"items"`
	Decision *storedDecision `json:"decision"`
}

// fakeModeration keeps checks and decisions like the moderation service.
type fakeModeration struct {
	mu      sync.Mutex
	url     string
	checks  map[uuid.UUID]*storedCheck
	calls   []string
	status  int          // when set, every answer has this status
	decided func()       // runs after a decision is stored and before the answer
	next    *storedCheck // the answer to a new check
	sent    []object     // the items of the last new check
	fakeSettings
	fakeClients
}

func newFakeModeration(t *testing.T) *fakeModeration {
	t.Helper()
	f := &fakeModeration{checks: map[uuid.UUID]*storedCheck{}}
	mux := http.NewServeMux()
	handle := func(pattern string, handler func(http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			f.calls = append(f.calls, r.Method)
			status := f.status
			f.mu.Unlock()
			if status != 0 {
				w.WriteHeader(status)
				return
			}
			handler(w, r)
		})
	}
	find := func(r *http.Request) *storedCheck { return f.checks[uuid.MustParse(r.PathValue("id"))] }
	handle("GET /v1/checks", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		found := []*storedCheck{}
		for _, id := range r.URL.Query()["id"] {
			if c := f.checks[uuid.MustParse(id)]; c != nil {
				found = append(found, c)
			}
		}
		writeJSON(w, http.StatusOK, object{"items": found, "nextCursor": nil})
	})
	handle("POST /v1/checks", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Items []object }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.sent = in.Items
		writeJSON(w, http.StatusCreated, f.next)
	})
	handle("GET /v1/checks/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, http.StatusOK, find(r))
	})
	handle("PUT /v1/checks/{id}/decision", func(w http.ResponseWriter, r *http.Request) {
		var in storedDecision
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		f.mu.Lock()
		c := find(r)
		if c == nil {
			f.mu.Unlock()
			writeError(w, http.StatusNotFound, "check not found")
			return
		}
		if c.Decision == nil {
			c.Decision = &in
		}
		answer, isSame, decided := *c, *c.Decision == in, f.decided
		f.mu.Unlock()
		if decided != nil {
			decided()
		}
		if !isSame {
			writeError(w, http.StatusConflict, "the check already has another decision")
			return
		}
		writeJSON(w, http.StatusOK, answer)
	})
	f.handleSettings(t, handle)
	f.handleClients(t, handle)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fakeModeration) queue(t *testing.T, app *testApp) *moderation.Queue {
	t.Helper()
	client, err := moderation.NewClient(f.url, "key")
	if err != nil {
		t.Fatal(err)
	}
	return moderation.NewQueue(app.pool, app.files, client, app.logger)
}

func (f *fakeModeration) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (a *testApp) moderator(t *testing.T) (*client, userBody) {
	t.Helper()
	c := a.client(t)
	user := c.register(newEmail())
	if _, err := a.identity.GrantRole(t.Context(), user.Email, identity.RoleModerator); err != nil {
		t.Fatal(err)
	}
	return c, user
}

// queued is content whose check waits for a moderator.
type queued struct {
	check, content, external uuid.UUID
}

// queueCheck stores the result of the worker for the current version. Without
// findings the service has not accepted the content.
func (a *testApp) queueCheck(t *testing.T, table string, id uuid.UUID, items, findings []object) queued {
	t.Helper()
	q := queued{content: id}
	var external *uuid.UUID
	var note *string
	categories := []string{}
	if findings == nil {
		text := "video_not_checked"
		note = &text
	} else {
		q.external = uuid.New()
		external = &q.external
		for _, f := range findings {
			categories = append(categories, f["category"].(string))
		}
		a.moderation.set(func() {
			a.moderation.checks[q.external] = &storedCheck{ID: q.external, Verdict: "review", Findings: findings, Items: items}
		})
	}
	// Processing sets the length, and a published video must have it.
	if _, err := a.pool.Exec(t.Context(), "UPDATE videos SET duration_ms = 1000 WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	err := a.pool.QueryRow(t.Context(), fmt.Sprintf(`
		WITH content AS (UPDATE %[1]ss SET status = 'review' WHERE id = $1 RETURNING id, content_version)
		INSERT INTO content_checks (%[1]s_id, content_version, external_id, status, reason, categories, is_escalated)
		SELECT id, content_version, $2, 'review', $3, $4, true FROM content RETURNING id`, table),
		id, external, note, categories).Scan(&q.check)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func finding(position int, category string) object {
	return object{"itemPosition": position, "analyzer": "rules", "category": category, "confidence": 1, "explanation": "why"}
}

func (a *testApp) queuedVideo(t *testing.T, owner *client) queued {
	t.Helper()
	id := uuid.MustParse(a.processedVideo(t, owner))
	return a.queueCheck(t, "video", id, []object{
		{"position": 0, "label": "title", "kind": "text", "text": "Перевірена назва", "imageUrl": nil},
		{"position": 1, "label": "frame", "kind": "image", "text": nil, "imageUrl": "http://s3/frame"},
	}, []object{finding(0, "stop_word"), finding(1, "unchecked")})
}

func (a *testApp) queuedComment(t *testing.T, author *client, videoID uuid.UUID) queued {
	t.Helper()
	var created commentBody
	author.want(http.StatusAccepted, "POST", "/videos/"+videoID.String()+"/comments", object{"body": "Дивіться a.com"}, &created)
	return a.queueCheck(t, "comment", created.ID,
		[]object{{"position": 0, "label": "comment", "kind": "text", "text": "Дивіться a.com", "imageUrl": nil}},
		[]object{finding(0, "max_links")})
}

func (c *client) queue(query string) pageBody[queueItemBody] {
	c.t.Helper()
	var page pageBody[queueItemBody]
	c.want(http.StatusOK, "GET", "/moderation/queue"+query, nil, &page)
	return page
}

func (c *client) decide(status int, q queued, outcome, reason string) {
	c.t.Helper()
	c.want(status, "POST", "/moderation/queue/"+q.check.String()+"/decision", object{"outcome": outcome, "reason": reason}, nil)
}

// state describes the check, the content and the number of audit entries, e.g.
// "review review 0".
func (a *testApp) state(t *testing.T, q queued) string {
	t.Helper()
	var state string
	err := a.pool.QueryRow(t.Context(), `
		SELECT concat_ws(' ', k.status, COALESCE(v.status, c.status, h.status, p.status),
		                 (SELECT count(*) FROM audit_log WHERE target_id = $2))
		FROM content_checks k
		LEFT JOIN videos v ON v.id = k.video_id
		LEFT JOIN comments c ON c.id = k.comment_id
		LEFT JOIN channels h ON h.id = k.channel_id
		LEFT JOIN playlists p ON p.id = k.playlist_id
		WHERE k.id = $1`, q.check, q.content.String()).Scan(&state)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func (a *testApp) wantState(t *testing.T, q queued, want string) {
	t.Helper()
	if got := a.state(t, q); got != want {
		t.Errorf("state = %q, want %q", got, want)
	}
}

func TestModerationAccess(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	q := app.queuedVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())
	moderator, _ := app.moderator(t)
	admin, _ := app.admin(t)

	decision := "/moderation/queue/" + q.check.String() + "/decision"
	for _, tc := range []struct {
		who    *client
		status int
	}{{app.client(t), http.StatusUnauthorized}, {viewer, http.StatusForbidden}, {owner, http.StatusForbidden}} {
		tc.who.want(tc.status, "GET", "/moderation/queue", nil, nil)
		tc.who.want(tc.status, "GET", "/moderation/stats", nil, nil)
		tc.who.want(tc.status, "POST", decision, object{"outcome": "allow"}, nil)
	}
	app.wantState(t, q, "review review 0")
	for _, who := range []*client{moderator, admin} {
		who.want(http.StatusOK, "GET", "/moderation/queue", nil, nil)
		who.want(http.StatusOK, "GET", "/moderation/stats", nil, nil)
	}
	admin.decide(http.StatusNoContent, q, "allow", "")
	app.wantState(t, q, "allowed published 1")
}

func TestModerationQueue(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	moderator, _ := app.moderator(t)
	if page := moderator.queue(""); page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
		t.Errorf("empty queue = %+v", page)
	}

	public := app.publishedVideo(t, owner)
	first := app.queuedVideo(t, owner)
	second := app.queuedComment(t, owner, public)
	unsent := app.queueCheck(t, "video", uuid.MustParse(app.processedVideo(t, owner)), nil, nil)

	// These are not in the queue: an old version, deleted content, a decided check.
	old := app.queuedComment(t, owner, public)
	owner.want(http.StatusAccepted, "PUT", "/comments/"+old.content.String(), object{"body": "Новий текст"}, nil)
	deleted := app.queuedVideo(t, owner)
	owner.want(http.StatusNoContent, "DELETE", "/studio/videos/"+deleted.content.String(), nil, nil)
	decided := app.queuedVideo(t, owner)
	moderator.decide(http.StatusNoContent, decided, "allow", "")

	app.moderation.set(func() { app.moderation.calls = nil })
	page := moderator.queue("")
	if calls := app.moderation.calls; len(calls) != 1 {
		t.Errorf("calls to the service = %v, want one for the whole page", calls)
	}
	ids := func(page pageBody[queueItemBody]) []uuid.UUID {
		found := []uuid.UUID{}
		for _, item := range page.Items {
			found = append(found, item.ID)
		}
		return found
	}
	if got := ids(page); !slices.Equal(got, []uuid.UUID{first.check, second.check, unsent.check}) {
		t.Fatalf("queue = %v", got)
	}

	item := page.Items[0]
	if item.ContentType != "video" || item.ContentID != first.content || item.VideoID == nil || *item.VideoID != first.content ||
		item.Author.DisplayName != "Тест" || item.Note != nil ||
		!slices.Equal(item.Texts, []labeledTextBody{{"title", "Перевірена назва"}}) ||
		!slices.Equal(item.FrameURLs, []string{"http://s3/frame"}) ||
		!slices.Equal(item.Findings, []findingBody{
			{"title", "rules", "stop_word", 1, "why", nil}, {"frame", "rules", "unchecked", 1, "why", nil},
		}) {
		t.Errorf("video = %+v", item)
	}
	if item = page.Items[1]; item.ContentType != "comment" || item.ContentID != second.content || item.VideoID == nil || *item.VideoID != public ||
		!slices.Equal(item.Texts, []labeledTextBody{{"comment", "Дивіться a.com"}}) || item.FrameURLs == nil {
		t.Errorf("comment = %+v", item)
	}
	if item = page.Items[2]; item.Note == nil || len(item.Texts) == 0 || item.Texts[0].Label != "title" ||
		item.Texts[0].Text == "" || item.Findings == nil || len(item.Findings) != 0 {
		t.Errorf("item without an external check = %+v", item)
	}

	if got := ids(moderator.queue("?category=max_links")); !slices.Equal(got, []uuid.UUID{second.check}) {
		t.Errorf("filtered queue = %v", got)
	}
	if got := ids(moderator.queue("?category=nothing")); len(got) != 0 {
		t.Errorf("unknown category = %v", got)
	}
	half := moderator.queue("?limit=2")
	if len(half.Items) != 2 || half.NextCursor == nil {
		t.Fatalf("first page = %+v", half)
	}
	rest := moderator.queue("?limit=2&cursor=" + *half.NextCursor)
	if got := ids(rest); !slices.Equal(got, []uuid.UUID{unsent.check}) || rest.NextCursor != nil {
		t.Errorf("second page = %v", got)
	}
	moderator.want(http.StatusBadRequest, "GET", "/moderation/queue?category=%00", nil, nil)
	moderator.want(http.StatusBadRequest, "GET", "/moderation/queue?cursor=abc", nil, nil)

	// The service has lost the check: the moderator still sees the text.
	app.moderation.set(func() { delete(app.moderation.checks, first.external) })
	if texts := moderator.queue("").Items[0].Texts; len(texts) == 0 || texts[0].Text == "Перевірена назва" {
		t.Errorf("texts = %+v, want the ones of the platform", texts)
	}
}

// The checks of the sound belong to the video: the moderator sees them in one item
// and decides about all of them at once.
func TestModerationQueueWithSound(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	moderator, _ := app.moderator(t)
	heard := func(word string, startMs int) object {
		f := finding(0, "stop_word")
		f["explanation"] = word
		f["speech"] = object{"phrase": "це " + word, "startMs": startMs, "endMs": startMs + 500, "isExact": false}
		return f
	}
	q := app.queueCheck(t, "video", uuid.MustParse(app.processedVideo(t, owner)), nil, []object{})
	var excerpts []uuid.UUID
	for start, findings := range map[int][]object{
		0:      {heard("казино", 1000), heard("казино", 58_500)},
		58_000: {heard("казино", 600)}, // the end of the first excerpt once more
		// The service has forgotten this one.
		116_000: nil,
	} {
		external := uuid.New()
		excerpts = append(excerpts, external)
		if findings != nil {
			app.moderation.set(func() {
				app.moderation.checks[external] = &storedCheck{ID: external, Verdict: "review", Findings: findings}
			})
		}
		if _, err := app.pool.Exec(t.Context(),
			"INSERT INTO audio_checks (check_id, start_ms, external_id, verdict, categories) VALUES ($1, $2, $3, 'review', '{stop_word}')",
			q.check, start, external); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.pool.Exec(t.Context(), "UPDATE content_checks SET is_platform_review = true WHERE id = $1", q.check); err != nil {
		t.Fatal(err)
	}

	item := moderator.queue("").Items[0]
	var starts []int64
	for _, f := range item.Findings {
		if f.Label != "audio" || f.Speech == nil || f.Speech.Phrase != "це казино" || f.Speech.IsExact == nil || *f.Speech.IsExact ||
			f.Speech.EndMs != f.Speech.StartMs+500 {
			t.Errorf("finding = %+v", f)
			continue
		}
		starts = append(starts, f.Speech.StartMs)
	}
	if !slices.Equal(starts, []int64{1000, 58_500}) {
		t.Errorf("times = %v", starts)
	}

	moderator.decide(http.StatusNoContent, q, "reject", "Реклама казино")
	app.wantState(t, q, "rejected rejected 1")
	for _, external := range excerpts {
		if c := app.moderation.checks[external]; c != nil && (c.Decision == nil || c.Decision.Outcome != "reject") {
			t.Errorf("decision about the sound = %+v", c.Decision)
		}
	}
	if app.moderation.checks[q.external].Decision != nil {
		t.Error("the clean check of the texts got a decision")
	}
}

func TestModerationDecision(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	moderator, modUser := app.moderator(t)
	public := app.publishedVideo(t, owner)

	rejected := app.queuedVideo(t, owner)
	for _, bad := range []struct{ outcome, reason, field string }{
		{"reject", " \n", "reason"}, {"reject", strings.Repeat("ї", 1001), "reason"}, {"review", "a", "outcome"},
	} {
		var got errorBody
		moderator.want(http.StatusBadRequest, "POST", "/moderation/queue/"+rejected.check.String()+"/decision",
			object{"outcome": bad.outcome, "reason": bad.reason}, &got)
		if got.Fields[bad.field] == "" {
			t.Errorf("%+v: fields = %v", bad, got.Fields)
		}
	}
	moderator.decide(http.StatusNoContent, rejected, "reject", "  Реклама казино ")
	app.wantState(t, rejected, "rejected rejected 1")
	if got := app.moderation.checks[rejected.external].Decision; *got != (storedDecision{"reject", "Реклама казино", modUser.ID.String()}) {
		t.Errorf("decision in the service = %+v", got)
	}
	var mine studioVideoBody
	owner.want(http.StatusOK, "GET", "/studio/videos/"+rejected.content.String(), nil, &mine)
	if mine.Status != video.StatusRejected || mine.Reason == nil || *mine.Reason != "Реклама казино" {
		t.Errorf("the author sees %+v", mine)
	}
	var actor uuid.UUID
	var action, targetType, outcome string
	if err := app.pool.QueryRow(t.Context(),
		"SELECT actor_id, action, target_type, details->>'outcome' FROM audit_log WHERE target_id = $1", rejected.content.String()).
		Scan(&actor, &action, &targetType, &outcome); err != nil {
		t.Fatal(err)
	}
	if actor != modUser.ID || action != "moderation.decide" || targetType != "video" || outcome != "reject" {
		t.Errorf("audit = %s %s %s %s", actor, action, targetType, outcome)
	}

	allowed := app.queuedComment(t, owner, public)
	moderator.decide(http.StatusNoContent, allowed, "allow", "")
	app.wantState(t, allowed, "allowed published 1")
	if got := listAllComments(app.client(t), public); len(got) != 1 {
		t.Errorf("a guest sees %v", got)
	}

	// The service has never seen this one.
	unsent := app.queueCheck(t, "video", uuid.MustParse(app.processedVideo(t, owner)), nil, nil)
	app.moderation.set(func() { app.moderation.calls = nil })
	moderator.decide(http.StatusNoContent, unsent, "allow", "Подивився сам")
	app.wantState(t, unsent, "allowed published 1")
	if len(app.moderation.calls) != 0 {
		t.Errorf("calls = %v, want none", app.moderation.calls)
	}

	moderator.decide(http.StatusConflict, rejected, "allow", "")
	app.wantState(t, rejected, "rejected rejected 1")
	moderator.decide(http.StatusNotFound, queued{check: uuid.New()}, "allow", "")
}

func TestModerationDecisionForChangedContent(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	moderator, _ := app.moderator(t)
	public := app.publishedVideo(t, owner)
	edit := func(q queued) {
		owner.want(http.StatusAccepted, "PUT", "/comments/"+q.content.String(), object{"body": "Новий текст"}, nil)
	}
	remove := func(q queued) { owner.want(http.StatusNoContent, "DELETE", "/comments/"+q.content.String(), nil, nil) }

	old, deleted := app.queuedComment(t, owner, public), app.queuedComment(t, owner, public)
	edit(old)
	remove(deleted)
	moderator.decide(http.StatusConflict, old, "allow", "")
	moderator.decide(http.StatusNotFound, deleted, "allow", "")
	app.wantState(t, old, "review moderation 0")
	for _, q := range []queued{old, deleted} {
		if app.moderation.checks[q.external].Decision != nil {
			t.Error("the service got a decision about content that is gone")
		}
	}

	// The author is faster while the service stores the decision.
	old, deleted = app.queuedComment(t, owner, public), app.queuedComment(t, owner, public)
	app.moderation.set(func() { app.moderation.decided = func() { edit(old) } })
	moderator.decide(http.StatusConflict, old, "allow", "")
	app.wantState(t, old, "review moderation 0")
	app.moderation.set(func() { app.moderation.decided = func() { remove(deleted) } })
	moderator.decide(http.StatusNotFound, deleted, "allow", "")
}

func TestModerationServiceFailure(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	moderator, _ := app.moderator(t)
	q := app.queuedVideo(t, owner)
	for _, status := range []int{400, 401, 403, 404, 429, 500, 503} {
		app.moderation.set(func() { app.moderation.status = status })
		if items := moderator.queue("").Items; len(items) != 1 || items[0].HasDetails || len(items[0].Texts) == 0 {
			t.Errorf("queue = %+v, want the texts of the platform", items)
		}
		var got errorBody
		moderator.want(http.StatusBadGateway, "POST", "/moderation/queue/"+q.check.String()+"/decision", object{"outcome": "allow"}, &got)
		if got.Error != moderation.ErrUnavailable.Error() {
			t.Errorf("error = %q, want no details", got.Error)
		}
		app.wantState(t, q, "review review 0")
	}
	moderator.want(http.StatusOK, "GET", "/moderation/stats", nil, nil)
	app.moderation.set(func() { app.moderation.status = 0 })
	moderator.decide(http.StatusNoContent, q, "allow", "")
	app.wantState(t, q, "allowed published 1")
}

// The service may lose its data, for example after a restore from an old backup.
func TestModerationDecisionForLostCheck(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	moderator, _ := app.moderator(t)
	q := app.queuedVideo(t, owner)
	app.moderation.set(func() { delete(app.moderation.checks, q.external) })

	if got := moderator.queue("").Items; len(got) != 1 || len(got[0].Texts) == 0 {
		t.Fatalf("queue = %+v, want the video with its texts", got)
	}
	moderator.decide(http.StatusNoContent, q, "allow", "")
	app.wantState(t, q, "allowed published 1")
}

func TestModerationWithoutService(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	q := app.queuedVideo(t, owner)
	srv := httptest.NewServer(withContract(t, NewRouter(Deps{
		Logger: app.logger, Identity: app.identity, Limiter: app.limiter, TrustedProxies: 1,
		Moderation: moderation.NewQueue(app.pool, app.files, nil, app.logger),
	})))
	t.Cleanup(srv.Close)
	app.url = srv.URL
	moderator, _ := app.moderator(t)
	if items := moderator.queue("").Items; len(items) != 1 || items[0].HasDetails {
		t.Errorf("queue = %+v, want one item without details", items)
	}
	moderator.decide(http.StatusBadGateway, q, "allow", "")
	app.wantState(t, q, "review review 0")
	moderator.want(http.StatusOK, "GET", "/moderation/stats", nil, nil)
}

func TestModerationRepeatAfterFailure(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	first, firstUser := app.moderator(t)
	second, secondUser := app.moderator(t)

	// The service stores the decision, and then the platform fails.
	fail := func(q queued, outcome, reason string) {
		t.Helper()
		app.moderation.set(func() {
			app.moderation.decided = func() {
				if _, err := app.pool.Exec(t.Context(), "ALTER TABLE audit_log RENAME TO broken"); err != nil {
					t.Error(err)
				}
			}
		})
		first.decide(http.StatusInternalServerError, q, outcome, reason)
		app.moderation.set(func() { app.moderation.decided = nil })
		if _, err := app.pool.Exec(t.Context(), "ALTER TABLE broken RENAME TO audit_log"); err != nil {
			t.Fatal(err)
		}
		app.wantState(t, q, "review review 0")
	}

	same := app.queuedVideo(t, owner)
	fail(same, "reject", "Реклама")
	first.decide(http.StatusNoContent, same, "reject", "Реклама")
	app.wantState(t, same, "rejected rejected 1")

	// Another moderator comes to the same item with another opinion.
	other := app.queuedVideo(t, owner)
	fail(other, "reject", "Реклама")
	second.decide(http.StatusConflict, other, "allow", "")
	app.wantState(t, other, "rejected rejected 1")
	var actor, appliedBy, reason string
	if err := app.pool.QueryRow(t.Context(), `
		SELECT a.actor_id, a.details->>'appliedBy', k.reason
		FROM audit_log a JOIN content_checks k ON k.id = $1 WHERE a.target_id = $2`, other.check, other.content.String()).
		Scan(&actor, &appliedBy, &reason); err != nil {
		t.Fatal(err)
	}
	if actor != firstUser.ID.String() || appliedBy != secondUser.ID.String() || reason != "Реклама" {
		t.Errorf("actor = %s, applied by %s, reason = %s", actor, appliedBy, reason)
	}
}

func TestModeratorsAtTheSameTime(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	first, _ := app.moderator(t)
	second, _ := app.moderator(t)
	for name, q := range map[string]queued{
		"with the service":    app.queuedVideo(t, owner),
		"without the service": app.queueCheck(t, "video", uuid.MustParse(app.processedVideo(t, owner)), nil, nil),
	} {
		t.Run(name, func(t *testing.T) {
			// Both decisions reach the service before any of them is applied.
			var ready sync.WaitGroup
			ready.Add(2)
			app.moderation.set(func() { app.moderation.decided = func() { ready.Done(); ready.Wait() } })
			var wg sync.WaitGroup
			var statuses [2]int
			path := "/moderation/queue/" + q.check.String() + "/decision"
			wg.Go(func() { statuses[0] = first.do("POST", path, object{"outcome": "allow"}, nil).StatusCode })
			wg.Go(func() {
				statuses[1] = second.do("POST", path, object{"outcome": "reject", "reason": "Реклама"}, nil).StatusCode
			})
			wg.Wait()
			// The status must belong to the moderator whose decision is applied.
			got := fmt.Sprint(statuses, " ", app.state(t, q))
			if got != "[204 409] allowed published 1" && got != "[409 204] rejected rejected 1" {
				t.Errorf("result = %s", got)
			}
		})
	}
}

func TestModerationStats(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	moderator, _ := app.moderator(t)
	public := app.publishedVideo(t, owner)
	add := func(status string, daysAgo int, categories ...string) {
		t.Helper()
		var id uuid.UUID
		if err := app.pool.QueryRow(t.Context(), `INSERT INTO comments (video_id, author_id, body, status)
			SELECT $1, owner_id, 'a', $2 FROM channels LIMIT 1 RETURNING id`, public, string(comment.StatusPublished)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := app.pool.Exec(t.Context(), `
			INSERT INTO content_checks (comment_id, content_version, status, reason, categories, created_at, decided_at)
			VALUES ($1, 1, $2, 'a', $3, now() - make_interval(days => $4), now() - make_interval(days => $4))`,
			id, status, append([]string{}, categories...), daysAgo); err != nil {
			t.Fatal(err)
		}
	}
	add("allowed", 1)
	add("allowed", 10)
	add("rejected", 1, "stop_word")
	add("rejected", 40, "stop_word")
	moderator.decide(http.StatusNoContent, app.queuedVideo(t, owner), "reject", "Реклама")
	moderator.decide(http.StatusNoContent, app.queuedComment(t, owner, public), "allow", "")
	app.queuedComment(t, owner, public)

	for query, want := range map[string]moderationStatsBody{
		"":         {Days: 7, Allowed: 1, Rejected: 1, Escalated: 3, Confirmed: 1, Dismissed: 1},
		"?days=30": {Days: 30, Allowed: 2, Rejected: 1, Escalated: 3, Confirmed: 1, Dismissed: 1},
	} {
		var got moderationStatsBody
		moderator.want(http.StatusOK, "GET", "/moderation/stats"+query, nil, &got)
		categories := map[string]int64{}
		for _, c := range got.Categories {
			categories[c.Category] = c.Checks
		}
		if !maps.Equal(categories, map[string]int64{"stop_word": 2, "max_links": 2, "unchecked": 1}) {
			t.Errorf("%q: categories = %v", query, categories)
		}
		got.Categories = nil
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%q: stats = %+v, want %+v", query, got, want)
		}
	}
	moderator.want(http.StatusBadRequest, "GET", "/moderation/stats?days=8", nil, nil)
}
