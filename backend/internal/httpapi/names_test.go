package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
)

// checkName runs the worker for the current version of a channel, a playlist or
// subtitles.
// The verdict is allow, review or reject.
func (a *testApp) checkName(t *testing.T, kind string, id uuid.UUID, verdict string) {
	t.Helper()
	external := uuid.New()
	a.moderation.set(func() {
		a.moderation.next = &storedCheck{ID: external, Verdict: verdict, Findings: []object{}, Items: []object{}}
		a.moderation.checks[external] = a.moderation.next
	})
	client, err := moderation.NewClient(a.moderation.url, "key")
	if err != nil {
		t.Fatal(err)
	}
	checker := moderation.NewChecker(a.pool, a.files, client, a.logger)
	tables := map[string][2]string{"channel": {"channels", "id"}, "playlist": {"playlists", "id"}, "subtitles": {"subtitles", "video_id"}}
	var version int32
	if err := a.pool.QueryRow(t.Context(),
		fmt.Sprintf("SELECT content_version FROM %s WHERE %s = $1", tables[kind][0], tables[kind][1]), id).Scan(&version); err != nil {
		t.Fatal(err)
	}
	handle, event := checker.HandleChannel, any(outbox.ChannelEvent{ChannelID: id, ContentVersion: version})
	switch kind {
	case "playlist":
		handle, event = checker.HandlePlaylist, outbox.PlaylistEvent{PlaylistID: id, ContentVersion: version}
	case "subtitles":
		handle, event = checker.HandleSubtitles, outbox.VideoEvent{VideoID: id, ContentVersion: version}
	}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if err := handle(context.Background(), payload); err != nil {
		t.Fatal(err)
	}
}

func (a *testApp) approve(t *testing.T, kind string, id uuid.UUID) {
	t.Helper()
	a.checkName(t, kind, id, "allow")
}

// queuedName sends the current version to the queue of moderators.
func (a *testApp) queuedName(t *testing.T, kind string, id uuid.UUID) queued {
	t.Helper()
	a.checkName(t, kind, id, "review")
	q := queued{content: id}
	if err := a.pool.QueryRow(t.Context(), fmt.Sprintf(
		"SELECT id, external_id FROM content_checks WHERE %s_id = $1 AND status = 'review' ORDER BY content_version DESC LIMIT 1", kind),
		id).Scan(&q.check, &q.external); err != nil {
		t.Fatal(err)
	}
	return q
}

func (c *client) raw(path string) string {
	c.t.Helper()
	resp, err := c.http.Get(c.url + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		c.t.Fatalf("GET %s = %d %s", path, resp.StatusCode, body)
	}
	return string(body)
}

func (c *client) channel(id uuid.UUID) channelBody {
	c.t.Helper()
	var found channelBody
	c.want(http.StatusOK, "GET", "/channels/"+id.String(), nil, &found)
	return found
}

func describeCheck(c *nameCheckBody) string {
	if c == nil {
		return "none"
	}
	return strings.TrimSuffix(c.Status+" "+text(c.Reason), " <nil>")
}

// Every page that shows the name of somebody else's channel is asked in every
// state of the new name.
func TestUnapprovedChannelNameIsSeenOnlyByOwner(t *testing.T) {
	app := newTestApp(t)
	author, ch := app.author(t)
	const secret = "Непохвалена"
	videoID := app.publishedVideo(t, author)
	viewer := app.client(t)
	viewer.register(newEmail())
	moderator, _ := app.moderator(t)
	guest := app.client(t)

	channelPath := "/channels/" + ch.ID.String()
	viewer.want(http.StatusNoContent, "PUT", channelPath+"/subscription", nil, nil)
	viewer.want(http.StatusAccepted, "POST", "/videos/"+videoID.String()+"/comments", object{"body": "Привіт"}, nil)
	viewer.want(http.StatusNoContent, "POST", "/videos/"+videoID.String()+"/watch-events",
		object{"viewId": uuid.New(), "kind": "start", "positionMs": 0}, nil)
	list := viewer.newPlaylist(true)
	viewer.addToPlaylist(http.StatusNoContent, list.ID, videoID)
	app.approve(t, "playlist", list.ID)
	if _, err := app.pool.Exec(t.Context(), `
		INSERT INTO notifications (user_id, kind, payload, dedup_key)
		SELECT user_id, 'new_video', jsonb_build_object('videoId', $1::uuid, 'contentVersion', 1), 'test' FROM subscriptions`, videoID); err != nil {
		t.Fatal(err)
	}

	search := "/videos?q=" + url.QueryEscape("Відео")
	public := []string{
		"/videos", "/videos?sort=popular", search, "/videos/" + videoID.String(),
		"/videos/" + videoID.String() + "/comments", channelPath, channelPath + "/videos", playlistPath(list.ID),
	}
	private := []string{"/subscriptions", "/history", "/notifications", "/playlists", "/me"}
	wantHidden := func(state, visible string) {
		t.Helper()
		for _, path := range public {
			for _, who := range []*client{guest, viewer, moderator} {
				if body := who.raw(path); strings.Contains(body, secret) {
					t.Errorf("%s: GET %s shows the name: %s", state, path, body)
				}
			}
		}
		for _, path := range private {
			if body := viewer.raw(path); strings.Contains(body, secret) {
				t.Errorf("%s: GET %s shows the name: %s", state, path, body)
			}
		}
		// The pages do show the name that is approved, so the checks above mean something.
		for _, path := range []string{"/videos", search, "/videos/" + videoID.String(), channelPath, playlistPath(list.ID)} {
			if body := guest.raw(path); !strings.Contains(body, visible) {
				t.Errorf("%s: GET %s has no %q: %s", state, path, visible, body)
			}
		}
		for _, path := range []string{"/subscriptions", "/history", "/notifications"} {
			if body := viewer.raw(path); !strings.Contains(body, visible) {
				t.Errorf("%s: GET %s has no %q: %s", state, path, visible, body)
			}
		}
		if seen := guest.channel(ch.ID); seen.Check != nil || seen.Title != visible || seen.Description != "" {
			t.Errorf("%s: a guest sees %+v", state, seen)
		}
		if seen := viewer.channel(ch.ID); seen.Check != nil {
			t.Errorf("%s: a viewer knows about the check: %+v", state, seen.Check)
		}
	}
	save := func(handle, title string) {
		t.Helper()
		author.want(http.StatusOK, "PUT", channelPath, object{"handle": handle, "title": title, "description": secret + " опис"}, nil)
	}
	wantOwn := func(title, check string) {
		t.Helper()
		if own := author.channel(ch.ID); own.Title != title || describeCheck(own.Check) != check {
			t.Errorf("the owner sees %q, %s, want %q, %s", own.Title, describeCheck(own.Check), title, check)
		}
	}

	// Nothing is approved yet, so the name is the address, also a new one.
	handle := newHandle()
	save(handle, secret+" 1")
	wantOwn(secret+" 1", "moderation")
	wantHidden("first check", "@"+handle)
	app.checkName(t, "channel", ch.ID, "reject")
	wantHidden("rejected", "@"+handle)
	save(handle, secret+" 2")
	app.checkName(t, "channel", ch.ID, "review")
	wantOwn(secret+" 2", "review")
	wantHidden("review", "@"+handle)

	author.want(http.StatusOK, "PUT", channelPath, object{"handle": handle, "title": "Добра назва", "description": ""}, nil)
	app.approve(t, "channel", ch.ID)
	wantOwn("Добра назва", "published")
	wantHidden("approved", "Добра назва")

	save(handle, secret+" 3")
	wantOwn(secret+" 3", "moderation")
	wantHidden("new name", "Добра назва")
	app.checkName(t, "channel", ch.ID, "reject")
	wantOwn(secret+" 3", "rejected channel_violation")
	wantHidden("new name rejected", "Добра назва")

	// Saving the rejected text again does not start another check.
	save(newHandle(), secret+" 3")
	if own := author.channel(ch.ID); own.Check == nil || own.Check.Status != "rejected" {
		t.Errorf("check = %s, want rejected", describeCheck(own.Check))
	}
	// The approved text needs no check.
	author.want(http.StatusOK, "PUT", channelPath, object{"handle": handle, "title": "Добра назва", "description": ""}, nil)
	wantOwn("Добра назва", "published")
}

func TestPlaylistTitleCheck(t *testing.T) {
	app := newTestApp(t)
	owner := app.client(t)
	owner.register(newEmail())
	guest := app.client(t)
	p := owner.newPlaylist(false)
	path := playlistPath(p.ID)

	set := func(title string, isPublic bool, want string) {
		t.Helper()
		var updated playlistBody
		owner.want(http.StatusOK, "PUT", path, object{"title": title, "isPublic": isPublic}, &updated)
		if got := describeCheck(updated.Check); got != want {
			t.Errorf("%q, public %t: check = %s, want %s", title, isPublic, got, want)
		}
	}
	events := func(want ...int32) {
		t.Helper()
		var got []int32
		if err := app.pool.QueryRow(t.Context(), `
			SELECT array_agg((payload->>'contentVersion')::integer ORDER BY id) FROM outbox_events
			WHERE topic = 'playlist.submitted' AND payload->>'playlistId' = $1`, p.ID.String()).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("checked versions = %v, want %v", got, want)
		}
	}
	const rejected = "rejected playlist_title"

	if p.Check != nil {
		t.Errorf("a private playlist has a check: %+v", p.Check)
	}
	set("Приватна", false, "none")
	events()
	set("Приватна", true, "moderation")
	set("Приватна", true, "moderation")
	events(2)
	guest.want(http.StatusNotFound, "GET", path, nil, nil)

	// A title that became private must not reach the moderators.
	q := app.queuedName(t, "playlist", p.ID)
	moderator, _ := app.moderator(t)
	if items := moderator.queue("").Items; len(items) != 1 || items[0].ID != q.check {
		t.Fatalf("queue = %+v", items)
	}
	set("Приватна", false, "none")
	if items := moderator.queue("").Items; len(items) != 0 {
		t.Errorf("queue = %+v", items)
	}
	moderator.decide(http.StatusConflict, q, "allow", "")

	set("Приватна", true, "moderation")
	events(2, 3)
	app.checkName(t, "playlist", p.ID, "reject")
	guest.want(http.StatusNotFound, "GET", path, nil, nil)
	// Another visibility does not give a rejected title a second try.
	set("Приватна", false, rejected)
	set("Приватна", true, rejected)
	events(2, 3)

	set("Добра", true, "moderation")
	app.approve(t, "playlist", p.ID)
	var public playlistDetailsBody
	guest.want(http.StatusOK, "GET", path, nil, &public)
	if public.Title != "Добра" || public.Check != nil {
		t.Errorf("a guest sees %+v", public)
	}
	set("Добра", false, "published")
	guest.want(http.StatusNotFound, "GET", path, nil, nil)
	set("Добра", true, "published")
	guest.want(http.StatusOK, "GET", path, nil, nil)
	set("Нова", true, "moderation")
	guest.want(http.StatusNotFound, "GET", path, nil, nil)
}

func TestModeratorDecidesAboutNames(t *testing.T) {
	app := newTestApp(t)
	author, ch := app.author(t)
	list := author.newPlaylist(true)
	moderator, modUser := app.moderator(t)
	if _, err := app.identity.GrantRole(t.Context(), modUser.Email, identity.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	channel := app.queuedName(t, "channel", ch.ID)
	playlist := app.queuedName(t, "playlist", list.ID)

	items := moderator.queue("").Items
	if len(items) != 2 {
		t.Fatalf("queue = %+v", items)
	}
	for i, want := range []struct {
		kind    moderation.ContentType
		content uuid.UUID
	}{{moderation.ContentChannel, ch.ID}, {moderation.ContentPlaylist, list.ID}} {
		if got := items[i]; got.ContentType != want.kind || got.ContentID != want.content || got.VideoID != nil || got.Author.DisplayName != "Тест" {
			t.Errorf("item %d = %+v", i, got)
		}
	}

	moderator.decide(http.StatusNoContent, channel, "reject", "Реклама в назві")
	moderator.decide(http.StatusNoContent, playlist, "reject", "Образа в назві")
	app.wantState(t, channel, "rejected rejected 1")
	app.wantState(t, playlist, "rejected rejected 1")
	if got := describeCheck(author.channel(ch.ID).Check); got != "rejected Реклама в назві" {
		t.Errorf("check = %s", got)
	}
	log := moderator.auditLog("").Items
	if text(log[0].TargetName) != "Тест" || text(log[1].TargetName) != "@"+ch.Handle {
		t.Errorf("targets = %s, %s", text(log[0].TargetName), text(log[1].TargetName))
	}

	app.deliver(t)
	app.deliver(t)
	news := author.wantNews(notification.KindPlaylistRejected, notification.KindChannelRejected)
	if p := news[0].Payload; text(p.PlaylistTitle) != "Гори" || text(p.Reason) != "Образа в назві" {
		t.Errorf("payload = %+v", p)
	}
	if p := news[1].Payload; text(p.Reason) != "Реклама в назві" || p.PlaylistTitle != nil {
		t.Errorf("payload = %+v", p)
	}

	// A decision about an old version must not touch the new one.
	path := playlistPath(list.ID)
	author.want(http.StatusOK, "PUT", path, object{"title": "Друга", "isPublic": true}, nil)
	old := app.queuedName(t, "playlist", list.ID)
	author.want(http.StatusOK, "PUT", path, object{"title": "Третя", "isPublic": true}, nil)
	moderator.decide(http.StatusConflict, old, "allow", "")
	app.client(t).want(http.StatusNotFound, "GET", path, nil, nil)

	third := app.queuedName(t, "playlist", list.ID)
	moderator.decide(http.StatusNoContent, third, "allow", "")
	app.client(t).want(http.StatusOK, "GET", path, nil, nil)
	if p := author.notifications()[0].Payload; p.PlaylistTitle != nil {
		t.Errorf("the news shows a title that was not rejected: %s", *p.PlaylistTitle)
	}
}
