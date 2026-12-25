package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// feedPage returns the titles with their sources, e.g. "Гори popular".
func (c *client) feedPage(cursor string, limit int) (titles []string, next *string) {
	c.t.Helper()
	var body pageBody[feedItemBody]
	query := url.Values{"limit": {fmt.Sprint(limit)}, "cursor": {cursor}}
	c.want(http.StatusOK, "GET", "/feed?"+query.Encode(), nil, &body)
	titles = []string{}
	for _, item := range body.Items {
		titles = append(titles, item.Video.Title+" "+string(item.Source))
	}
	return titles, body.NextCursor
}

func (c *client) feed() []string {
	c.t.Helper()
	titles, _ := c.feedPage("", 100)
	return titles
}

func (c *client) like(id uuid.UUID) {
	c.t.Helper()
	c.want(http.StatusNoContent, "PUT", "/videos/"+id.String()+"/like", nil, nil)
}

// old is a time when a video is no longer new.
func old() time.Time {
	return time.Now().UTC().AddDate(0, 0, -60)
}

func (c *client) wantFeed(name string, want ...string) {
	c.t.Helper()
	if got := c.feed(); !slices.Equal(got, want) {
		c.t.Errorf("%s: feed = %q, want %q", name, got, want)
	}
}

func TestFeedColdStart(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	add := func(title string, category int16, views int64, at time.Time) uuid.UUID {
		owner, _ := app.author(t)
		return app.publish(t, owner, published{title: title, category: category, views: views, at: at})
	}
	liked := add("Нещодавно вподобане", first, 1, old())
	before := add("Вподобане давно", first, 2, old())
	add("Переглядають", first, 900, old())
	add("Улюблена тема", first+1, 0, old())
	add("Ніхто не бачив", first, 0, old().Add(-time.Hour))
	add("Щойно додане", first, 0, time.Now().UTC())
	app.newVideo(t, func() *client { c, _ := app.author(t); return c }()) // hidden
	for i := range 3 {
		fan := app.client(t).register(newEmail())
		app.exec(t, "INSERT INTO likes (user_id, video_id, created_at) VALUES ($1, $2, now() - interval '40 days')", fan.ID, before)
		if i == 0 {
			app.exec(t, "INSERT INTO likes (user_id, video_id) VALUES ($1, $2)", fan.ID, liked)
		}
	}

	app.client(t).wantFeed("a guest", "Нещодавно вподобане popular", "Вподобане давно popular", "Переглядають popular",
		"Щойно додане popular", "Улюблена тема popular", "Ніхто не бачив popular")
	newcomer := app.client(t)
	newcomer.register(newEmail())
	newcomer.want(http.StatusNoContent, "PUT", "/me/categories", object{"categoryIds": []int16{first + 1}}, nil)
	if got := newcomer.feed(); got[0] != "Улюблена тема popular" || len(got) != 6 {
		t.Errorf("with a favourite category: %q", got)
	}
}

func TestFeedNewVideos(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	for i := range 12 {
		owner, _ := app.author(t)
		app.publish(t, owner, published{title: fmt.Sprint("Старе ", i), category: first, views: 100, at: old()})
	}
	owner, _ := app.author(t)
	app.publish(t, owner, published{title: "Нове чуже", category: first + 1, at: time.Now().UTC()})
	owner, _ = app.author(t)
	app.publish(t, owner, published{title: "Нове своє", category: first + 2, at: time.Now().UTC().Add(-time.Hour)})

	if got := app.client(t).feed(); got[7] != "Нове чуже new" {
		t.Errorf("a guest: %q, want the newest video at place 8", got)
	}
	viewer := app.client(t)
	viewer.register(newEmail())
	viewer.want(http.StatusNoContent, "PUT", "/me/categories", object{"categoryIds": []int16{first + 2, first}}, nil)
	if got := viewer.feed(); got[7] != "Нове своє content" {
		t.Errorf("the new video of the favourite category is not at place 8: %q", got)
	}
}

func TestFeedFollowsVotes(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	add := func(title string, category int16, tags ...string) uuid.UUID {
		owner, _ := app.author(t)
		return app.publish(t, owner, published{title: title, category: category, tags: tags, at: old()})
	}
	mountain := add("Гори", first, "гори")
	add("Ще гори", first, "гори")
	game := add("Гра", first+1, "гра")
	add("Ще гра", first+1, "гра")
	common := add("Разом із грою", first+2)
	add("Окреме", first+3)
	for range 40 {
		fan := app.client(t).register(newEmail())
		app.exec(t, "INSERT INTO likes (user_id, video_id) VALUES ($1, $2), ($1, $3)", fan.ID, game, common)
	}
	app.updateSimilar(t)

	hiker, player := app.client(t), app.client(t)
	hikerUser := hiker.register(newEmail())
	player.register(newEmail())
	hiker.like(mountain)
	player.like(game)
	// The catalog in memory is from before the next likes; votes are always read.
	if got := hiker.feed(); got[0] != "Ще гори content" || slices.Contains(got, "Гори content") || len(got) != 5 {
		t.Errorf("likes mountains: %q", got)
	}
	if got := player.feed(); !slices.Equal(got[:2], []string{"Разом із грою item_based", "Ще гра content"}) {
		t.Errorf("likes games: %q", got)
	}

	hiker.like(game)
	if got := hiker.feed(); got[0] != "Разом із грою item_based" && got[0] != "Ще гори content" ||
		!slices.Contains(got[:3], "Разом із грою item_based") {
		t.Errorf("after one more like: %q", got)
	}
	hiker.want(http.StatusNoContent, "DELETE", "/videos/"+game.String()+"/like", nil, nil)
	if got := hiker.feed(); got[0] != "Ще гори content" || !slices.Contains(got, "Гра popular") {
		t.Errorf("after the like is taken back: %q", got)
	}

	// Less than a half is not a vote, so the video stays. More than a half hides it.
	app.exec(t, "INSERT INTO watch_progress (user_id, video_id, position_ms) VALUES ($1, $2, 400)", hikerUser.ID, common)
	if got := hiker.feed(); !slices.Contains(got, "Разом із грою popular") {
		t.Errorf("a video watched for less than a half is gone: %q", got)
	}
	app.exec(t, "UPDATE watch_progress SET position_ms = 1000, is_finished = true WHERE user_id = $1", hikerUser.ID)
	if got := hiker.feed(); slices.ContainsFunc(got, func(s string) bool { return s[:len("Разом")] == "Разом" }) {
		t.Errorf("a finished video is still here: %q", got)
	}
}

func TestFeedLikeOfUncountedVideo(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	var liked uuid.UUID
	for i, title := range []string{"Вподобане", "Той самий тег", "Інше"} {
		owner, _ := app.author(t)
		tags := []string{"спільний"}
		if title == "Інше" {
			tags = nil
		}
		id := app.publish(t, owner, published{title: title, category: first + int16(i), tags: tags, at: old()})
		if i == 0 {
			liked = id
		}
	}
	viewer := app.client(t)
	viewer.register(newEmail())
	viewer.like(liked)
	viewer.wantFeed("before the worker has counted", "Той самий тег content", "Інше popular")
}

func TestFeedPages(t *testing.T) {
	app := newTestApp(t)
	var ids []uuid.UUID
	var owner *client
	for i := range 23 {
		if i%5 == 0 { // one author may add only a few videos at a time
			owner, _ = app.author(t)
		}
		ids = append(ids, app.publish(t, owner, published{
			title: fmt.Sprint(i), category: app.categoryID(t) + int16(i%3), views: int64(100 - i), at: old()}))
	}
	own, _ := app.author(t)
	app.publish(t, own, published{title: "Чуже", category: app.categoryID(t), at: old()})
	if got := own.feed(); len(got) != 23 || slices.Contains(got, "Чуже popular") {
		t.Errorf("own video in the feed: %q", got)
	}

	viewer := app.client(t)
	viewer.register(newEmail())
	titles, next := viewer.feedPage("", 5)
	if next == nil {
		t.Fatal("no second page")
	}
	firstCursor := *next
	for step := 0; next != nil; step++ {
		switch step {
		case 0: // a like changes the feed, but not the one that is open
			viewer.like(ids[20])
		case 1: // a hidden video disappears, the others keep their places
			app.setStatus(t, ids[21], video.StatusRejected)
		}
		var more []string
		more, next = viewer.feedPage(*next, 5)
		titles = append(titles, more...)
	}
	seen := map[string]bool{}
	for _, title := range titles {
		if seen[title] {
			t.Errorf("%q is repeated", title)
		}
		seen[title] = true
	}
	if len(titles) != 23 || seen["21 popular"] || !seen["20 popular"] {
		t.Errorf("%d videos, want 24 without the hidden one: %q", len(titles), titles)
	}

	stranger := app.client(t)
	stranger.register(newEmail())
	for _, c := range []*client{stranger, app.client(t)} {
		c.want(http.StatusBadRequest, "GET", "/feed?cursor="+firstCursor, nil, nil)
	}
	viewer.want(http.StatusBadRequest, "GET", "/feed?cursor=x", nil, nil)
	viewer.want(http.StatusBadRequest, "GET", "/feed?limit=101", nil, nil)
}

func TestFeedWithoutRedis(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	for _, title := range []string{"Гори", "Море"} {
		app.publish(t, owner, published{title: title, category: app.categoryID(t), at: old()})
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"}) // nothing listens there
	t.Cleanup(func() { _ = rdb.Close() })
	items, next, err := recommendation.NewService(app.pool, app.files, rdb).Feed(t.Context(), nil, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || next != nil {
		t.Errorf("feed = %d videos, next = %v, want one video and no next page", len(items), next)
	}
}

func TestFeedModeration(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	bad, badChannel := app.author(t)
	good, _ := app.author(t)
	add := func(owner *client, title string, views int64) uuid.UUID {
		return app.publish(t, owner, published{title: title, category: first, views: views, at: old()})
	}
	add(bad, "Порушник", 100)
	approved := add(bad, "Схвалене людиною", 95)
	add(good, "Звичайне", 60)
	add(good, "Мало переглядів", 10)
	var rejected []uuid.UUID
	for range 4 {
		id := app.newVideo(t, bad).ID
		app.setStatus(t, id, video.StatusRejected)
		rejected = append(rejected, id)
	}
	check := func(id uuid.UUID, version int, status string, escalated bool, days int) {
		app.exec(t, `INSERT INTO content_checks (video_id, content_version, status, reason, is_escalated, decided_at)
			VALUES ($1, $2, $3, 'причина', $4, now() - make_interval(days => $5::integer))`, id, version, status, escalated, days)
	}
	// Every call has a new service, because the catalog of the old one is in memory.
	order := func() []string {
		t.Helper()
		found, _, err := recommendation.NewService(app.pool, app.files, testenv.Redis(t)).Feed(t.Context(), nil, nil, 100)
		if err != nil {
			t.Fatal(err)
		}
		titles := []string{}
		for _, item := range found {
			titles = append(titles, item.Card.Title)
		}
		return titles
	}
	want := func(name string, titles ...string) {
		t.Helper()
		if got := order(); !slices.Equal(got, titles) {
			t.Errorf("%s: %q, want %q", name, got, titles)
		}
	}
	usual := []string{"Порушник", "Схвалене людиною", "Звичайне", "Мало переглядів"}

	check(rejected[0], 1, "rejected", false, 1)
	want("one rejection", usual...)
	check(rejected[1], 1, "rejected", false, 91)
	want("the second one is too old", usual...)
	check(rejected[2], 1, "rejected", false, 89)
	check(rejected[3], 1, "rejected", true, 1)
	check(approved, 1, "allowed", true, 1)
	// Three of four are rejected: 100 views count as 50. The approved video keeps its place.
	want("many rejections", "Схвалене людиною", "Звичайне", "Порушник", "Мало переглядів")

	app.exec(t, "UPDATE videos SET content_version = 2 WHERE id = $1", approved)
	check(approved, 2, "allowed", false, 1)
	want("the approval was for an older text", "Звичайне", "Порушник", "Схвалене людиною", "Мало переглядів")

	decide := func(kind, status string, id uuid.UUID, version int) {
		app.exec(t, `INSERT INTO review_cases (kind, video_id, content_version, status, reason, decided_at)
			VALUES ($1, $2, $3, $4, 'причина', now())`, kind, id, version, status)
	}
	decide("report", "allowed", approved, 2)
	want("a moderator found nothing wrong after reports", "Схвалене людиною", "Звичайне", "Порушник", "Мало переглядів")

	check(rejected[2], 2, "allowed", false, 1)
	check(rejected[3], 2, "allowed", false, 1)
	app.exec(t, "DELETE FROM review_cases")
	want("the author has corrected the videos", usual...)

	app.exec(t, "DELETE FROM content_checks WHERE video_id = ANY ($1)", []uuid.UUID{approved, rejected[2], rejected[3]})
	want("one new and one old rejection", usual...)
	decide("report", "rejected", rejected[1], 1)
	want("an old check, but a new rejection after reports", "Звичайне", "Порушник", "Схвалене людиною", "Мало переглядів")

	for _, id := range rejected[2:] {
		app.exec(t, "DELETE FROM content_checks WHERE video_id = $1 AND content_version = 2", id)
	}
	guest := app.client(t)
	for _, path := range []string{"/videos", "/channels/" + badChannel.ID.String() + "/videos"} {
		if got := guest.titles(path, url.Values{"sort": {"popular"}}); !slices.Contains(got[:2], "Порушник") {
			t.Errorf("%s is changed by the factor: %q", path, got)
		}
	}
}
