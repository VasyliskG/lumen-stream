package httpapi

import (
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/migrations"
)

// viewerIDs adds users without the slow registration.
func (a *testApp) viewerIDs(t *testing.T, n int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.New()
		a.exec(t, "INSERT INTO users (id, email, password_hash, display_name) VALUES ($1, $2, '-', 'Глядач')", ids[i], newEmail())
	}
	return ids
}

func (a *testApp) setSource(t *testing.T, videoID uuid.UUID, viewers []uuid.UUID, source string) {
	t.Helper()
	a.exec(t, "UPDATE watch_events SET source = $1 WHERE video_id = $2 AND user_id = ANY ($3) AND is_counted", source, videoID, viewers)
}

func value[T any](t *testing.T, name string, p *T) T {
	t.Helper()
	if p == nil {
		t.Fatalf("%s is hidden", name)
	}
	return *p
}

// The numbers here are counted by hand. The videos last a minute.
func TestChannelAnalytics(t *testing.T) {
	app := newTestApp(t)
	author, channel := app.author(t)
	long, short := app.watchVideo(t, author), app.watchVideo(t, author)
	app.exec(t, "UPDATE videos SET is_short = true WHERE id = $1", short)
	app.exec(t, "UPDATE channels SET created_at = now() - interval '30 days'")
	people := app.viewerIDs(t, 10)
	start := time.Now().Add(-3 * time.Hour)

	// The first five know the channel, two of them watch the whole video: 2 * 60 s.
	for _, id := range people[:5] {
		app.addViewing(t, id, long, start.AddDate(0, 0, -8), played{"finish", 0, 60, true})
	}
	whole := []played{{"start", 0, 0, false}, {"progress", 20, 20, true}, {"progress", 40, 40, false}, {"finish", 60, 60, false}}
	half := []played{{"start", 0, 0, false}, {"progress", 15, 15, true}, {"progress", 30, 30, false}}
	for i, id := range people[:6] {
		app.addViewing(t, id, long, start, [][]played{half, whole}[min(i/4, 1)]...)
	}
	// Five others watch a half of the short one: 5 * 30 s.
	for _, id := range people[5:] {
		app.addViewing(t, id, short, start.Add(time.Hour), half...)
	}
	app.setSource(t, long, people[:6], "home")
	app.setSource(t, short, people[5:], "shorts")
	// Subscribed before the view, after the view, and came and left.
	for i, hours := range []int{-24, 1, 2} {
		app.exec(t, "INSERT INTO subscription_events (channel_id, user_id, has_joined, created_at) VALUES ($1, $2, true, $3)",
			channel.ID, people[i], start.Add(time.Duration(hours)*time.Hour))
	}
	app.exec(t, "INSERT INTO subscription_events (channel_id, user_id, has_joined) VALUES ($1, $2, false)", channel.ID, people[2])

	got := author.channelStats()
	if got.Current.Views != 11 || got.Current.Viewers != 10 || *got.Current.WatchedMinutes != 7 { // 4*30 + 2*60 + 5*30 = 390 s
		t.Errorf("current = %+v, want 11 views of 10 viewers and 7 minutes", got.Current)
	}
	if len(got.Sources) != 2 || got.Sources[0].Source != "home" || value(t, "home", got.Sources[0].Views) != 6 ||
		got.Sources[1].Source != "shorts" || value(t, "shorts", got.Sources[1].Views) != 5 {
		t.Errorf("sources = %+v, want 6 from home and 5 from shorts", got.Sources)
	}
	if n, r := value(t, "new", got.Audience.NewViewers), value(t, "returning", got.Audience.ReturningViewers); n != 5 || r != 5 {
		t.Errorf("viewers = %d new and %d returning, want 5 and 5", n, r)
	}
	if got.Audience.SubscriberShare != nil {
		t.Errorf("subscriberShare = %v tells about one subscriber", *got.Audience.SubscriberShare)
	}
	if s := got.Subscribers; s.Joined != 3 || value(t, "left", s.Left) != 1 || s.LeftCountedFrom == nil {
		t.Errorf("subscribers = %+v, want 3 joined, 1 left and a warning", s)
	}
	regular, shorts := value(t, "regular", got.Formats.Regular.Watching), value(t, "short", got.Formats.Short.Watching)
	if got.Formats.Regular.Views != 6 || regular.AverageWatchedMs != 40_000 || math.Abs(regular.FinishedShare-2.0/6) > 1e-9 {
		t.Errorf("regular = %+v, want 40 s and a third finished", regular)
	}
	if got.Formats.Short.Views != 5 || shorts.AverageWatchedMs != 30_000 || shorts.AverageShare != 0.5 || shorts.FinishedShare != 0 {
		t.Errorf("short = %+v, want 30 s, a half", shorts)
	}
	if len(got.Videos) != 2 {
		t.Fatalf("videos = %+v, want 2", got.Videos)
	}
	for _, v := range got.Videos {
		want := map[uuid.UUID][2]int64{long: {6, 2}, short: {5, 0}}[v.ID]
		if v.Views != want[0] || value(t, "newSubscribers", v.NewSubscribers) != want[1] {
			t.Errorf("video = %+v, want %d views and %d subscriptions", v, want[0], want[1])
		}
	}

	// With one person from the search the source is hidden, and so is the next smallest one.
	app.addViewing(t, app.viewerIDs(t, 1)[0], long, start, half...)
	app.exec(t, "UPDATE watch_events SET source = 'search' WHERE source IS NULL AND is_counted AND created_at > $1", start.Add(-time.Hour))
	hidden := author.channelStats().Sources
	if len(hidden) != 3 || hidden[0].Views == nil || hidden[1].Views != nil || hidden[2].Views != nil {
		t.Errorf("sources = %+v, want only home with a number", hidden)
	}

	// All time has the old views too, and nothing to compare with.
	var all channelStatsBody
	author.want(http.StatusOK, "GET", "/studio/stats?allTime=true&timezone=UTC", nil, &all)
	if all.Current.Views != 17 || all.Previous != nil || len(all.Daily) != 31 || all.Audience.NewViewers != nil {
		t.Errorf("all time = %+v with %d days, want 17 views in 31 days", all.Current, len(all.Daily))
	}
	// An own period of one day.
	day := start.AddDate(0, 0, -8).UTC().Format(time.DateOnly)
	var one channelStatsBody
	author.want(http.StatusOK, "GET", "/studio/stats?timezone=UTC&from="+day+"&to="+day, nil, &one)
	if one.Current.Views != 5 || len(one.Daily) != 1 || one.Daily[0].Date != day || one.Subscribers.Left != nil {
		t.Errorf("one day = %+v, %+v, want 5 views and unknown leavers", one.Current, one.Subscribers)
	}
}

func TestVideoAnalytics(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	oldest, older, id := app.watchVideo(t, author), app.watchVideo(t, author), app.watchVideo(t, author)
	now := time.Now()
	for video, days := range map[uuid.UUID]int{oldest: 30, older: 20, id: 2} {
		app.exec(t, "UPDATE videos SET published_at = $2 WHERE id = $1", video, now.AddDate(0, 0, -days))
	}
	app.exec(t, "UPDATE videos SET duration_ms = 120000 WHERE id = $1", older)
	people := app.viewerIDs(t, 6)
	finish := played{"finish", 0, 60, true}
	// The first day: 2 and 4 views. The next one and the fifth day: 1 and 1.
	for i, hours := range []int{1, 23, 25, 5 * 24} {
		app.addViewing(t, people[i], oldest, now.AddDate(0, 0, -30).Add(time.Duration(hours)*time.Hour), finish)
	}
	for i := range 4 {
		app.addViewing(t, people[i], older, now.AddDate(0, 0, -20).Add(time.Hour), finish)
	}
	// The new one: 5 views in the first day, 1 in the second.
	for i, viewer := range people {
		at := now.AddDate(0, 0, -2).Add(time.Hour)
		if i == 5 {
			at = at.AddDate(0, 0, 1)
		}
		app.addViewing(t, viewer, id, at, played{"start", 0, 0, false}, played{"progress", 30, 30, true})
	}
	got := author.videoStats(id)
	day, week := value(t, "firstDay", got.FirstDay), value(t, "firstWeek", got.FirstWeek)
	if day.Views != 5 || !day.IsOver || value(t, "usual day", day.UsualViews) != 3 || day.ComparedVideos != 2 {
		t.Errorf("firstDay = %+v, want 5 views and 3 usually", day)
	}
	// The video is two days old, so the view on the fifth day of the oldest one is too late.
	if week.Views != 6 || week.IsOver || value(t, "usual week", week.UsualViews) != 3.5 {
		t.Errorf("firstWeek = %+v, want 6 views so far and 3.5 usually", week)
	}
	if got.Retention == nil || got.Retention[0].ChannelShare != nil {
		t.Errorf("retention = %+v, want no comparison with nobody", got.Retention)
	}

	// Five people watch a half of a video that is twice as long: until 1:00 of 2:00.
	for _, viewer := range people[:5] {
		app.addViewing(t, viewer, older, now.Add(-time.Hour), played{"start", 0, 0, false}, played{"progress", 60, 60, true})
	}
	for _, p := range author.videoStats(id).Retention {
		want := 1.0
		if p.PositionMs > 30_000 {
			want = 0
		}
		if p.Share != want || value(t, "channelShare", p.ChannelShare) != want {
			t.Errorf("at %d ms: %v, the channel %v, want %v", p.PositionMs, p.Share, *p.ChannelShare, want)
		}
	}
	if first := author.videoStats(oldest).FirstDay; first.UsualViews != nil || first.ComparedVideos != 0 {
		t.Errorf("the first video is compared: %+v", first)
	}
}

func TestSourceOfAView(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	id := app.watchVideo(t, author)
	send := func(c *client, status int, kind string, position int, extra object) {
		t.Helper()
		body := object{"viewId": uuid.New(), "kind": kind, "positionMs": position}
		for key, v := range extra {
			body[key] = v
		}
		c.want(status, "POST", "/videos/"+id.String()+"/watch-events", body, nil)
	}
	people := make([]*client, 5)
	for i := range people {
		people[i] = app.client(t)
		people[i].register(newEmail())
	}
	for _, wrong := range []object{
		{"source": "tv"}, {"source": ""}, {"searchQuery": "говерла"}, {"source": "home", "searchQuery": "говерла"},
		{"source": "search", "searchQuery": strings.Repeat("а", 201)},
	} {
		send(people[0], http.StatusBadRequest, "finish", testDurationMs, wrong)
	}
	// Four people are not enough.
	queries := []string{"Говерла взимку", "  говерла   ВЗИМКУ ", "говерла\tвзимку", "ГОВЕРЛА взимку", "говерла взимку"}
	for i, viewer := range people[:4] {
		send(viewer, http.StatusNoContent, "start", 0, object{"source": "search", "searchQuery": queries[i]})
		send(viewer, http.StatusNoContent, "finish", testDurationMs, object{"source": "search", "searchQuery": queries[i]})
	}
	send(people[0], http.StatusNoContent, "finish", testDurationMs, object{"source": "home"}) // not counted
	if got := author.videoStats(id).SearchQueries; len(got) != 0 {
		t.Errorf("searchQueries = %v, want none for four people", got)
	}
	send(people[4], http.StatusNoContent, "finish", testDurationMs, object{"source": "search", "searchQuery": queries[4]})
	if got := author.videoStats(id).SearchQueries; !slices.Equal(got, []searchQueryBody{{"говерла взимку", 5}}) {
		t.Errorf("searchQueries = %v, want one text with 5 views", got)
	}
	var saved int
	if err := app.pool.QueryRow(t.Context(), "SELECT count(*) FROM watch_events WHERE source IS NOT NULL").Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if saved != 5 {
		t.Errorf("%d events have a source, want only the 5 counted ones", saved)
	}
}

func TestUnsubscribingIsRecordedOnce(t *testing.T) {
	app := newTestApp(t)
	author, channel := app.author(t)
	viewer := app.client(t)
	viewer.register(newEmail())
	path := "/channels/" + channel.ID.String() + "/subscription"
	for _, method := range []string{"DELETE", "PUT", "PUT", "DELETE", "DELETE", "PUT"} {
		viewer.want(http.StatusNoContent, method, path, nil, nil)
	}
	got := author.channelStats()
	if s := got.Subscribers; s.Joined != 2 || value(t, "left", s.Left) != 1 || s.LeftCountedFrom != nil {
		t.Errorf("subscribers = %+v, want 2 joined and 1 left of a channel that knows everything", s)
	}
	if got.Current.NewSubscribers != 1 {
		t.Errorf("newSubscribers = %d, want 1", got.Current.NewSubscribers)
	}
}

func TestPeriodsThatContradict(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	for _, query := range []string{
		"allTime=false", "allTime=true&days=7", "allTime=true&from=2026-01-01&to=2026-01-02",
		"days=7&from=2026-01-01&to=2026-01-02", "from=2026-01-01", "to=2026-01-01", "from=2026-01-02&to=2026-01-01",
		"from=2026-01-01&to=9999-01-01", "from=0001-01-01&to=2026-01-01",
	} {
		author.want(http.StatusBadRequest, "GET", "/studio/stats?timezone=UTC&"+query, nil, nil)
	}
}

func TestAnalyticsMigrationKeepsOldData(t *testing.T) {
	pool := testenv.Database(t)
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 20); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `
		WITH people AS (INSERT INTO users (email, password_hash, display_name)
			VALUES ('a@example.com', '-', 'Автор'), ('b@example.com', '-', 'Глядач') RETURNING id, email),
		channel AS (INSERT INTO channels (owner_id, handle, title, created_at)
			SELECT id, 'old', 'Old', now() - interval '9 days' FROM people WHERE email = 'a@example.com' RETURNING id)
		INSERT INTO subscriptions (user_id, channel_id, created_at)
		SELECT p.id, c.id, now() - interval '5 days' FROM people p, channel c WHERE p.email = 'b@example.com'`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	var isRight bool
	if err := pool.QueryRow(t.Context(), `
		SELECT e.has_joined AND e.created_at = s.created_at AND c.leavers_known_since > c.created_at + interval '8 days'
		FROM subscription_events e JOIN subscriptions s USING (user_id, channel_id) JOIN channels c ON c.id = s.channel_id`,
	).Scan(&isRight); err != nil || !isRight {
		t.Errorf("the old subscription is wrong in the log: %v", err)
	}
}
