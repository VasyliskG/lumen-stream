package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func (a *testApp) commentEvents(t *testing.T, id uuid.UUID) []int32 {
	t.Helper()
	rows, err := a.pool.Query(t.Context(),
		"SELECT payload FROM outbox_events WHERE topic = $1 AND payload->>'commentId' = $2 ORDER BY id",
		string(outbox.CommentSubmitted), id.String())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	versions := []int32{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var ev outbox.CommentEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatal(err)
		}
		versions = append(versions, ev.ContentVersion)
	}
	return versions
}

func (a *testApp) setCommentStatus(t *testing.T, id uuid.UUID, status comment.Status) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), "UPDATE comments SET status = $2 WHERE id = $1", id, string(status)); err != nil {
		t.Fatal(err)
	}
}

func listAllComments(c *client, videoID uuid.UUID) []string {
	c.t.Helper()
	bodies := []string{}
	cursor := ""
	for range 10 {
		path := "/videos/" + videoID.String() + "/comments?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		var page pageBody[commentBody]
		c.want(http.StatusOK, "GET", path, nil, &page)
		for _, item := range page.Items {
			bodies = append(bodies, item.Body)
		}
		if page.NextCursor == nil {
			return bodies
		}
		cursor = *page.NextCursor
	}
	c.t.Fatal("the list of comments has no end")
	return nil
}

func TestCommentsLifecycleAndVisibility(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	alice := app.client(t)
	aliceUser := alice.register(newEmail())
	bob := app.client(t)
	bob.register(newEmail())
	moderator := app.client(t)
	modUser := moderator.register(newEmail())
	if _, err := app.identity.GrantRole(t.Context(), modUser.Email, identity.RoleModerator); err != nil {
		t.Fatal(err)
	}
	guest := app.client(t)

	videoID := app.newVideo(t, owner).ID
	commentsPath := "/videos/" + videoID.String() + "/comments"

	guest.want(http.StatusUnauthorized, "POST", commentsPath, object{"body": "Привіт"}, nil)

	// Hidden videos behave as missing for both listing and writing comments.
	app.setStatus(t, videoID, video.StatusProcessing)
	owner.want(http.StatusNotFound, "GET", commentsPath, nil, nil)
	owner.want(http.StatusNotFound, "POST", commentsPath, object{"body": "Привіт"}, nil)

	app.setStatus(t, videoID, video.StatusModeration)
	alice.want(http.StatusNotFound, "GET", commentsPath, nil, nil)
	alice.want(http.StatusNotFound, "POST", commentsPath, object{"body": "Привіт"}, nil)
	guest.want(http.StatusNotFound, "GET", commentsPath, nil, nil)
	owner.want(http.StatusOK, "GET", commentsPath, nil, nil)
	moderator.want(http.StatusOK, "GET", commentsPath, nil, nil)

	app.setStatus(t, videoID, video.StatusPublished)
	alice.want(http.StatusNotFound, "POST", "/videos/"+uuid.NewString()+"/comments", object{"body": "Привіт"}, nil)

	// Validation: 1..2000 characters after trimming.
	for _, bad := range []string{"", "   \n\t ", strings.Repeat("ї", comment.MaxLength+1)} {
		var errResp errorBody
		alice.want(http.StatusBadRequest, "POST", commentsPath, object{"body": bad}, &errResp)
		if errResp.Fields["body"] == "" {
			t.Fatalf("expected body error for length %d, got %+v", len([]rune(bad)), errResp)
		}
	}

	var created commentBody
	alice.want(http.StatusAccepted, "POST", commentsPath, object{"body": "  Перший коментар  "}, &created)
	if created.Body != "Перший коментар" || created.Status != comment.StatusModeration || created.Author.ID != aliceUser.ID {
		t.Fatalf("created = %+v", created)
	}
	if got := app.commentEvents(t, created.ID); !slices.Equal(got, []int32{1}) {
		t.Fatalf("events = %v, want [1]", got)
	}

	// Only the author sees an unpublished comment.
	if got := listAllComments(alice, videoID); !slices.Equal(got, []string{"Перший коментар"}) {
		t.Fatalf("alice sees %v", got)
	}
	for name, who := range map[string]*client{"guest": guest, "bob": bob, "owner": owner, "moderator": moderator} {
		if got := listAllComments(who, videoID); len(got) != 0 {
			t.Fatalf("%s sees %v, want empty", name, got)
		}
	}

	// Publishing reveals the comment to everyone; more comments paginate newest first.
	app.setCommentStatus(t, created.ID, comment.StatusPublished)
	var second, third commentBody
	bob.want(http.StatusAccepted, "POST", commentsPath, object{"body": "Другий"}, &second)
	bob.want(http.StatusAccepted, "POST", commentsPath, object{"body": strings.Repeat("є", comment.MaxLength)}, &third)
	app.setCommentStatus(t, second.ID, comment.StatusPublished)

	if got := listAllComments(guest, videoID); !slices.Equal(got, []string{"Другий", "Перший коментар"}) {
		t.Fatalf("guest sees %v", got)
	}
	if got := listAllComments(bob, videoID); len(got) != 3 {
		t.Fatalf("bob sees %d comments, want 3", len(got))
	}

	// Editing own comment returns it to moderation, bumps content_version and hides it from others.
	commentPath := "/comments/" + created.ID.String()
	guest.want(http.StatusUnauthorized, "PUT", commentPath, object{"body": "Змінено"}, nil)
	guest.want(http.StatusUnauthorized, "DELETE", commentPath, nil, nil)
	bob.want(http.StatusNotFound, "PUT", commentPath, object{"body": "Чужа зміна"}, nil)
	owner.want(http.StatusNotFound, "DELETE", commentPath, nil, nil)
	moderator.want(http.StatusNotFound, "DELETE", commentPath, nil, nil)

	var updated commentBody
	alice.want(http.StatusAccepted, "PUT", commentPath, object{"body": "Оновлений текст"}, &updated)
	if updated.Body != "Оновлений текст" || updated.Status != comment.StatusModeration {
		t.Fatalf("updated = %+v", updated)
	}
	if got := app.commentEvents(t, created.ID); !slices.Equal(got, []int32{1, 2}) {
		t.Fatalf("events = %v, want [1 2]", got)
	}
	if got := listAllComments(guest, videoID); !slices.Equal(got, []string{"Другий"}) {
		t.Fatalf("guest after edit sees %v, want only published", got)
	}

	// If the video becomes hidden to the author of the comment, the author cannot act on it either.
	app.setStatus(t, videoID, video.StatusRejected)
	alice.want(http.StatusNotFound, "PUT", commentPath, object{"body": "Ще раз"}, nil)
	alice.want(http.StatusNotFound, "DELETE", commentPath, nil, nil)

	app.setStatus(t, videoID, video.StatusPublished)
	alice.want(http.StatusNoContent, "DELETE", commentPath, nil, nil)
	alice.want(http.StatusNotFound, "DELETE", commentPath, nil, nil)
	if got := listAllComments(alice, videoID); !slices.Equal(got, []string{"Другий"}) {
		t.Fatalf("alice after delete sees %v", got)
	}
}

func TestCommentRateLimit(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	videoID := app.newVideo(t, owner).ID
	app.setStatus(t, videoID, video.StatusPublished)

	alice := app.client(t)
	alice.register(newEmail())
	other := app.client(t)
	other.register(newEmail())

	commentsPath := "/videos/" + videoID.String() + "/comments"
	var last commentBody
	for range commentLimit.Max {
		alice.want(http.StatusAccepted, "POST", commentsPath, object{"body": "Коментар"}, &last)
	}
	resp := alice.want(http.StatusTooManyRequests, "POST", commentsPath, object{"body": "Забагато"}, nil)
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("missing Retry-After header")
	}
	alice.want(http.StatusTooManyRequests, "PUT", "/comments/"+last.ID.String(), object{"body": "Редагування"}, nil)
	other.want(http.StatusAccepted, "POST", commentsPath, object{"body": "Інший користувач"}, nil)
}
