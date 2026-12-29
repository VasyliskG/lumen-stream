package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const testShortMs = 20_000

// publishShort creates a public short video of 20 seconds.
func (a *testApp) publishShort(t *testing.T, c *client, p published) uuid.UUID {
	t.Helper()
	id := a.publish(t, c, p)
	a.exec(t, "UPDATE videos SET width = 1080, height = 1920, is_short = true, duration_ms = $2 WHERE id = $1", id, testShortMs)
	return id
}

func (c *client) shorts(query url.Values) pageBody[shortBody] {
	c.t.Helper()
	var body pageBody[shortBody]
	c.want(http.StatusOK, "GET", "/shorts?"+query.Encode(), nil, &body)
	return body
}

// shortTitles returns the titles with their sources, e.g. "Гори popular".
func (c *client) shortTitles() []string {
	c.t.Helper()
	titles := []string{}
	for _, item := range c.shorts(url.Values{"limit": {"100"}}).Items {
		titles = append(titles, item.Video.Title+" "+string(item.Source))
	}
	return titles
}

func (c *client) wantShorts(name string, want ...string) {
	c.t.Helper()
	if got := c.shortTitles(); !slices.Equal(got, want) {
		c.t.Errorf("%s: %q, want %q", name, got, want)
	}
}

func (c *client) finish(id uuid.UUID) {
	c.t.Helper()
	c.watch(http.StatusNoContent, id, uuid.New(), "finish", testShortMs)
}

func (c *client) skip(id uuid.UUID) {
	c.t.Helper()
	view := uuid.New()
	c.watch(http.StatusNoContent, id, view, "start", 0)
	c.watch(http.StatusNoContent, id, view, "skip", 1_500)
}

func TestShortsHaveOwnFeed(t *testing.T) {
	app := newTestApp(t)
	owner, channel := app.author(t)
	category := app.categoryID(t)
	app.publish(t, owner, published{title: "Довге", category: category, at: old()})
	app.publishShort(t, owner, published{title: "Коротке", category: category, at: old()})
	hidden := app.publishShort(t, owner, published{title: "Приховане", category: category, at: old()})
	app.setStatus(t, hidden, video.StatusRejected)

	guest := app.client(t)
	guest.wantFeed("the home page", "Довге popular")
	guest.wantShorts("the feed of short videos", "Коротке popular")
	for _, path := range []string{"/videos", "/channels/" + channel.ID.String() + "/videos"} {
		for format, want := range map[string][]string{
			"": {"Довге", "Коротке"}, "all": {"Довге", "Коротке"}, "regular": {"Довге"}, "short": {"Коротке"},
		} {
			for _, sort := range []string{"newest", "popular"} {
				got := guest.titles(path, url.Values{"format": {format}, "sort": {sort}, "limit": {"1"}})
				slices.Sort(got)
				if !slices.Equal(got, want) {
					t.Errorf("%s, format %q, sort %s: %q, want %q", path, format, sort, got, want)
				}
			}
		}
		guest.want(http.StatusBadRequest, "GET", path+"?format=long", nil, nil)
	}
	if got := guest.titles("/videos", url.Values{"q": {"коротке"}, "format": {"regular"}}); len(got) != 0 {
		t.Errorf("search among ordinary videos: %q", got)
	}
	var cards pageBody[videoCardBody]
	guest.want(http.StatusOK, "GET", "/videos", nil, &cards)
	for _, card := range cards.Items {
		if card.IsShort != (card.Title == "Коротке") {
			t.Errorf("%s: isShort = %v", card.Title, card.IsShort)
		}
	}
}

func TestStudioMarksShortVideos(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	category := app.categoryID(t)
	short := app.publishShort(t, owner, published{title: "Коротке", category: category, at: old()})
	app.publish(t, owner, published{title: "Довге", category: category, at: old()})

	var list pageBody[studioVideoBody]
	owner.want(http.StatusOK, "GET", "/studio/videos", nil, &list)
	if len(list.Items) != 2 {
		t.Fatalf("%d videos, want 2", len(list.Items))
	}
	for _, v := range list.Items {
		if v.IsShort != (v.ID == short) {
			t.Errorf("%s: isShort = %v", v.Title, v.IsShort)
		}
	}
	var one studioVideoBody
	owner.want(http.StatusOK, "GET", "/studio/videos/"+short.String(), nil, &one)
	if !one.IsShort {
		t.Error("the page of the video does not know that it is short")
	}
}

func TestShortsItem(t *testing.T) {
	app := newTestApp(t)
	owner, channel := app.author(t)
	id := app.publishShort(t, owner, published{
		title: "Гори", description: "Ранок", category: app.categoryID(t), views: 7, at: old()})
	viewer := app.client(t)
	viewer.register(newEmail())
	viewer.like(id)
	viewer.want(http.StatusNoContent, "PUT", "/channels/"+channel.ID.String()+"/subscription", nil, nil)
	for i, status := range []comment.Status{comment.StatusPublished, comment.StatusModeration} {
		var created commentBody
		viewer.want(http.StatusAccepted, "POST", "/videos/"+id.String()+"/comments", object{"body": fmt.Sprint("Гарно ", i)}, &created)
		app.setCommentStatus(t, created.ID, status)
	}

	query := url.Values{"start": {id.String()}}
	items := viewer.shorts(query).Items
	if len(items) != 1 {
		t.Fatalf("%d videos, want 1", len(items))
	}
	got := items[0]
	if got.Video.ID != id || !got.Video.IsShort || got.Video.Channel.ID != channel.ID || got.Video.ViewCount != 7 ||
		got.Video.DurationMs != testShortMs || got.Description != "Ранок" || got.Width != 1080 || got.Height != 1920 ||
		got.LikeCount != 1 || got.CommentCount != 1 || !got.IsLiked || !got.IsSubscribed || got.Source != "link" ||
		got.PlaylistURL != "/api/v1/videos/"+id.String()+"/hls/master.m3u8" {
		t.Errorf("item = %+v", got)
	}
	if got := app.client(t).shorts(query).Items[0]; got.IsLiked || got.IsSubscribed || got.LikeCount != 1 {
		t.Errorf("for a guest = %+v", got)
	}
}

func TestShortsPages(t *testing.T) {
	app := newTestApp(t)
	var ids []uuid.UUID
	for i := range 12 {
		owner, _ := app.author(t)
		ids = append(ids, app.publishShort(t, owner, published{
			title: fmt.Sprint(i), category: app.categoryID(t), views: int64(100 - i), at: old()}))
	}
	viewer := app.client(t)
	viewer.register(newEmail())
	query := url.Values{"limit": {"3"}, "start": {ids[7].String()}}
	first := viewer.shorts(query)
	firstCursor := *first.NextCursor
	titles := []string{}
	for step, body := 0, first; ; step++ {
		for _, item := range body.Items {
			titles = append(titles, item.Video.Title)
		}
		if body.NextCursor == nil {
			break
		}
		switch step {
		case 0: // the feed that is open does not change
			viewer.finish(ids[11])
			viewer.skip(ids[10])
		case 1:
			app.setStatus(t, ids[9], video.StatusRejected)
		}
		query.Set("cursor", *body.NextCursor)
		body = viewer.shorts(query)
	}
	if want := "7 0 1 2 3 4 5 6 8 10 11"; strings.Join(titles, " ") != want {
		t.Errorf("order = %q, want %q", titles, want)
	}

	stranger := app.client(t)
	stranger.register(newEmail())
	stranger.want(http.StatusBadRequest, "GET", "/shorts?cursor="+firstCursor, nil, nil)
	viewer.want(http.StatusBadRequest, "GET", "/feed?cursor="+firstCursor, nil, nil)
	viewer.want(http.StatusBadRequest, "GET", "/shorts?start=x", nil, nil)
	owner, _ := app.author(t)
	regular := app.publish(t, owner, published{title: "Довге", category: app.categoryID(t), at: old()})
	for name, id := range map[string]uuid.UUID{"hidden": ids[9], "ordinary": regular, "missing": uuid.New()} {
		if resp := viewer.do("GET", "/shorts?start="+id.String(), nil, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("start with a video that is %s: %d", name, resp.StatusCode)
		}
	}
}

func TestShortsOfOneChannel(t *testing.T) {
	app := newTestApp(t)
	big, _ := app.author(t)
	small, _ := app.author(t)
	var start uuid.UUID
	for i := range 4 {
		start = app.publishShort(t, big, published{title: "Великий", category: app.categoryID(t), views: int64(100 - i), at: old()})
	}
	for range 2 {
		app.publishShort(t, small, published{title: "Малий", category: app.categoryID(t), views: 1, at: old()})
	}
	titles := []string{}
	for _, item := range app.client(t).shorts(url.Values{"start": {start.String()}}).Items {
		titles = append(titles, item.Video.Title)
	}
	// The opened video counts too.
	if want := []string{"Великий", "Великий", "Малий", "Великий", "Великий", "Малий"}; !slices.Equal(titles, want) {
		t.Errorf("order = %q, want %q", titles, want)
	}
}

func TestShortsInterest(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	add := func(title string, category int16, views int64, tags ...string) uuid.UUID {
		owner, _ := app.author(t)
		return app.publishShort(t, owner, published{title: title, category: category, tags: tags, views: views, at: old()})
	}
	mountain, game, sea := add("Гори", first, 30, "гори"), add("Гра", first+1, 40, "гра"), add("Море", first+2, 50, "море")
	add("Ще гори", first, 1, "гори")
	add("Ще гра", first+1, 2, "гра")
	add("Ще море", first+2, 3, "море")
	owner, _ := app.author(t)
	long := app.publish(t, owner, published{title: "Довга гра", category: first + 1, tags: []string{"гра"}, at: old()})

	viewer := app.client(t)
	viewer.register(newEmail())
	viewer.watch(http.StatusNoContent, mountain, uuid.New(), "progress", testShortMs-1_000)
	viewer.wantShorts("almost to the end is not enough", "Море popular", "Гра popular", "Гори popular",
		"Ще море popular", "Ще гра popular", "Ще гори popular")

	viewer.finish(game)
	viewer.finish(mountain)
	viewer.finish(mountain)
	app.exec(t, "UPDATE watch_progress SET watched_at = now() - interval '1 hour'")
	viewer.finish(sea)
	// The first place is for the latest vote and the next one for all votes together.
	want := []string{"Ще море content", "Ще гори content", "Ще гра content"}
	viewer.wantShorts("mountains were watched twice", want...)
	viewer.watch(http.StatusNoContent, mountain, uuid.New(), "start", 0)
	app.exec(t, "UPDATE watch_progress SET watched_at = now() - interval '1 hour' WHERE video_id = $1", mountain)
	viewer.wantShorts("the next round does not erase the interest", want...)
	viewer.wantVideo(mountain, 31, 0) // two rounds are one view

	// The interests are common for both feeds.
	viewer.want(http.StatusNoContent, "DELETE", "/history", nil, nil)
	viewer.like(long)
	if got := viewer.shortTitles(); got[0] != "Ще гра content" && got[0] != "Гра content" {
		t.Errorf("after a like of an ordinary video: %q", got)
	}
}

func TestShortsSkip(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	add := func(title string, category int16, views int64) uuid.UUID {
		owner, _ := app.author(t)
		return app.publishShort(t, owner, published{title: title, category: category, tags: []string{fmt.Sprint(category)}, views: views, at: old()})
	}
	game := add("Гра", first, 1000)
	add("Ще гра", first, 110)
	add("Гори", first+1, 100)
	add("Море", first+2, 50)

	viewer := app.client(t)
	viewer.register(newEmail())
	const refused = http.StatusBadRequest
	viewer.watch(refused, game, uuid.New(), "skip", 3_000)
	viewer.wantShorts("before", "Гра popular", "Ще гра popular", "Гори popular", "Море popular")
	viewer.skip(game)
	// 110 views count as 85: lower than the neighbour, but the topic is still here.
	viewer.wantShorts("a skip", "Гори popular", "Ще гра popular", "Море popular")
	app.client(t).wantShorts("others", "Гра popular", "Ще гра popular", "Гори popular", "Море popular")

	view := uuid.New()
	viewer.watch(http.StatusNoContent, game, view, "finish", testShortMs)
	// This event is from the same viewing, which has reached the end.
	viewer.watch(http.StatusNoContent, game, view, "skip", 100)
	if got := viewer.shortTitles(); got[0] != "Ще гра content" || len(got) != 3 {
		t.Errorf("watched to the end later: %q", got)
	}
}

func TestShortsFinishCount(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.publishShort(t, owner, published{title: "Гори", category: app.categoryID(t), at: time.Now()})
	viewer := app.client(t)
	viewer.register(newEmail())
	view := uuid.New()
	want := func(name string, count int, views int64) {
		t.Helper()
		var got int
		if err := app.pool.QueryRow(t.Context(), "SELECT finish_count FROM watch_progress").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != count {
			t.Errorf("%s: finish_count = %d, want %d", name, got, count)
		}
		viewer.wantVideo(id, views, 0)
	}
	viewer.watch(http.StatusNoContent, id, view, "finish", testShortMs-10)
	viewer.watch(http.StatusNoContent, id, view, "finish", testShortMs)
	want("one viewing says twice that it is finished", 1, 1)
	viewer.finish(id)
	want("a round more", 2, 1)
}
