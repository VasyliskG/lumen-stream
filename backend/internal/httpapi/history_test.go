package httpapi

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const testDurationMs = 60_000

// watchVideo creates a published video of one minute.
func (a *testApp) watchVideo(t *testing.T, owner *client) uuid.UUID {
	t.Helper()
	id := a.newVideo(t, owner).ID
	a.setStatus(t, id, video.StatusPublished)
	if _, err := a.pool.Exec(t.Context(), "UPDATE videos SET duration_ms = $2 WHERE id = $1", id, testDurationMs); err != nil {
		t.Fatal(err)
	}
	return id
}

// rewind makes everything that was watched so far older.
func (a *testApp) rewind(t *testing.T, seconds int) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(),
		"UPDATE watch_events SET created_at = created_at - make_interval(secs => $1::integer)", seconds); err != nil {
		t.Fatal(err)
	}
}

func (c *client) watch(status int, videoID, viewID uuid.UUID, kind string, positionMs int64) {
	c.t.Helper()
	c.want(status, "POST", "/videos/"+videoID.String()+"/watch-events",
		object{"viewId": viewID, "kind": kind, "positionMs": positionMs}, nil)
}

func (c *client) wantVideo(id uuid.UUID, views int64, resumeAtMs int32) {
	c.t.Helper()
	var v videoBody
	c.want(http.StatusOK, "GET", "/videos/"+id.String(), nil, &v)
	var resume int32
	if v.ResumeAtMs != nil {
		resume = *v.ResumeAtMs
	}
	if v.ViewCount != views || resume != resumeAtMs {
		c.t.Fatalf("viewCount = %d, resumeAtMs = %d, want %d, %d", v.ViewCount, resume, views, resumeAtMs)
	}
}

func (c *client) history(query string) pageBody[historyItemBody] {
	c.t.Helper()
	var p pageBody[historyItemBody]
	c.want(http.StatusOK, "GET", "/history"+query, nil, &p)
	return p
}

func (c *client) wantHistory(want ...uuid.UUID) {
	c.t.Helper()
	got := []uuid.UUID{}
	for _, item := range c.history("").Items {
		got = append(got, item.Video.ID)
	}
	if !slices.Equal(got, want) {
		c.t.Fatalf("history = %v, want %v", got, want)
	}
}

func TestViewIsCountedOncePerDay(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.watchVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())
	const ok = http.StatusNoContent

	view := uuid.New()
	viewer.watch(ok, id, view, "start", 0)
	viewer.watch(ok, id, view, "progress", 3_000)
	viewer.wantVideo(id, 0, 3_000)
	// A jump forward is not watching.
	viewer.watch(ok, id, view, "progress", 30_000)
	viewer.wantVideo(id, 0, 30_000)
	// Neither is a long pause.
	app.rewind(t, 10)
	viewer.watch(ok, id, view, "progress", 4_000)
	viewer.wantVideo(id, 0, 4_000)

	viewer.watch(ok, id, view, "progress", 10_000)
	viewer.wantVideo(id, 1, 10_000)
	viewer.watch(ok, id, view, "progress", 20_000)
	viewer.wantVideo(id, 1, 20_000)

	// A repeated event changes neither the position nor the counter.
	viewer.watch(ok, id, view, "progress", 10_000)
	viewer.wantVideo(id, 1, 20_000)

	// The end counts at once, but the day is not over.
	viewer.watch(ok, id, view, "finish", testDurationMs)
	viewer.wantVideo(id, 1, 0)
	viewer.watch(ok, id, uuid.New(), "finish", testDurationMs)
	viewer.wantVideo(id, 1, 0)

	// Clearing the history does not give a second view.
	viewer.want(ok, "DELETE", "/history", nil, nil)
	viewer.watch(ok, id, uuid.New(), "finish", testDurationMs)
	viewer.wantVideo(id, 1, 0)

	app.rewind(t, 24*60*60)
	viewer.watch(ok, id, uuid.New(), "finish", testDurationMs)
	viewer.wantVideo(id, 2, 0)

	other := app.client(t)
	other.register(newEmail())
	other.watch(ok, id, uuid.New(), "finish", testDurationMs)
	other.wantVideo(id, 3, 0)
}

func TestWatchProgress(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.watchVideo(t, owner)
	second := app.watchVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())
	const ok = http.StatusNoContent

	view := uuid.New()
	viewer.watch(ok, id, view, "start", 0)
	viewer.watch(ok, id, view, "finish", testDurationMs+40)
	item := viewer.history("").Items[0]
	if item.PositionMs != testDurationMs || !item.IsFinished {
		t.Fatalf("item = %+v, want a finished video that ends at its duration", item)
	}
	// This event was sent before the end but came after it.
	viewer.watch(ok, id, view, "progress", 59_000)
	viewer.wantVideo(id, 1, 0)

	// Watching again starts a new view.
	viewer.watch(ok, id, uuid.New(), "progress", 5_000)
	viewer.wantVideo(id, 1, 5_000)

	// The same id of a view for another video or user is another view.
	viewer.watch(ok, second, view, "start", 0)
	owner.watch(ok, id, view, "start", 0)
	viewer.wantHistory(second, id)
	owner.wantHistory(id)

	path := "/videos/" + id.String() + "/watch-events"
	for field, body := range map[string]object{
		"viewId":     {"kind": "start", "positionMs": 0},
		"kind":       {"viewId": view, "kind": "stop", "positionMs": 0},
		"positionMs": {"viewId": view, "kind": "start", "positionMs": -1},
	} {
		var e errorBody
		viewer.want(http.StatusBadRequest, "POST", path, body, &e)
		if len(e.Fields) != 1 || e.Fields[field] == "" {
			t.Errorf("fields = %v, want only %s", e.Fields, field)
		}
	}
	viewer.want(http.StatusBadRequest, "POST", path, object{"viewId": view, "kind": "start"}, nil)
}

func TestParallelWatchEvents(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.watchVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())

	// Half of the requests repeat one event, the others are views in other tabs.
	const requests = 20
	same := uuid.New()
	codes := make(chan int, requests)
	var wg sync.WaitGroup
	for i := range requests {
		view := same
		if i%2 == 0 {
			view = uuid.New()
		}
		wg.Go(func() {
			codes <- viewer.do("POST", "/videos/"+id.String()+"/watch-events",
				object{"viewId": view, "kind": "finish", "positionMs": testDurationMs}, nil).StatusCode
		})
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusNoContent {
			t.Errorf("status = %d, want %d", code, http.StatusNoContent)
		}
	}
	viewer.wantVideo(id, 1, 0)
	var events int
	if err := app.pool.QueryRow(t.Context(), "SELECT count(*) FROM watch_events").Scan(&events); err != nil {
		t.Fatal(err)
	}
	if want := requests/2 + 1; events != want {
		t.Errorf("events = %d, want %d", events, want)
	}
}

func TestWatchEventAccess(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.watchVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())
	moderator := app.client(t)
	user := moderator.register(newEmail())
	if _, err := app.identity.GrantRole(t.Context(), user.Email, identity.RoleModerator); err != nil {
		t.Fatal(err)
	}
	guest := app.client(t)
	const ok, hidden = http.StatusNoContent, http.StatusNotFound

	guest.watch(http.StatusUnauthorized, id, uuid.New(), "start", 0)
	guest.want(http.StatusUnauthorized, "GET", "/history", nil, nil)
	guest.want(http.StatusUnauthorized, "DELETE", "/history", nil, nil)
	guest.want(http.StatusUnauthorized, "DELETE", "/history/"+id.String(), nil, nil)
	viewer.watch(hidden, uuid.New(), uuid.New(), "start", 0)

	app.setStatus(t, id, video.StatusModeration)
	viewer.watch(hidden, id, uuid.New(), "finish", 1000)
	// Those who check the video before the publication are not its audience.
	owner.watch(ok, id, uuid.New(), "finish", 1000)
	moderator.watch(ok, id, uuid.New(), "finish", 1000)
	owner.wantVideo(id, 0, 0)

	app.setStatus(t, id, video.StatusProcessing)
	owner.watch(hidden, id, uuid.New(), "start", 0)
}

func TestHistory(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	a, b, c := app.watchVideo(t, owner), app.watchVideo(t, owner), app.watchVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())
	other := app.client(t)
	other.register(newEmail())
	const ok = http.StatusNoContent

	viewer.wantHistory()
	for _, id := range []uuid.UUID{a, b, c, a} {
		viewer.watch(ok, id, uuid.New(), "progress", 7_000)
	}
	other.watch(ok, a, uuid.New(), "progress", 9_000)
	viewer.wantHistory(a, c, b)

	first := viewer.history("?limit=2")
	if len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page = %+v", first)
	}
	if got := first.Items[0]; got.PositionMs != 7_000 || got.IsFinished || got.Video.DurationMs != testDurationMs {
		t.Errorf("item = %+v", got)
	}
	rest := viewer.history("?limit=2&cursor=" + *first.NextCursor)
	if len(rest.Items) != 1 || rest.Items[0].Video.ID != b || rest.NextCursor != nil {
		t.Fatalf("second page = %+v", rest)
	}

	// A hidden video looks like one that was never watched.
	app.setStatus(t, c, video.StatusRejected)
	viewer.wantHistory(a, b)
	viewer.want(http.StatusNotFound, "DELETE", "/history/"+c.String(), nil, nil)

	viewer.want(ok, "DELETE", "/history/"+a.String(), nil, nil)
	viewer.want(http.StatusNotFound, "DELETE", "/history/"+a.String(), nil, nil)
	viewer.wantHistory(b)
	viewer.wantVideo(a, 0, 0)
	other.wantHistory(a)

	owner.want(ok, "DELETE", "/studio/videos/"+b.String(), nil, nil)
	viewer.wantHistory()

	// Clearing also forgets the hidden video.
	viewer.want(ok, "DELETE", "/history", nil, nil)
	app.setStatus(t, c, video.StatusPublished)
	viewer.wantHistory()
	other.wantHistory(a)
}

func TestWatchEventRateLimit(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.watchVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())
	view := uuid.New()
	for i := range watchEventLimit.Max {
		viewer.watch(http.StatusNoContent, id, view, "progress", i)
	}
	viewer.watch(http.StatusTooManyRequests, id, view, "progress", 1_000)
	owner.watch(http.StatusNoContent, id, view, "progress", 1_000)
}
