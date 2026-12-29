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
)

func (c *client) hideVideo(id uuid.UUID) {
	c.t.Helper()
	c.want(http.StatusNoContent, "PUT", "/me/hidden-videos/"+id.String(), nil, nil)
}

func (c *client) hideChannel(id uuid.UUID) {
	c.t.Helper()
	c.want(http.StatusNoContent, "PUT", "/me/hidden-channels/"+id.String(), nil, nil)
}

// hidden returns the names of the hidden videos and channels.
func (c *client) hidden() []string {
	c.t.Helper()
	names := c.titles("/me/hidden-videos", url.Values{"limit": {"1"}})
	var channels pageBody[channelRefBody]
	c.want(http.StatusOK, "GET", "/me/hidden-channels", nil, &channels)
	for _, channel := range channels.Items {
		names = append(names, "@"+channel.Handle)
	}
	return names
}

func TestHiddenVideo(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	add := func(title string, views int64) uuid.UUID {
		owner, _ := app.author(t)
		return app.publish(t, owner, published{title: title, category: first, tags: []string{"гори"}, views: views, at: old()})
	}
	opened, hidden := add("Відкрите", 40), add("Сховане", 30)
	add("Третє", 20)
	add("Четверте", 10)
	viewer := app.client(t)
	viewer.register(newEmail())

	_, next := viewer.feedPage("", 1)
	viewer.hideVideo(hidden)
	viewer.hideVideo(hidden) // a repeated request changes nothing
	if got, _ := viewer.feedPage(*next, 10); !slices.Equal(got, []string{"Третє popular", "Четверте popular"}) {
		t.Errorf("the next page of an open feed: %q", got)
	}
	without := []string{"Відкрите popular", "Третє popular", "Четверте popular"}
	viewer.wantFeed("a new feed", without...)
	for name, update := range map[string]func(){"before the worker": func() {}, "after the worker": func() { app.updateSimilar(t) }} {
		update()
		viewer.wantFeed(name, without...)
		if got := viewer.similar(opened); !slices.Equal(got, []string{"Третє", "Четверте"}) {
			t.Errorf("%s: similar = %q", name, got)
		}
	}
	// Whoever looks for a video finds it.
	for _, query := range []url.Values{{}, {"q": {"сховане"}}} {
		if got := viewer.titles("/videos", query); !slices.Contains(got, "Сховане") {
			t.Errorf("the catalog with %v: %q", query, got)
		}
	}
	if got := app.client(t).similar(opened); !slices.Contains(got, "Сховане") {
		t.Errorf("similar videos of a guest: %q", got)
	}

	// The mark is worth more than a like.
	viewer.like(hidden)
	viewer.wantFeed("after a like", without...)
	viewer.want(http.StatusNoContent, "DELETE", "/videos/"+hidden.String()+"/like", nil, nil)

	viewer.want(http.StatusNoContent, "DELETE", "/me/hidden-videos/"+hidden.String(), nil, nil)
	viewer.wantFeed("after the mark is taken back",
		"Відкрите popular", "Сховане popular", "Третє popular", "Четверте popular")
	viewer.want(http.StatusNotFound, "PUT", "/me/hidden-videos/"+uuid.NewString(), nil, nil)
}

func TestHiddenChannel(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	noisy, channel := app.author(t)
	other, _ := app.author(t)
	add := func(owner *client, title string, views int64) uuid.UUID {
		return app.publish(t, owner, published{title: title, category: first, views: views, at: old()})
	}
	add(noisy, "Гучне", 30)
	add(noisy, "Ще гучне", 20)
	quiet := add(other, "Тихе", 10)
	add(other, "Ще тихе", 5)
	loudShort := app.publishShort(t, noisy, published{title: "Гучне коротке", category: first, views: 9, at: old()})
	app.publishShort(t, other, published{title: "Тихе коротке", category: first, views: 1, at: old()})

	viewer := app.client(t)
	viewer.register(newEmail())
	path := "/channels/" + channel.ID.String()
	viewer.want(http.StatusNoContent, "PUT", path+"/subscription", nil, nil)
	var before pageBody[feedItemBody]
	viewer.want(http.StatusOK, "GET", "/feed", nil, &before)
	for _, item := range before.Items {
		if item.IsSubscribed != (item.Video.Channel.ID == channel.ID) {
			t.Errorf("%s: isSubscribed = %v", item.Video.Title, item.IsSubscribed)
		}
	}
	start := viewer.shorts(url.Values{"limit": {"1"}, "start": {app.publishShort(t, other,
		published{title: "Перше", category: first, at: old()}).String()}})

	viewer.hideChannel(channel.ID)
	viewer.wantFeed("the home page", "Тихе popular", "Ще тихе popular")
	if got := viewer.shorts(url.Values{"cursor": {*start.NextCursor}}).Items; len(got) != 1 || got[0].Video.Title != "Тихе коротке" {
		t.Errorf("the next page of short videos: %+v", got)
	}
	if got := viewer.similar(quiet); slices.ContainsFunc(got, func(title string) bool { return strings.Contains(strings.ToLower(title), "гучне") }) {
		t.Errorf("similar = %q", got)
	}
	// A link is a wish to see this video.
	if got := viewer.shorts(url.Values{"start": {loudShort.String()}}).Items[0]; got.Video.ID != loudShort {
		t.Errorf("the opened video is replaced with %q", got.Video.Title)
	}
	if got := viewer.titles(path+"/videos", url.Values{}); len(got) != 3 {
		t.Errorf("the page of the channel: %q", got)
	}
	var subscriptions pageBody[channelRefBody]
	viewer.want(http.StatusOK, "GET", "/subscriptions", nil, &subscriptions)
	if len(subscriptions.Items) != 1 {
		t.Error("the subscription is gone")
	}

	viewer.want(http.StatusNoContent, "DELETE", "/me/hidden-channels/"+channel.ID.String(), nil, nil)
	viewer.wantFeed("after the channel is returned", "Гучне popular", "Ще гучне popular", "Тихе popular", "Ще тихе popular")
	viewer.want(http.StatusNotFound, "PUT", "/me/hidden-channels/"+uuid.NewString(), nil, nil)
}

func TestHiddenMarksAreOwn(t *testing.T) {
	app := newTestApp(t)
	owner, channel := app.author(t)
	var ids []uuid.UUID
	for i := range 3 {
		ids = append(ids, app.publish(t, owner, published{title: fmt.Sprint(i), category: app.categoryID(t), at: old()}))
	}
	viewer, stranger := app.client(t), app.client(t)
	viewer.register(newEmail())
	stranger.register(newEmail())
	for _, id := range ids {
		viewer.hideVideo(id)
	}
	viewer.hideChannel(channel.ID)

	if got := stranger.hidden(); len(got) != 0 {
		t.Errorf("a stranger sees the marks: %q", got)
	}
	stranger.want(http.StatusNoContent, "DELETE", "/me/hidden-videos/"+ids[0].String(), nil, nil)
	stranger.want(http.StatusNoContent, "DELETE", "/me/hidden-channels/"+channel.ID.String(), nil, nil)
	if got := len(stranger.feed()); got != 3 {
		t.Errorf("the feed of a stranger has %d videos, want 3", got)
	}
	if got, want := viewer.hidden(), []string{"2", "1", "0", "@" + channel.Handle}; !slices.Equal(got, want) {
		t.Errorf("marks = %q, want %q", got, want)
	}
}

func TestDislikeLowersTopic(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	add := func(title string, topic int16, views int64) uuid.UUID {
		owner, _ := app.author(t)
		return app.publish(t, owner, published{
			title: title, category: first + topic, tags: []string{fmt.Sprint(topic)}, views: views, at: old()})
	}
	disliked := add("Гори 100", 0, 100)
	add("Гори 90", 0, 90)
	add("Гори 80", 0, 80)
	add("Гра 70", 1, 70)
	add("Гра 60", 1, 60)
	add("Гра 45", 1, 45)
	viewer := app.client(t)
	viewer.register(newEmail())
	viewer.wantFeed("before", "Гори 100 popular", "Гори 90 popular", "Гори 80 popular",
		"Гра 70 popular", "Гра 60 popular", "Гра 45 popular")

	viewer.hideVideo(disliked)
	// The same topics are similar by 0.3, so 1 / (1 + 2 * 0.3) = 0.625 of the views
	// are left: 90 count as 56 and 80 as 50.
	viewer.wantFeed("after one mark", "Гра 70 popular", "Гра 60 popular", "Гори 90 popular",
		"Гори 80 popular", "Гра 45 popular")
}

func TestFeedReason(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	add := func(title string, tag string) uuid.UUID {
		owner, _ := app.author(t)
		return app.publish(t, owner, published{title: title, category: first, tags: []string{tag}, at: old()})
	}
	mountain, sea := add("Гори", "гори"), add("Море", "море")
	add("Ще гори", "гори")
	add("Ще море", "море")
	viewer := app.client(t)
	viewer.register(newEmail())
	reasons := func() map[string]string {
		t.Helper()
		var body pageBody[feedItemBody]
		viewer.want(http.StatusOK, "GET", "/feed", nil, &body)
		found := map[string]string{}
		for _, item := range body.Items {
			found[item.Video.Title] = ""
			if item.SimilarTo != nil {
				found[item.Video.Title] = *item.SimilarTo
			}
		}
		return found
	}
	for _, id := range []uuid.UUID{mountain, sea} {
		viewer.watch(http.StatusNoContent, id, uuid.New(), "finish", 1000)
		viewer.like(id)
	}
	if got := reasons(); got["Ще гори"] != "Гори" || got["Ще море"] != "Море" {
		t.Errorf("reasons = %q", got)
	}
	// The like still works, but the title is not shown to whoever has removed the video
	// from the history.
	viewer.want(http.StatusNoContent, "DELETE", "/history/"+mountain.String(), nil, nil)
	if got := reasons(); got["Ще гори"] != "" || got["Ще море"] != "Море" {
		t.Errorf("reasons after the history is changed = %q", got)
	}
}

func TestFeedReset(t *testing.T) {
	app := newTestApp(t)
	first := app.categoryID(t)
	add := func(title string, topic int16, views int64) uuid.UUID {
		owner, _ := app.author(t)
		return app.publish(t, owner, published{
			title: title, category: first + topic, tags: []string{fmt.Sprint(topic)}, views: views, at: old()})
	}
	short := func(title string, topic int16, views int64) uuid.UUID {
		id := add(title, topic, views)
		app.exec(t, "UPDATE videos SET width = 1080, height = 1920, is_short = true, duration_ms = $2 WHERE id = $1", id, testShortMs)
		return id
	}
	watched, liked, planned := add("Гори", 0, 1), add("Гра", 1, 2), add("Море", 2, 3)
	add("Ще гори", 0, 4)
	add("Ще гра", 1, 5)
	add("Ще море", 2, 6)
	finished, skipped := short("Коротке про гори", 0, 1), short("Коротка гра", 1, 2)
	short("Ще коротке про гори", 0, 3)

	viewer, newcomer := app.client(t), app.client(t)
	viewer.register(newEmail())
	newcomer.register(newEmail())
	for _, c := range []*client{viewer, newcomer} {
		c.want(http.StatusNoContent, "PUT", "/me/categories", object{"categoryIds": []int16{first + 2}}, nil)
	}
	viewer.watch(http.StatusNoContent, watched, uuid.New(), "finish", 1000)
	viewer.like(liked)
	playlist := viewer.newPlaylist(false).ID
	viewer.addToPlaylist(http.StatusNoContent, playlist, planned)
	viewer.finish(finished)
	viewer.finish(finished)
	viewer.skip(skipped)
	if got := viewer.feed(); len(got) != 3 {
		t.Fatalf("before: %q, want 3 videos without a vote", got)
	}
	history := viewer.titles("/history", url.Values{})

	viewer.want(http.StatusNoContent, "POST", "/me/feed-reset", nil, nil)
	viewer.want(http.StatusNoContent, "POST", "/me/feed-reset", nil, nil)
	viewer.wantFeed("the home page", newcomer.feed()...)
	viewer.wantShorts("short videos", newcomer.shortTitles()...)
	if len(viewer.feed()) != 6 || len(viewer.shortTitles()) != 3 {
		t.Errorf("not everything is back: %q, %q", viewer.feed(), viewer.shortTitles())
	}

	// Everything stays where it was.
	if got := viewer.titles("/history", url.Values{}); !slices.Equal(got, history) || len(got) != 3 {
		t.Errorf("history = %q, was %q", got, history)
	}
	var video videoBody
	viewer.want(http.StatusOK, "GET", "/videos/"+liked.String(), nil, &video)
	if !video.IsLiked {
		t.Error("the like is gone")
	}
	var topics topicsBody
	viewer.want(http.StatusOK, "GET", "/me/categories", nil, &topics)
	if !slices.Equal(topics.CategoryIDs, []int16{first + 2}) {
		t.Errorf("topics = %v", topics.CategoryIDs)
	}

	// A short video finished before the reset gets no vote only because it is opened again.
	viewer.watch(http.StatusNoContent, finished, uuid.New(), "start", 0)
	viewer.wantShorts("an old one is opened", newcomer.shortTitles()...)
	viewer.finish(finished)
	if got := viewer.shortTitles(); len(got) != 2 || got[0] != "Ще коротке про гори content" {
		t.Errorf("after a new view to the end: %q", got)
	}
	viewer.like(watched)
	if got := viewer.feed(); got[0] != "Ще гори content" {
		t.Errorf("after a new like: %q", got)
	}
}

func TestHiddenVideoList(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.publish(t, owner, published{title: "Відео", category: app.categoryID(t), at: time.Now().UTC()})
	viewer := app.client(t)
	viewer.register(newEmail())
	viewer.hideVideo(id)
	app.setStatus(t, id, "rejected")
	if got := viewer.hidden(); len(got) != 0 {
		t.Errorf("a video hidden from everyone is in the list: %q", got)
	}
	// The mark can still be taken back.
	viewer.want(http.StatusNoContent, "DELETE", "/me/hidden-videos/"+id.String(), nil, nil)
	app.setStatus(t, id, "published")
	if got := viewer.feed(); len(got) != 1 {
		t.Errorf("feed = %q", got)
	}
	viewer.want(http.StatusBadRequest, "GET", "/me/hidden-videos?cursor=x", nil, nil)
}
