package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// breakableRedis returns a client and a function that closes its connections.
func breakableRedis(t *testing.T) (rdb *redis.Client, cut func()) {
	t.Helper()
	var mu sync.Mutex
	var open []net.Conn
	opts := *testenv.Redis(t).Options()
	opts.Dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err == nil {
			mu.Lock()
			defer mu.Unlock()
			open = append(open, conn)
		}
		return conn, err
	}
	rdb = redis.NewClient(&opts)
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb, func() {
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range open {
			_ = conn.Close()
		}
		open = nil
	}
}

// deliver hands all events so far to the worker. Earlier ones come again, which
// must not change anything.
func (a *testApp) deliver(t *testing.T) {
	t.Helper()
	rows, err := a.pool.Query(t.Context(), "SELECT topic, payload FROM outbox_events ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	type event struct {
		topic   string
		payload []byte
	}
	var events []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.topic, &e.payload); err != nil {
			t.Fatal(err)
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		switch outbox.Topic(e.topic) {
		case outbox.VideoStatusChanged:
			err = a.notifier.HandleVideoStatus(t.Context(), e.payload)
		case outbox.CommentChecked:
			err = a.notifier.HandleComment(t.Context(), e.payload)
		case outbox.ChannelRejected:
			err = a.notifier.HandleChannelRejected(t.Context(), e.payload)
		case outbox.PlaylistRejected:
			err = a.notifier.HandlePlaylistRejected(t.Context(), e.payload)
		case outbox.AppealDecided:
			err = a.notifier.HandleAppeal(t.Context(), e.payload)
		case outbox.PostChecked:
			err = a.notifier.HandlePost(t.Context(), e.payload)
		}
		if err != nil {
			t.Fatalf("%s: %v", e.topic, err)
		}
	}
}

func (c *client) notifications() []notificationBody {
	c.t.Helper()
	var page pageBody[notificationBody]
	c.want(http.StatusOK, "GET", "/notifications", nil, &page)
	return page.Items
}

// wantNews compares the kinds, newest first.
func (c *client) wantNews(want ...notification.Kind) []notificationBody {
	c.t.Helper()
	items := c.notifications()
	got := make([]notification.Kind, 0, len(items))
	for _, item := range items {
		got = append(got, item.Kind)
	}
	if !slices.Equal(got, want) {
		c.t.Fatalf("notifications = %v, want %v", got, want)
	}
	return items
}

func (c *client) wantUnread(want int64) {
	c.t.Helper()
	var body struct{ Count int64 }
	c.want(http.StatusOK, "GET", "/notifications/unread-count", nil, &body)
	if body.Count != want {
		c.t.Errorf("unread = %d, want %d", body.Count, want)
	}
}

func text(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestVideoNotifications(t *testing.T) {
	app := newTestApp(t)
	owner, channel := app.author(t)
	app.approve(t, "channel", channel.ID)
	subscriber, late, stranger := app.client(t), app.client(t), app.client(t)
	for _, c := range []*client{subscriber, late, stranger} {
		c.register(newEmail())
	}
	subscription := "/channels/" + channel.ID.String() + "/subscription"
	subscriber.want(http.StatusNoContent, "PUT", subscription, nil, nil)
	moderator, _ := app.moderator(t)
	q := app.queuedVideo(t, owner)
	path := "/studio/videos/" + q.content.String()

	moderator.decide(http.StatusNoContent, q, "allow", "")
	late.want(http.StatusNoContent, "PUT", subscription, nil, nil)
	app.deliver(t)
	app.deliver(t)

	published := owner.wantNews(notification.KindVideoPublished)[0]
	news := subscriber.wantNews(notification.KindNewVideo)[0]
	if text(news.Payload.VideoTitle) != text(published.Payload.VideoTitle) || text(news.Payload.ChannelTitle) != channel.Title {
		t.Errorf("payload = %+v, want the titles", news.Payload)
	}
	stranger.wantNews()
	late.wantNews()
	moderator.wantNews()
	subscriber.wantUnread(1)
	stranger.wantUnread(0)

	// A new title hides the video until the check.
	owner.want(http.StatusOK, "PUT", path,
		object{"title": "Таємна назва", "description": "", "categoryId": app.categoryID(t), "tags": []string{}}, nil)
	hidden := subscriber.wantNews(notification.KindNewVideo)[0]
	if hidden.Payload != (notificationPayloadBody{}) {
		t.Errorf("payload of a hidden video = %+v, want nothing", hidden.Payload)
	}
	if got := owner.wantNews(notification.KindVideoPublished)[0]; text(got.Payload.VideoTitle) != "Таємна назва" {
		t.Errorf("the author sees %q, want the title", text(got.Payload.VideoTitle))
	}

	// The second publication is news only for the author.
	moderator.decide(http.StatusNoContent, app.queueCheck(t, "video", q.content, nil, nil), "allow", "")
	app.deliver(t)
	owner.wantNews(notification.KindVideoPublished, notification.KindVideoPublished)
	subscriber.wantNews(notification.KindNewVideo)
	late.wantNews()

	owner.want(http.StatusNoContent, "DELETE", path, nil, nil)
	app.deliver(t)
	for _, item := range append(subscriber.notifications(), owner.notifications()...) {
		if item.Payload != (notificationPayloadBody{}) {
			t.Errorf("payload of a deleted video = %+v, want nothing", item.Payload)
		}
	}
}

func TestRejectionHidesModerator(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	moderator, moderatorUser := app.moderator(t)
	q := app.queuedVideo(t, owner)
	moderator.decide(http.StatusNoContent, q, "reject", "Чужа музика")
	app.deliver(t)

	item := owner.wantNews(notification.KindVideoRejected)[0]
	if text(item.Payload.Reason) != "Чужа музика" {
		t.Errorf("reason = %q", text(item.Payload.Reason))
	}
	if raw := owner.text(http.StatusOK, "/notifications"); strings.Contains(raw, moderatorUser.ID.String()) {
		t.Errorf("the answer names the moderator: %s", raw)
	}
	var stored string
	if err := app.pool.QueryRow(t.Context(), "SELECT payload::text FROM notifications").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, moderatorUser.ID.String()) || strings.Contains(stored, "музика") {
		t.Errorf("the stored payload has more than identifiers: %s", stored)
	}
}

func TestCommentNotifications(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())
	moderator, _ := app.moderator(t)

	good := app.queuedComment(t, viewer, videoID)
	moderator.decide(http.StatusNoContent, good, "allow", "")
	moderator.decide(http.StatusNoContent, app.queuedComment(t, owner, videoID), "allow", "")
	app.deliver(t)
	item := owner.wantNews(notification.KindNewComment)[0]
	if text(item.Payload.CommentBody) != "Дивіться a.com" || text(item.Payload.CommentAuthor) != "Тест" {
		t.Errorf("payload = %+v, want the comment", item.Payload)
	}
	viewer.wantNews()

	// The new text is not shown before the check, and it is not a new comment after it.
	comment := "/comments/" + good.content.String()
	viewer.want(http.StatusAccepted, "PUT", comment, object{"body": "Інший текст"}, nil)
	if got := owner.notifications()[0].Payload; got.CommentBody != nil || got.CommentAuthor != nil {
		t.Errorf("payload = %+v, want no hidden comment", got)
	}
	moderator.decide(http.StatusNoContent, app.queueCheck(t, "comment", good.content, nil, nil), "allow", "")
	app.deliver(t)
	owner.wantNews(notification.KindNewComment)

	bad := app.queuedComment(t, viewer, videoID)
	moderator.decide(http.StatusNoContent, bad, "reject", "Реклама")
	app.deliver(t)
	rejected := viewer.wantNews(notification.KindCommentRejected)[0]
	if text(rejected.Payload.Reason) != "Реклама" || text(rejected.Payload.CommentBody) != "Дивіться a.com" {
		t.Errorf("payload = %+v, want the reason and the text", rejected.Payload)
	}
	owner.wantNews(notification.KindNewComment)
	viewer.want(http.StatusNoContent, "DELETE", "/comments/"+bad.content.String(), nil, nil)
	if got := viewer.notifications()[0].Payload; got.CommentBody != nil || got.Reason != nil {
		t.Errorf("payload of a deleted comment = %+v", got)
	}
}

func TestEveryFailureIsNews(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.newVideo(t, owner).ID
	for range 2 {
		event, err := json.Marshal(outbox.VideoStatusEvent{
			ChangeID: uuid.New(), VideoID: id, ContentVersion: 1, Status: string(video.StatusFailed), FailureCode: "too_long",
		})
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := app.notifier.HandleVideoStatus(t.Context(), event); err != nil {
				t.Fatal(err)
			}
		}
	}
	items := owner.wantNews(notification.KindVideoFailed, notification.KindVideoFailed)
	if text(items[0].Payload.Reason) != "too_long" {
		t.Errorf("reason = %q, want the code", text(items[0].Payload.Reason))
	}
}

func TestReadAndOldNotifications(t *testing.T) {
	app := newTestApp(t)
	c, other := app.client(t), app.client(t)
	user, otherUser := c.register(newEmail()), other.register(newEmail())
	add := func(userID uuid.UUID, age string) {
		t.Helper()
		_, err := app.pool.Exec(t.Context(), `
			INSERT INTO notifications (user_id, kind, payload, dedup_key, created_at)
			VALUES ($1, 'new_video', jsonb_build_object('videoId', gen_random_uuid()), gen_random_uuid(), now() - $2::text::interval)`,
			userID, age)
		if err != nil {
			t.Fatal(err)
		}
	}
	add(user.ID, "91 days")
	add(user.ID, "89 days")
	add(user.ID, "2 minutes")
	add(otherUser.ID, "2 minutes")
	seen := c.notifications()
	add(user.ID, "0 minutes") // comes after the page is loaded

	c.want(http.StatusBadRequest, "POST", "/notifications/read", object{}, nil)
	c.want(http.StatusNoContent, "POST", "/notifications/read", object{"until": seen[0].CreatedAt}, nil)
	c.wantUnread(1)
	other.wantUnread(1)

	if err := app.notifier.Clean(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := len(c.notifications()); got != 3 {
		t.Errorf("%d notifications are left, want 3", got)
	}

	var first, second pageBody[notificationBody]
	c.want(http.StatusOK, "GET", "/notifications?limit=2", nil, &first)
	c.want(http.StatusOK, "GET", "/notifications?limit=2&cursor="+*first.NextCursor, nil, &second)
	if len(first.Items) != 2 || len(second.Items) != 1 || second.NextCursor != nil {
		t.Errorf("pages have %d and %d items, want 2 and 1", len(first.Items), len(second.Items))
	}
}

// events is an open stream. The channel is closed when the server ends it.
func (c *client) openStream(path string) <-chan string {
	c.t.Helper()
	req, err := http.NewRequestWithContext(c.t.Context(), "GET", c.url+path, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		c.t.Fatalf("GET %s: status = %d, want a stream", path, resp.StatusCode)
	}
	events := make(chan string, 1000)
	go func() {
		defer close(events)
		defer func() { _ = resp.Body.Close() }()
		lines := bufio.NewScanner(resp.Body)
		var name string
		for lines.Scan() {
			if value, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				name = value
			}
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				events <- name + " " + data
			}
		}
	}()
	return events
}

// wantEvent waits for the event and returns the others that came before it.
func wantEvent(t *testing.T, events <-chan string, want string) []string {
	t.Helper()
	var before []string
	timeout := time.After(10 * time.Second)
	for {
		select {
		case got, ok := <-events:
			if !ok {
				t.Fatalf("the stream ended before %q", want)
			}
			if got == want {
				return before
			}
			if got != "ping {}" && got != "sync {}" {
				before = append(before, got)
			}
		case <-timeout:
			t.Fatalf("no event %q", want)
		}
	}
}

func wantEnd(t *testing.T, events <-chan string) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("the stream is still open")
		}
	}
}

func TestStreamDeliversOwnEvents(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	other, _ := app.author(t)
	guest := app.client(t)
	guest.want(http.StatusUnauthorized, "GET", "/notifications/stream", nil, nil)

	ownerEvents, otherEvents := owner.openStream("/notifications/stream"), other.openStream("/notifications/stream")
	wantEvent(t, ownerEvents, "ping {}") // the hub is subscribed long before the first ping
	moderator, _ := app.moderator(t)
	first, second := app.queuedVideo(t, owner), app.queuedVideo(t, other)
	moderator.decide(http.StatusNoContent, first, "allow", "")
	app.deliver(t)
	status := func(q queued) string { return `video_status {"videoId":"` + q.content.String() + `"}` }
	wantEvent(t, ownerEvents, status(first))

	moderator.decide(http.StatusNoContent, second, "reject", "Ні")
	app.deliver(t)
	before := wantEvent(t, otherEvents, status(second))
	if slices.Contains(before, status(first)) {
		t.Errorf("the stream has events of another user: %v", before)
	}
}

func TestCommentStream(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	path := "/videos/" + videoID.String() + "/comments/stream"
	viewer, author := app.client(t), app.client(t)
	viewer.register(newEmail())
	author.register(newEmail())
	app.client(t).want(http.StatusUnauthorized, "GET", path, nil, nil)
	hidden := app.newVideo(t, owner)
	viewer.want(http.StatusNotFound, "GET", "/videos/"+hidden.ID.String()+"/comments/stream", nil, nil)

	viewerEvents, authorEvents := viewer.openStream(path), author.openStream(path)
	wantEvent(t, viewerEvents, "ping {}")
	wantEvent(t, authorEvents, "ping {}")
	moderator, _ := app.moderator(t)
	event := `comment {"videoId":"` + videoID.String() + `"}`

	moderator.decide(http.StatusNoContent, app.queuedComment(t, author, videoID), "reject", "Реклама")
	app.deliver(t)
	wantEvent(t, authorEvents, event)
	quiet := time.After(300 * time.Millisecond)
	for waiting := true; waiting; {
		select {
		case got := <-viewerEvents:
			if got == event {
				t.Error("others learn about a rejected comment")
			}
		case <-quiet:
			waiting = false
		}
	}
	moderator.decide(http.StatusNoContent, app.queuedComment(t, author, videoID), "allow", "")
	app.deliver(t)
	wantEvent(t, viewerEvents, event)

	// The stream ends when the video is hidden.
	app.setStatus(t, videoID, video.StatusReview)
	wantEnd(t, viewerEvents)
}

func TestStreamEndsWithSession(t *testing.T) {
	app := newTestApp(t)
	admin, _ := app.admin(t)
	for _, tc := range []struct {
		name string
		end  func(c *client, user userBody)
	}{
		{"sign-out", func(c *client, _ userBody) {
			c.want(http.StatusNoContent, "POST", "/auth/logout", nil, nil)
		}},
		{"block", func(_ *client, user userBody) {
			admin.want(http.StatusOK, "PATCH", "/admin/users/"+user.ID.String(), object{"isBlocked": true}, nil)
		}},
		{"expiration", func(_ *client, user userBody) {
			if _, err := app.pool.Exec(t.Context(), "UPDATE sessions SET expires_at = now() WHERE user_id = $1", user.ID); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := app.client(t)
			user := c.register(newEmail())
			events := c.openStream("/notifications/stream")
			wantEvent(t, events, "ping {}")
			tc.end(c, user)
			wantEnd(t, events)
			c.want(http.StatusUnauthorized, "GET", "/notifications/stream", nil, nil)
		})
	}
}

func TestStreamLimit(t *testing.T) {
	app := newTestApp(t)
	c, other := app.client(t), app.client(t)
	c.register(newEmail())
	other.register(newEmail())
	for range 8 {
		c.openStream("/notifications/stream")
	}
	c.want(http.StatusTooManyRequests, "GET", "/notifications/stream", nil, nil)
	other.openStream("/notifications/stream")

	owner, _ := app.author(t)
	for range 3 {
		c.openStream("/videos/" + app.publishedVideo(t, owner).String() + "/comments/stream")
	}
	c.want(http.StatusTooManyRequests, "GET", "/videos/"+app.publishedVideo(t, owner).String()+"/comments/stream", nil, nil)
}

func TestStreamSurvivesRedisFailure(t *testing.T) {
	app := newTestApp(t)
	c, other := app.client(t), app.client(t)
	user := c.register(newEmail())
	other.register(newEmail())
	events := c.openStream("/notifications/stream")
	wantEvent(t, events, "ping {}")

	app.cutRedis()
	// Whatever happened in between, the page reads everything again.
	wantEvent(t, events, "sync {}")
	if _, err := app.pool.Exec(t.Context(), `
		INSERT INTO notifications (user_id, kind, payload, dedup_key) VALUES ($1, 'new_video', '{}', 'x')`, user.ID); err != nil {
		t.Fatal(err)
	}
	c.want(http.StatusNoContent, "POST", "/notifications/read", object{"until": time.Now().Add(time.Minute)}, nil)
	wantEvent(t, events, "notification {}")
}

func TestShutdownDoesNotWaitForStreams(t *testing.T) {
	app := newTestApp(t)
	c := app.client(t)
	c.register(newEmail())
	events := c.openStream("/notifications/stream")
	wantEvent(t, events, "ping {}")

	app.stop()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := app.srv.Config.Shutdown(ctx); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Fatalf("shutdown: %v", err)
	}
	wantEnd(t, events)
}
