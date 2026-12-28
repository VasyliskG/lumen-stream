package httpapi

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func commentsPath(videoID uuid.UUID) string {
	return "/videos/" + videoID.String() + "/comments"
}

func threadPath(videoID, threadID uuid.UUID) string {
	return commentsPath(videoID) + "/" + threadID.String()
}

func (c *client) reply(status int, videoID, to uuid.UUID, text string) commentBody {
	c.t.Helper()
	var created commentBody
	var out any
	if status == http.StatusAccepted {
		out = &created
	}
	c.want(status, "POST", commentsPath(videoID), object{"body": text, "replyToId": to}, out)
	return created
}

// newReply adds a reply and runs the worker with the given verdict.
func (a *testApp) newReply(t *testing.T, author *client, videoID, to uuid.UUID, text, verdict string) uuid.UUID {
	t.Helper()
	id := author.reply(http.StatusAccepted, videoID, to, text).ID
	a.checkComment(t, id, verdict)
	return id
}

func (c *client) replies(videoID, threadID uuid.UUID) []commentBody {
	c.t.Helper()
	var page pageBody[commentBody]
	c.want(http.StatusOK, "GET", threadPath(videoID, threadID)+"/replies", nil, &page)
	return page.Items
}

func (c *client) wantReplies(videoID, threadID uuid.UUID, want ...string) {
	c.t.Helper()
	got := []string{}
	for _, r := range c.replies(videoID, threadID) {
		got = append(got, r.Body)
	}
	if !slices.Equal(got, want) {
		c.t.Errorf("replies = %v, want %v", got, want)
	}
}

func (c *client) thread(videoID, id uuid.UUID) commentBody {
	c.t.Helper()
	var found commentBody
	c.want(http.StatusOK, "GET", threadPath(videoID, id), nil, &found)
	return found
}

func TestRepliesMakeOneLevel(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	alice, bob, guest := app.viewer(t), app.viewer(t), app.client(t)
	root := app.newComment(t, alice, videoID, "allow")

	first := app.newReply(t, bob, videoID, root, "Перша", "allow")
	app.newReply(t, alice, videoID, first, "Друга", "allow")
	hidden := bob.reply(http.StatusAccepted, videoID, first, "Чекає")
	if hidden.ThreadID == nil || *hidden.ThreadID != root || text(hidden.ReplyToName) != "Тест" {
		t.Errorf("a reply to a reply = %+v, want the same thread and the name", hidden)
	}

	// The replies are not among the comments, and only what everyone sees counts.
	if got := listAllComments(bob, videoID); len(got) != 1 {
		t.Errorf("comments = %v, want only the first level", got)
	}
	for name, tc := range map[string]struct {
		c         *client
		want      []string
		ownHidden bool
	}{
		"guest": {guest, []string{"Перша", "Друга"}, false},
		"alice": {alice, []string{"Перша", "Друга"}, false},
		"bob":   {bob, []string{"Перша", "Друга", "Чекає"}, true},
	} {
		tc.c.wantReplies(videoID, root, tc.want...)
		if got := tc.c.thread(videoID, root); got.ReplyCount != 2 || got.HasOwnHiddenReplies != tc.ownHidden {
			t.Errorf("%s: thread = %+v", name, got)
		}
	}
	replies := guest.replies(videoID, root)
	if replies[0].ReplyToName != nil || text(replies[1].ReplyToName) != "Тест" {
		t.Errorf("only an answer to a reply has a name: %+v", replies)
	}

	var page, rest pageBody[commentBody]
	path := threadPath(videoID, root) + "/replies?limit=1"
	guest.want(http.StatusOK, "GET", path, nil, &page)
	guest.want(http.StatusOK, "GET", path+"&cursor="+*page.NextCursor, nil, &rest)
	if page.Items[0].Body != "Перша" || rest.Items[0].Body != "Друга" || rest.NextCursor != nil {
		t.Errorf("pages = %+v, %+v", page, rest)
	}

	// The name of a hidden reply is not shown, and its answers stay.
	bob.want(http.StatusAccepted, "PUT", "/comments/"+first.String(), object{"body": "Інакше"}, nil)
	guest.wantReplies(videoID, root, "Друга")
	if got := guest.replies(videoID, root)[0]; got.ReplyToName != nil {
		t.Errorf("name of a hidden reply = %q", text(got.ReplyToName))
	}
}

func TestReplyAccess(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID, otherVideo := app.publishedVideo(t, owner), app.publishedVideo(t, owner)
	alice, bob, guest := app.viewer(t), app.viewer(t), app.client(t)
	root := app.newComment(t, alice, videoID, "allow")
	reply := app.newReply(t, alice, videoID, root, "Відповідь", "allow")
	waiting := app.newComment(t, alice, videoID, "review")
	rejected := app.newComment(t, alice, videoID, "reject")

	guest.want(http.StatusUnauthorized, "POST", commentsPath(videoID), object{"body": "Ні", "replyToId": root}, nil)
	for name, id := range map[string]uuid.UUID{"waiting": waiting, "rejected": rejected, "missing": uuid.New()} {
		t.Log(name)
		bob.reply(http.StatusNotFound, videoID, id, "Ні")
		alice.reply(http.StatusNotFound, videoID, id, "Ні")
		bob.want(http.StatusNotFound, "GET", threadPath(videoID, id), nil, nil)
		bob.want(http.StatusNotFound, "GET", threadPath(videoID, id)+"/replies", nil, nil)
	}
	// A thread of another video, and a reply in the place of a thread.
	bob.reply(http.StatusNotFound, otherVideo, root, "Ні")
	bob.reply(http.StatusNotFound, otherVideo, reply, "Ні")
	for _, path := range []string{threadPath(otherVideo, root), threadPath(videoID, reply)} {
		bob.want(http.StatusNotFound, "GET", path, nil, nil)
		bob.want(http.StatusNotFound, "GET", path+"/replies", nil, nil)
	}
	bob.want(http.StatusNotFound, "DELETE", "/comments/"+reply.String(), nil, nil)
	bob.want(http.StatusBadRequest, "PUT", "/comments/"+reply.String(), object{"body": "Ні", "replyToId": root}, nil)

	app.setStatus(t, videoID, video.StatusReview)
	alice.reply(http.StatusNotFound, videoID, root, "Ні")
	alice.want(http.StatusNotFound, "GET", threadPath(videoID, root), nil, nil)
	alice.want(http.StatusNotFound, "GET", threadPath(videoID, root)+"/replies", nil, nil)
}

func TestDeletedThreadKeepsReplies(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	alice, bob, guest := app.viewer(t), app.viewer(t), app.client(t)
	root := app.newComment(t, alice, videoID, "allow")
	reply := app.newReply(t, bob, videoID, root, "Відповідь", "allow")
	own := app.newReply(t, bob, videoID, root, "Чекає", "review")

	alice.want(http.StatusNoContent, "DELETE", "/comments/"+root.String(), nil, nil)
	for name, c := range map[string]*client{"author": alice, "guest": guest, "owner": owner} {
		got := c.thread(videoID, root)
		if !got.IsDeleted || got.Body != "" || got.Author != (commentAuthorBody{}) || got.ReplyCount != 1 {
			t.Errorf("%s sees %+v, want an empty comment", name, got)
		}
		c.wantReplies(videoID, root, "Відповідь")
	}
	var stored string
	if err := app.pool.QueryRow(t.Context(), "SELECT body FROM comments WHERE id = $1", root).Scan(&stored); err != nil || stored != "" {
		t.Errorf("stored text = %q, %v; want nothing", stored, err)
	}

	// Nothing can be done with it any more, but the thread goes on.
	alice.want(http.StatusNotFound, "DELETE", "/comments/"+root.String(), nil, nil)
	alice.want(http.StatusNotFound, "PUT", "/comments/"+root.String(), object{"body": "Знову"}, nil)
	bob.want(http.StatusNotFound, "POST", "/reports/comment/"+root.String(), object{"reason": "spam", "details": ""}, nil)
	bob.reply(http.StatusNotFound, videoID, root, "Ні")
	last := app.newReply(t, alice, videoID, reply, "Далі", "allow")

	// Others do not see a thread that has only a hidden reply.
	bob.want(http.StatusNoContent, "DELETE", "/comments/"+reply.String(), nil, nil)
	alice.want(http.StatusNoContent, "DELETE", "/comments/"+last.String(), nil, nil)
	if got := listAllComments(guest, videoID); len(got) != 0 {
		t.Errorf("guest sees %v", got)
	}
	guest.want(http.StatusNotFound, "GET", threadPath(videoID, root)+"/replies", nil, nil)
	bob.wantReplies(videoID, root, "Чекає")

	// The last reply takes the empty comment with it.
	bob.want(http.StatusNoContent, "DELETE", "/comments/"+own.String(), nil, nil)
	var left int
	if err := app.pool.QueryRow(t.Context(), "SELECT count(*) FROM comments").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d comments are left, %v; want 0", left, err)
	}
}

func TestDeletedThreadLeavesModeration(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	alice, bob := app.viewer(t), app.viewer(t)
	moderator, _ := app.moderator(t)

	reported := app.newComment(t, alice, videoID, "allow")
	app.newReply(t, bob, videoID, reported, "Відповідь", "allow")
	bob.report("comment", reported, "spam", "")
	item := moderator.onlyItem("")
	alice.want(http.StatusNoContent, "DELETE", "/comments/"+reported.String(), nil, nil)
	moderator.wantEmptyQueue()
	moderator.decideItem(http.StatusConflict, item, "reject", "Реклама")

	edited := app.newComment(t, alice, videoID, "allow")
	app.newReply(t, bob, videoID, edited, "Відповідь", "allow")
	alice.want(http.StatusAccepted, "PUT", "/comments/"+edited.String(), object{"body": "Інше"}, nil)
	alice.want(http.StatusNoContent, "DELETE", "/comments/"+edited.String(), nil, nil)
	app.checkComment(t, edited, "allow") // the check was on its way
	app.wantContent(t, "comment", edited, string(comment.StatusDeleted))
}

func TestHiddenThreadKeepsReplies(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	alice, bob := app.viewer(t), app.viewer(t)
	moderator, _ := app.moderator(t)
	root := app.newComment(t, alice, videoID, "allow")
	reply := app.newReply(t, bob, videoID, root, "Відповідь", "allow")

	bob.report("comment", root, "insult", "")
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem(""), "reject", "Образа")
	if got := bob.thread(videoID, root); !got.IsDeleted || got.Body != "" || got.Status != comment.StatusPublished {
		t.Errorf("others see %+v, want an empty comment", got)
	}
	if got := alice.thread(videoID, root); got.IsDeleted || got.Body == "" || got.Status != comment.StatusRejected {
		t.Errorf("the author sees %+v, want the rejected text", got)
	}
	bob.wantReplies(videoID, root, "Відповідь")
	alice.appeal(http.StatusCreated, "comment", root, "Це не образа")

	// Reports and appeals work for a reply too.
	alice.report("comment", reply, "spam", "")
	moderator.decideItem(http.StatusNoContent, moderator.onlyItem("?source=report"), "reject", "Реклама")
	bob.appeal(http.StatusCreated, "comment", reply, "Це не реклама")
	if got := listAllComments(owner, videoID); len(got) != 0 {
		t.Errorf("owner sees %v, want no empty thread", got)
	}
	bob.wantReplies(videoID, root, "Відповідь")
}

func TestReplyNotifications(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	alice, bob := app.viewer(t), app.viewer(t)
	root := app.newComment(t, alice, videoID, "allow")
	app.deliver(t)
	owner.wantNews(notification.KindNewComment)

	// Nothing before the check, one after it, also when the event comes again.
	reply := bob.reply(http.StatusAccepted, videoID, root, "Відповідь").ID
	app.deliver(t)
	alice.wantNews()
	app.checkComment(t, reply, "allow")
	app.deliver(t)
	app.deliver(t)
	got := alice.wantNews(notification.KindCommentReply)[0].Payload
	if got.ThreadID == nil || *got.ThreadID != root || got.CommentID == nil || *got.CommentID != reply ||
		text(got.CommentBody) != "Відповідь" || text(got.CommentAuthor) != "Тест" {
		t.Errorf("payload = %+v, want the reply and its thread", got)
	}
	owner.wantNews(notification.KindNewComment, notification.KindNewComment)

	// A new version is not news.
	bob.want(http.StatusAccepted, "PUT", "/comments/"+reply.String(), object{"body": "Інша"}, nil)
	app.checkComment(t, reply, "allow")
	app.deliver(t)
	alice.wantNews(notification.KindCommentReply)

	// An answer to oneself is news only for the author of the video.
	app.newReply(t, bob, videoID, reply, "Ще я", "allow")
	app.deliver(t)
	bob.wantNews()
	alice.wantNews(notification.KindCommentReply)
	owner.wantNews(notification.KindNewComment, notification.KindNewComment, notification.KindNewComment)
}

func TestVideoAuthorGetsOneNotification(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	alice := app.viewer(t)
	root := app.newComment(t, owner, videoID, "allow")
	app.newReply(t, alice, videoID, root, "Відповідь", "allow")
	app.deliver(t)
	owner.wantNews(notification.KindCommentReply)

	// The event comes again after the answered comment is gone.
	owner.want(http.StatusNoContent, "DELETE", "/comments/"+root.String(), nil, nil)
	app.deliver(t)
	owner.wantNews(notification.KindCommentReply)
	alice.wantNews()
}

func TestParallelRepliesAndDeletion(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.publishedVideo(t, owner)
	alice, bob := app.viewer(t), app.viewer(t)
	for range 5 {
		root := app.newComment(t, alice, videoID, "allow")
		first := app.newReply(t, bob, videoID, root, "Перша", "allow")
		second := app.newReply(t, alice, videoID, first, "Друга", "allow")
		var wg sync.WaitGroup
		run := func(c *client, method, path string, body any, want ...int) {
			wg.Go(func() {
				if resp := c.do(method, path, body, nil); !slices.Contains(want, resp.StatusCode) {
					t.Errorf("%s %s = %d, want %v", method, path, resp.StatusCode, want)
				}
			})
		}
		run(alice, "DELETE", "/comments/"+root.String(), nil, http.StatusNoContent)
		run(bob, "DELETE", "/comments/"+first.String(), nil, http.StatusNoContent)
		run(alice, "DELETE", "/comments/"+second.String(), nil, http.StatusNoContent)
		run(owner, "POST", commentsPath(videoID), object{"body": "Третя", "replyToId": first},
			http.StatusAccepted, http.StatusNotFound)
		wg.Wait()
		var orphans int
		if err := app.pool.QueryRow(t.Context(), `
			SELECT count(*) FROM comments c WHERE c.status = 'deleted'
			  AND NOT EXISTS (SELECT 1 FROM comments r WHERE r.parent_id = c.id)`).Scan(&orphans); err != nil || orphans != 0 {
			t.Fatalf("%d empty threads are left, %v", orphans, err)
		}
	}
}
