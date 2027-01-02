package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func postPath(id uuid.UUID) string { return "/posts/" + id.String() }

func (in postInput) json() object {
	return object{
		"body": in.Body, "imageIds": append([]uuid.UUID{}, in.ImageIDs...), "videoId": in.VideoID,
		"options": append([]string{}, in.Options...),
	}
}

func (c *client) newPost(in postInput) uuid.UUID {
	c.t.Helper()
	var created postBody
	c.want(http.StatusAccepted, "POST", "/studio/posts", in.json(), &created)
	return created.ID
}

func (c *client) editPost(status int, id uuid.UUID, in postInput) {
	c.t.Helper()
	c.want(status, "PUT", "/studio"+postPath(id), in.json(), nil)
}

func (c *client) post(id uuid.UUID) postBody {
	c.t.Helper()
	var found postBody
	c.want(http.StatusOK, "GET", postPath(id), nil, &found)
	return found
}

func (c *client) posts(path string) []postBody {
	c.t.Helper()
	var page pageBody[postBody]
	c.want(http.StatusOK, "GET", path, nil, &page)
	return page.Items
}

func (c *client) wantPosts(path string, want ...string) {
	c.t.Helper()
	got := []string{}
	for _, p := range c.posts(path) {
		got = append(got, p.Body)
	}
	if !slices.Equal(got, want) {
		c.t.Errorf("%s = %q, want %q", path, got, want)
	}
}

func requireFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
}

func (c *client) uploadImage(data []byte) uuid.UUID {
	c.t.Helper()
	var target struct {
		ID  uuid.UUID
		URL string
	}
	c.want(http.StatusCreated, "POST", "/studio/post-images",
		object{"contentType": "image/png", "sizeBytes": len(data)}, &target)
	if status := put(c.t, target.URL, "image/png", data); status != http.StatusOK {
		c.t.Fatalf("upload: status = %d", status)
	}
	return target.ID
}

func picture(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 60, 40))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// runPosts does the work of the worker for all posts that wait. Every event comes twice.
func (a *testApp) runPosts(t *testing.T, verdict string) {
	t.Helper()
	processor := post.NewProcessor(a.pool, a.files, a.logger)
	a.eachPost(t, post.StatusProcessing, processor.HandleSubmitted)

	external := uuid.New()
	a.moderation.set(func() {
		a.moderation.next = &storedCheck{ID: external, Verdict: verdict, Findings: []object{}, Items: []object{
			{"position": 0, "label": "post", "kind": "text", "text": "Перевірений допис", "imageUrl": nil},
			{"position": 1, "label": "image", "kind": "image", "text": nil, "imageUrl": "http://s3/image"},
		}}
		a.moderation.checks[external] = a.moderation.next
	})
	client, err := moderation.NewClient(a.moderation.url, "key")
	if err != nil {
		t.Fatal(err)
	}
	a.eachPost(t, post.StatusModeration, moderation.NewChecker(a.pool, a.files, client, a.logger).HandlePost)
	a.cleanPosts(t)
}

func (a *testApp) eachPost(t *testing.T, status post.Status, handle func(context.Context, json.RawMessage) error) {
	t.Helper()
	var payloads []json.RawMessage
	err := a.pool.QueryRow(t.Context(), `
		SELECT COALESCE(array_agg(json_build_object('postId', id, 'contentVersion', content_version)), '{}')
		FROM posts WHERE status = $1`, string(status)).Scan(&payloads)
	if err != nil {
		t.Fatal(err)
	}
	for _, payload := range payloads {
		for range 2 {
			if err := handle(t.Context(), payload); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// cleanPosts deletes what no post needs, as the worker does after every result.
func (a *testApp) cleanPosts(t *testing.T) {
	t.Helper()
	processor := post.NewProcessor(a.pool, a.files, a.logger)
	// Not a map, its order is random: the first step asks for the second.
	for _, step := range []struct {
		topic  outbox.Topic
		handle func(context.Context, json.RawMessage) error
	}{
		{outbox.PostChecked, processor.HandleChecked},
		{outbox.PostImagesRemoved, processor.HandleImagesRemoved},
	} {
		var payloads []json.RawMessage
		if err := a.pool.QueryRow(t.Context(),
			"SELECT COALESCE(array_agg(payload ORDER BY id), '{}') FROM outbox_events WHERE topic = $1", string(step.topic)).Scan(&payloads); err != nil {
			t.Fatal(err)
		}
		for _, payload := range payloads {
			if err := step.handle(t.Context(), payload); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (a *testApp) postFiles(t *testing.T, imageID uuid.UUID) []string {
	t.Helper()
	keys, err := a.files.Keys(t.Context(), "posts/"+imageID.String()+"/")
	if err != nil {
		t.Fatal(err)
	}
	for i := range keys {
		keys[i] = keys[i][strings.LastIndex(keys[i], "/")+1:]
	}
	return keys
}

func (a *testApp) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := a.pool.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func fetch(t *testing.T, url string) (contentType string, data []byte) {
	t.Helper()
	resp, err := http.Get(url) //nolint:gosec,noctx // a link of the test storage
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err = io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("image: status = %d, error = %v", resp.StatusCode, err)
	}
	return resp.Header.Get("Content-Type"), data
}

func TestPostIsCheckedBeforeOthersSeeIt(t *testing.T) {
	requireFFmpeg(t)
	app := newTestApp(t)
	owner, ch := app.author(t)
	app.approve(t, "channel", ch.ID)
	fan, guest := app.viewer(t), app.client(t)
	fan.want(http.StatusNoContent, "PUT", "/channels/"+ch.ID.String()+"/subscription", nil, nil)
	videoID := app.publishedVideo(t, owner)
	imageID := owner.uploadImage(picture(t))
	ofChannel, feed := "/channels/"+ch.ID.String()+"/posts", "/subscriptions/posts"

	id := owner.newPost(postInput{Body: " Новий сезон ", ImageIDs: []uuid.UUID{imageID}, VideoID: &videoID})
	first := owner.post(id)
	if first.Check == nil || first.Check.Status != post.StatusProcessing || first.Check.IsVisible || first.PublishedAt != nil ||
		len(first.Images) != 1 || first.Images[0].URL != nil || first.Video == nil || first.Body != "Новий сезон" {
		t.Fatalf("new post = %+v", first)
	}
	wantHidden := func() {
		t.Helper()
		guest.want(http.StatusNotFound, "GET", postPath(id), nil, nil)
		fan.want(http.StatusNotFound, "PUT", postPath(id)+"/like", nil, nil)
		fan.wantPosts(ofChannel)
		fan.wantPosts(feed)
		app.deliver(t)
		fan.wantNews()
	}
	wantHidden()
	app.runPosts(t, "review")
	wantHidden()
	owner.wantPosts(ofChannel, "Новий сезон")
	if got := app.postFiles(t, imageID); !slices.Equal(got, []string{"image"}) {
		t.Errorf("files = %v, want only the converted image", got)
	}
	if sent := app.moderation.sent; len(sent) != 2 || sent[0]["text"] != "Новий сезон" || sent[1]["kind"] != "image" {
		t.Errorf("sent to moderation: %d items", len(sent))
	}

	moderator, _ := app.moderator(t)
	item := moderator.onlyItem("")
	if item.ContentType != moderation.ContentPost || item.PostID == nil || *item.PostID != id || item.VideoID != nil ||
		item.Texts[0].Text != "Перевірений допис" || len(item.FrameURLs) != 1 {
		t.Fatalf("item = %+v", item)
	}
	if kind, _ := fetch(t, item.FrameURLs[0]); kind != "image/jpeg" {
		t.Errorf("the image in the queue is %s", kind)
	}
	if seen := moderator.post(id); seen.Check != nil || len(seen.Images) != 1 {
		t.Errorf("the moderator sees %+v", seen)
	}
	moderator.wantPosts(ofChannel)
	moderator.decideItem(http.StatusNoContent, item, "allow", "")

	seen := guest.post(id)
	if seen.Check != nil || seen.PublishedAt == nil || seen.IsEdited || seen.Video == nil || seen.Video.ID != videoID ||
		len(seen.Images) != 1 || *seen.Images[0].Width != 60 || *seen.Images[0].Height != 40 {
		t.Fatalf("published post = %+v", seen)
	}
	if kind, data := fetch(t, *seen.Images[0].URL); kind != "image/jpeg" || !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		t.Errorf("image: %s, %d bytes", kind, len(data))
	}
	fan.wantPosts(feed, "Новий сезон")
	app.deliver(t)
	app.deliver(t)
	if news := fan.wantNews(notification.KindNewPost)[0]; text(news.Payload.PostBody) != "Новий сезон" || *news.Payload.PostID != id {
		t.Errorf("news = %+v", news)
	}
	app.setStatus(t, videoID, video.StatusRejected)
	if seen := guest.post(id); seen.Video != nil {
		t.Errorf("a hidden video is in the post: %+v", seen.Video)
	}

	// Others see the old version until the new one is approved.
	owner.editPost(http.StatusAccepted, id, postInput{Body: "Погана правка"})
	app.runPosts(t, "reject")
	if mine := owner.post(id); mine.Body != "Погана правка" || mine.Check.Status != post.StatusRejected ||
		text(mine.Check.Reason) != "post_violation" || !mine.Check.IsVisible {
		t.Errorf("the author sees %+v %+v", mine, mine.Check)
	}
	if seen := guest.post(id); seen.Body != "Новий сезон" || len(seen.Images) != 1 {
		t.Errorf("a guest sees %+v", seen)
	}
	app.deliver(t)
	owner.wantNews(notification.KindPostRejected)

	owner.editPost(http.StatusAccepted, id, postInput{Body: "Добра правка"})
	app.runPosts(t, "allow")
	if seen := guest.post(id); seen.Body != "Добра правка" || !seen.IsEdited || len(seen.Images) != 0 {
		t.Errorf("a guest sees %+v", seen)
	}
	app.deliver(t)
	fan.wantNews(notification.KindNewPost)
	if got := app.postFiles(t, imageID); len(got) != 0 {
		t.Errorf("files of a removed image = %v", got)
	}
}

func TestBrokenImage(t *testing.T) {
	requireFFmpeg(t)
	app := newTestApp(t)
	owner, _ := app.author(t)
	imageID := owner.uploadImage([]byte("<svg/>"))
	id := owner.newPost(postInput{Body: "Фото", ImageIDs: []uuid.UUID{imageID}})
	app.runPosts(t, "allow")
	if got := owner.post(id); got.Check.Status != post.StatusFailed || got.Check.IsVisible {
		t.Errorf("check = %+v", got.Check)
	}
	app.deliver(t)
	owner.wantNews(notification.KindPostFailed)
	owner.editPost(http.StatusAccepted, id, postInput{Body: "Без фото"})
	app.runPosts(t, "allow")
	if got := app.client(t).post(id); got.Body != "Без фото" || got.IsEdited {
		t.Errorf("post = %+v", got)
	}
	if got := app.postFiles(t, imageID); len(got) != 0 {
		t.Errorf("files = %v", got)
	}
}

func TestPostInput(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	other, _ := app.author(t)
	foreignVideo := app.publishedVideo(t, other)
	foreignImage := other.uploadImage([]byte("x"))
	five := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	for field, inputs := range map[string][]postInput{
		"body":     {{Body: " "}, {Body: strings.Repeat("ї", post.MaxLength+1)}},
		"imageIds": {{Body: "a", ImageIDs: five}, {Body: "a", ImageIDs: []uuid.UUID{foreignImage}}, {Body: "a", ImageIDs: []uuid.UUID{five[0], five[0]}}},
		"videoId":  {{Body: "a", VideoID: &foreignVideo}},
		"options": {
			{Body: "a", Options: []string{"1"}}, {Body: "a", Options: []string{"1", "2", "3", "4", "5", "6"}},
			{Body: "a", Options: []string{"Так", " Так "}}, {Body: "a", Options: []string{"1", ""}},
			{Body: "a", Options: []string{"1", "2"}, ImageIDs: five[:1]},
		},
	} {
		for _, in := range inputs {
			var answer errorBody
			owner.want(http.StatusBadRequest, "POST", "/studio/posts", in.json(), &answer)
			if answer.Fields[field] == "" {
				t.Errorf("%+v: fields = %v, want %s", in, answer.Fields, field)
			}
		}
	}
	for _, bad := range []object{{"contentType": "image/svg+xml", "sizeBytes": 10}, {"contentType": "image/png", "sizeBytes": 11 << 20}} {
		owner.want(http.StatusBadRequest, "POST", "/studio/post-images", bad, nil)
	}
	var target struct{ ID uuid.UUID }
	owner.want(http.StatusCreated, "POST", "/studio/post-images", object{"contentType": "image/png", "sizeBytes": 10}, &target)
	var answer errorBody
	owner.want(http.StatusConflict, "POST", "/studio/posts", postInput{Body: "a", ImageIDs: []uuid.UUID{target.ID}}.json(), &answer)
	if answer.Code != "image_not_uploaded" {
		t.Errorf("code = %q", answer.Code)
	}

	// An image belongs to one post, and one without a post is deleted after a day.
	used, unused := owner.uploadImage([]byte("x")), owner.uploadImage([]byte("x"))
	owner.newPost(postInput{Body: "a", ImageIDs: []uuid.UUID{used}})
	owner.want(http.StatusBadRequest, "POST", "/studio/posts", postInput{Body: "b", ImageIDs: []uuid.UUID{used}}.json(), nil)
	app.exec(t, "UPDATE post_images SET created_at = now() - interval '25 hours'")
	owner.uploadImage([]byte("x"))
	app.cleanPosts(t)
	if len(app.postFiles(t, unused)) != 0 || len(app.postFiles(t, used)) != 1 || len(app.postFiles(t, foreignImage)) != 1 {
		t.Error("wrong images are deleted")
	}
}

func TestPostLimit(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	owner.want(http.StatusBadRequest, "POST", "/studio/posts", postInput{}.json(), nil) // does not count
	var last uuid.UUID
	for range 10 {
		last = owner.newPost(postInput{Body: "Допис"})
	}
	owner.want(http.StatusNoContent, "DELETE", "/studio"+postPath(last), nil, nil)
	resp := owner.want(http.StatusTooManyRequests, "POST", "/studio/posts", postInput{Body: "Зайвий"}.json(), nil)
	if resp.Header.Get("Retry-After") == "" {
		t.Error("Retry-After is missing")
	}
	other, _ := app.author(t)
	other.newPost(postInput{Body: "Інший канал"})
}

func (c *client) vote(status int, id uuid.UUID, option int) pollBody {
	c.t.Helper()
	var poll pollBody
	var out any
	if status == http.StatusOK {
		out = &poll
	}
	c.want(status, "PUT", postPath(id)+"/vote", object{"option": option}, out)
	return poll
}

func TestPoll(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	in := postInput{Body: "Що далі?", Options: []string{"Гори", "Море"}}
	id := owner.newPost(in)
	first, second := app.viewer(t), app.viewer(t)
	first.vote(http.StatusNotFound, id, 0)
	owner.vote(http.StatusNotFound, id, 0)
	app.runPosts(t, "allow")
	if labels := app.moderation.sent; len(labels) != 3 || labels[1]["text"] != "Гори" {
		t.Errorf("sent to moderation: %v", labels)
	}

	first.vote(http.StatusBadRequest, id, 2)
	first.want(http.StatusBadRequest, "PUT", postPath(id)+"/vote", object{}, nil)
	app.client(t).want(http.StatusUnauthorized, "PUT", postPath(id)+"/vote", object{"option": 0}, nil)
	if got := first.vote(http.StatusOK, id, 1); *got.Options[1].Votes != 1 || *got.OwnOption != 1 || got.VoteCount != 1 {
		t.Errorf("poll = %+v", got)
	}
	first.vote(http.StatusOK, id, 1) // a double click
	first.vote(http.StatusConflict, id, 0)

	for name, c := range map[string]*client{"guest": app.client(t), "before the vote": second} {
		if poll := c.post(id).Poll; poll.Options[1].Votes != nil || poll.VoteCount != 1 || poll.OwnOption != nil {
			t.Errorf("%s: poll = %+v", name, poll)
		}
	}
	if poll := owner.post(id).Poll; *poll.Options[1].Votes != 1 || poll.OwnOption != nil {
		t.Errorf("the author sees %+v", poll)
	}

	in.Options = []string{"Гори", "Ліс"}
	var answer errorBody
	owner.want(http.StatusConflict, "PUT", "/studio"+postPath(id), in.json(), &answer)
	if answer.Code != "poll_published" {
		t.Errorf("code = %q", answer.Code)
	}
	owner.editPost(http.StatusAccepted, id, postInput{Body: "Куди далі?", Options: []string{"Гори", "Море"}})
	app.runPosts(t, "allow")
	if got := first.post(id); got.Body != "Куди далі?" || got.Poll.VoteCount != 1 {
		t.Errorf("edited poll = %+v", got)
	}
	plain := owner.newPost(postInput{Body: "Без опитування"})
	app.runPosts(t, "allow")
	first.vote(http.StatusNotFound, plain, 0)
}

func TestParallelVotes(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := owner.newPost(postInput{Body: "Що далі?", Options: []string{"1", "2"}})
	app.runPosts(t, "allow")
	viewer := app.viewer(t)
	statuses := make([]int, 10)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() {
			statuses[i] = viewer.do("PUT", postPath(id)+"/vote", object{"option": i % 2}, nil).StatusCode
		})
	}
	wg.Wait()
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{200, 200, 200, 200, 200, 409, 409, 409, 409, 409}) {
		t.Errorf("statuses = %v, want one option accepted", statuses)
	}
	if got := viewer.post(id).Poll; got.VoteCount != 1 {
		t.Errorf("votes = %d, want 1", got.VoteCount)
	}
}

func TestPinnedPost(t *testing.T) {
	app := newTestApp(t)
	owner, ch := app.author(t)
	ofChannel := "/channels/" + ch.ID.String() + "/posts"
	ids := []uuid.UUID{}
	for _, body := range []string{"1", "2", "3"} {
		ids = append(ids, owner.newPost(postInput{Body: body}))
		app.runPosts(t, "allow")
	}
	hidden := owner.newPost(postInput{Body: "4"})
	pin := func(c *client, id uuid.UUID) int {
		return c.do("PUT", "/studio"+postPath(id)+"/pin", nil, nil).StatusCode
	}
	if got := pin(owner, hidden); got != http.StatusConflict {
		t.Errorf("a hidden post: status = %d", got)
	}
	guest := app.client(t)
	pin(owner, ids[0])
	guest.wantPosts(ofChannel, "1", "3", "2")
	var page pageBody[postBody]
	guest.want(http.StatusOK, "GET", ofChannel+"?limit=1", nil, &page)
	if len(page.Items) != 2 || page.NextCursor == nil {
		t.Fatalf("the first page = %+v", page)
	}
	guest.wantPosts(ofChannel+"?limit=5&cursor="+*page.NextCursor, "2")

	var wg sync.WaitGroup
	for range 3 {
		for _, id := range ids {
			wg.Go(func() {
				if got := pin(owner, id); got != http.StatusNoContent {
					t.Errorf("status = %d", got)
				}
			})
		}
	}
	wg.Wait()
	if n := app.count(t, "SELECT count(*) FROM posts WHERE is_pinned"); n != 1 {
		t.Errorf("%d pinned posts", n)
	}
	for _, id := range ids {
		owner.want(http.StatusNoContent, "DELETE", "/studio"+postPath(id)+"/pin", nil, nil)
	}
	guest.wantPosts(ofChannel, "3", "2", "1")
}

// A published post with an image, a comment and a like of a fan.
func (a *testApp) livelyPost(t *testing.T, owner, fan *client) (id, imageID, commentID uuid.UUID) {
	t.Helper()
	imageID = owner.uploadImage(picture(t))
	id = owner.newPost(postInput{Body: "Таємний текст", ImageIDs: []uuid.UUID{imageID}})
	a.runPosts(t, "allow")
	fan.want(http.StatusNoContent, "PUT", postPath(id)+"/like", nil, nil)
	fan.want(http.StatusNoContent, "PUT", postPath(id)+"/like", nil, nil)
	var created commentBody
	fan.want(http.StatusAccepted, "POST", postPath(id)+"/comments", object{"body": "Коментар фаната"}, &created)
	a.checkComment(t, created.ID, "allow")
	return id, imageID, created.ID
}

func TestReportedPostIsNowhere(t *testing.T) {
	requireFFmpeg(t)
	app := newTestApp(t)
	owner, ch := app.author(t)
	fan, guest := app.viewer(t), app.client(t)
	fan.want(http.StatusNoContent, "PUT", "/channels/"+ch.ID.String()+"/subscription", nil, nil)
	id, imageID, commentID := app.livelyPost(t, owner, fan)
	var reply commentBody
	owner.want(http.StatusAccepted, "POST", postPath(id)+"/comments", object{"body": "Відповідь", "replyToId": commentID}, &reply)
	app.checkComment(t, reply.ID, "allow")
	app.deliver(t)
	app.deliver(t)
	fan.wantNews(notification.KindCommentReply, notification.KindNewPost)
	if news := owner.wantNews(notification.KindNewComment)[0]; *news.Payload.PostID != id || text(news.Payload.CommentBody) != "Коментар фаната" {
		t.Errorf("news = %+v", news)
	}
	if got := guest.post(id); got.LikeCount != 1 || got.CommentCount != 2 || got.IsLiked {
		t.Errorf("post = %+v", got)
	}
	// The same identifier under a video finds nothing.
	guest.want(http.StatusNotFound, "GET", "/videos/"+id.String()+"/comments", nil, nil)
	guest.want(http.StatusNotFound, "GET", postPath(uuid.New())+"/comments/"+commentID.String(), nil, nil)

	events := fan.openStream(postPath(id) + "/comments/stream")
	wantEvent(t, events, "ping {}")
	if !fan.report("post", id, "spam", "") || fan.report("post", id, "spam", "") {
		t.Error("the first report must be new and the second one not")
	}
	owner.want(http.StatusForbidden, "POST", "/reports/post/"+id.String(), object{"reason": "spam", "details": ""}, nil)
	moderator, _ := app.moderator(t)
	item := moderator.onlyItem("?source=report")
	if len(item.FrameURLs) != 1 || len(item.Texts) == 0 {
		t.Errorf("the report shows %+v", item)
	}
	moderator.decideItem(http.StatusNoContent, item, "reject", "Реклама")
	app.cleanPosts(t)
	app.deliver(t)

	wantEnd(t, events)
	fan.wantPosts("/subscriptions/posts")
	guest.wantPosts("/channels/" + ch.ID.String() + "/posts")
	for _, path := range []string{"", "/comments", "/comments/" + commentID.String(), "/comments/" + commentID.String() + "/replies", "/comments/stream"} {
		fan.want(http.StatusNotFound, "GET", postPath(id)+path, nil, nil)
	}
	fan.want(http.StatusNotFound, "PUT", postPath(id)+"/like", nil, nil)
	fan.want(http.StatusNotFound, "POST", postPath(id)+"/comments", object{"body": "Ще"}, nil)
	fan.want(http.StatusNotFound, "PUT", "/comments/"+commentID.String(), object{"body": "Ще"}, nil)
	for _, news := range fan.notifications() {
		if news.Payload != (notificationPayloadBody{}) {
			t.Errorf("%s shows a hidden post: %+v", news.Kind, news.Payload)
		}
	}
	for _, path := range []string{"/notifications", "/subscriptions/posts", "/channels/" + ch.ID.String() + "/posts"} {
		if raw := fan.raw(path); strings.Contains(raw, imageID.String()) || strings.Contains(raw, "Таємний") {
			t.Errorf("%s has the hidden post: %s", path, raw)
		}
	}
	if news := owner.notifications()[0]; news.Kind != notification.KindPostRejected || text(news.Payload.Reason) != "Реклама" {
		t.Errorf("the author gets %+v", news)
	}

	owner.appeal(http.StatusCreated, "post", id, "Це не реклама")
	owner.appeal(http.StatusConflict, "post", id, "Ще раз")
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem("?source=appeal"), "allow", "Згоден")
	app.deliver(t)
	if got := guest.post(id); got.IsEdited || got.CommentCount != 2 || len(got.Images) != 1 {
		t.Errorf("the returned post = %+v", got)
	}
	if news := owner.notifications()[0]; news.Kind != notification.KindAppealApproved || text(news.Payload.AppealAbout) != "post" {
		t.Errorf("the author gets %+v", news)
	}
}

func TestReportOfOldVersion(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	fan, guest := app.viewer(t), app.client(t)
	id := owner.newPost(postInput{Body: "Стара версія"})
	app.runPosts(t, "allow")
	fan.report("post", id, "spam", "")
	owner.editPost(http.StatusAccepted, id, postInput{Body: "Нова версія"})
	app.runPosts(t, "review")

	moderator, _ := app.moderator(t)
	if n := len(moderator.queue("").Items); n != 2 {
		t.Fatalf("%d items, want the report and the check", n)
	}
	report := moderator.onlyItem("?source=report")
	if report.ContentVersion != 1 {
		t.Errorf("report = %+v", report)
	}
	moderator.decideItem(http.StatusNoContent, report, "reject", "Реклама")
	guest.want(http.StatusNotFound, "GET", postPath(id), nil, nil)
	if got := owner.post(id); got.Check.Status != post.StatusReview || got.Check.IsVisible {
		t.Errorf("check = %+v", got.Check)
	}
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "allow", "")
	if got := guest.post(id); got.Body != "Нова версія" || !got.IsEdited {
		t.Errorf("post = %+v", got)
	}

	// After a confirmed report a new version goes to a person.
	owner.editPost(http.StatusAccepted, id, postInput{Body: "Третя версія"})
	app.runPosts(t, "allow")
	if got := guest.post(id); got.Body != "Третя версія" {
		t.Errorf("a person has allowed the version after the report, so %+v must be published", got)
	}
}

func TestEditAfterConfirmedReportNeedsPerson(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := owner.newPost(postInput{Body: "Погана версія"})
	app.runPosts(t, "allow")
	app.viewer(t).report("post", id, "spam", "")
	moderator, _ := app.moderator(t)
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "reject", "Реклама")
	owner.editPost(http.StatusAccepted, id, postInput{Body: "Майже така сама"})
	app.runPosts(t, "allow")
	if got := owner.post(id); got.Check.Status != post.StatusReview {
		t.Errorf("check = %+v, want a review", got.Check)
	}
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem("?source=check"), "allow", "")
	if got := app.client(t).post(id); !got.IsEdited {
		t.Errorf("post = %+v", got)
	}
}

func TestDeletePost(t *testing.T) {
	requireFFmpeg(t)
	app := newTestApp(t)
	owner, _ := app.author(t)
	fan := app.viewer(t)
	id, imageID, _ := app.livelyPost(t, owner, fan)
	app.deliver(t)
	fan.report("post", id, "spam", "")
	path := "/studio" + postPath(id)
	statuses := make([]int, 4)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() { statuses[i] = owner.do("DELETE", path, nil, nil).StatusCode })
	}
	wg.Wait()
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{204, 404, 404, 404}) {
		t.Errorf("statuses = %v", statuses)
	}
	app.runPosts(t, "allow") // late events change nothing
	for _, table := range []string{"posts", "post_versions", "post_images", "post_likes", "comments", "content_checks", "review_cases"} {
		if n := app.count(t, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%s has %d rows", table, n)
		}
	}
	if got := app.postFiles(t, imageID); len(got) != 0 {
		t.Errorf("files = %v", got)
	}
	if news := owner.wantNews(notification.KindNewComment)[0]; news.Payload != (notificationPayloadBody{}) {
		t.Errorf("news about a deleted post = %+v", news.Payload)
	}
}

func TestDeletedDuringConversion(t *testing.T) {
	requireFFmpeg(t)
	app := newTestApp(t)
	owner, _ := app.author(t)
	imageID := owner.uploadImage(picture(t))
	id := owner.newPost(postInput{Body: "Допис", ImageIDs: []uuid.UUID{imageID}})
	payload, err := json.Marshal(outbox.PostEvent{PostID: id, ContentVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- post.NewProcessor(app.pool, app.files, app.logger).HandleSubmitted(t.Context(), payload)
	}()
	time.Sleep(50 * time.Millisecond)
	owner.want(http.StatusNoContent, "DELETE", "/studio"+postPath(id), nil, nil)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	app.cleanPosts(t)
	if got := app.postFiles(t, imageID); len(got) != 0 {
		t.Errorf("files = %v", got)
	}
}

func TestNotificationsAboutPostsCanBeOff(t *testing.T) {
	app := newTestApp(t)
	owner, ch := app.author(t)
	on, off := app.viewer(t), app.viewer(t)
	for _, c := range []*client{on, off} {
		c.want(http.StatusNoContent, "PUT", "/channels/"+ch.ID.String()+"/subscription", nil, nil)
	}
	var settings notificationSettingsBody
	off.want(http.StatusOK, "GET", "/notifications/settings", nil, &settings)
	if !settings.NewPosts {
		t.Error("the news about posts must be on by default")
	}
	off.want(http.StatusBadRequest, "PUT", "/notifications/settings", object{}, nil)
	for range 2 {
		off.want(http.StatusOK, "PUT", "/notifications/settings", object{"newPosts": false}, &settings)
	}
	off.want(http.StatusOK, "GET", "/notifications/settings", nil, &settings)
	if settings.NewPosts {
		t.Error("the choice is not saved")
	}
	owner.newPost(postInput{Body: "Допис"})
	app.runPosts(t, "allow")
	app.deliver(t)
	on.wantNews(notification.KindNewPost)
	off.wantNews()

	moderator, _ := app.moderator(t)
	moderator.decide(http.StatusNoContent, app.queuedVideo(t, owner), "allow", "")
	app.deliver(t)
	off.wantNews(notification.KindNewVideo)
}
