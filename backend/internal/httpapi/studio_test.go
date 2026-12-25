package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func newHandle() string {
	return "c-" + uuid.NewString()[:12]
}

// author registers a user with a channel.
func (a *testApp) author(t *testing.T) (*client, channelBody) {
	t.Helper()
	c := a.client(t)
	c.register(newEmail())
	var created channelBody
	c.want(http.StatusCreated, "POST", "/channels",
		object{"handle": newHandle(), "title": "Мій канал", "description": ""}, &created)
	return c, created
}

func (a *testApp) categoryID(t *testing.T) int16 {
	t.Helper()
	var id int16
	if err := a.pool.QueryRow(context.Background(), "SELECT min(id) FROM categories").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (a *testApp) newVideo(t *testing.T, c *client) studioVideoBody {
	t.Helper()
	var created studioVideoBody
	c.want(http.StatusCreated, "POST", "/studio/videos",
		object{"title": "Відео", "description": "", "categoryId": a.categoryID(t), "tags": []string{}}, &created)
	return created
}

// events returns the jobs for the worker. The news about the status of the video
// comes with almost every one of them and has its own tests.
func (a *testApp) events(t *testing.T, id uuid.UUID) []string {
	t.Helper()
	rows, err := a.pool.Query(context.Background(),
		"SELECT topic FROM outbox_events WHERE payload->>'videoId' = $1 AND topic <> $2 ORDER BY id",
		id.String(), string(outbox.VideoStatusChanged))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	topics := []string{}
	for rows.Next() {
		var topic string
		if err := rows.Scan(&topic); err != nil {
			t.Fatal(err)
		}
		topics = append(topics, topic)
	}
	return topics
}

func (a *testApp) setStatus(t *testing.T, id uuid.UUID, status video.Status) {
	t.Helper()
	_, err := a.pool.Exec(context.Background(),
		"UPDATE videos SET status = $2, published_at = now(), duration_ms = 1000 WHERE id = $1", id, string(status))
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, url, contentType string, body []byte) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestChannel(t *testing.T) {
	app := newTestApp(t)
	c, created := app.author(t)
	path := "/channels/" + created.ID.String()

	var me userBody
	c.want(http.StatusOK, "GET", "/me", nil, &me)
	if !slices.Contains(me.Roles, identity.RoleAuthor) || me.ChannelID == nil || *me.ChannelID != created.ID {
		t.Errorf("GET /me = %+v, want the author role and the channel", me)
	}
	c.want(http.StatusConflict, "POST", "/channels", object{"handle": newHandle(), "title": "Другий", "description": ""}, nil)

	other, otherChannel := app.author(t)
	var taken errorBody
	other.want(http.StatusConflict, "PUT", "/channels/"+otherChannel.ID.String(),
		object{"handle": created.Handle, "title": "X", "description": ""}, &taken)
	if taken.Fields["handle"] == "" {
		t.Error("the response does not point to the handle")
	}
	other.want(http.StatusNotFound, "PUT", path, object{"handle": newHandle(), "title": "X", "description": ""}, nil)

	var updated channelBody
	c.want(http.StatusOK, "PUT", path, object{"handle": created.Handle, "title": " Нова назва ", "description": "Опис"}, &updated)
	if updated.Title != "Нова назва" || updated.Description != "Опис" {
		t.Errorf("updated = %+v", updated)
	}
	c.want(http.StatusBadRequest, "PUT", path, object{"handle": "Bad Handle", "title": "", "description": ""}, nil)

	guest := app.client(t)
	guest.want(http.StatusOK, "GET", path, nil, nil)
	guest.want(http.StatusNotFound, "GET", "/channels/"+uuid.NewString(), nil, nil)
	guest.want(http.StatusNotFound, "GET", "/channels/nope", nil, nil)
}

func TestVideoDraft(t *testing.T) {
	app := newTestApp(t)
	category := app.categoryID(t)
	viewer := app.client(t)
	viewer.register(newEmail())
	input := object{"title": "Відео", "description": "Опис", "categoryId": category, "tags": []string{"Go", " go ", "Веб  розробка"}}
	viewer.want(http.StatusForbidden, "POST", "/studio/videos", input, nil)

	c, _ := app.author(t)
	var created studioVideoBody
	c.want(http.StatusCreated, "POST", "/studio/videos", input, &created)
	if created.Status != video.StatusAwaitingUpload || fmt.Sprint(created.Tags) != "[go веб розробка]" || created.Reason != nil {
		t.Errorf("created = %+v", created)
	}

	var invalid errorBody
	c.want(http.StatusBadRequest, "POST", "/studio/videos",
		object{"title": " ", "description": strings.Repeat("я", 5001), "categoryId": category, "tags": []string{""}}, &invalid)
	for _, field := range []string{"title", "description", "tags"} {
		if invalid.Fields[field] == "" {
			t.Errorf("no message for field %s", field)
		}
	}
	c.want(http.StatusBadRequest, "POST", "/studio/videos",
		object{"title": "Відео", "description": "", "categoryId": 9999, "tags": []string{}}, &invalid)
	if invalid.Fields["categoryId"] == "" {
		t.Error("no message for the unknown category")
	}

	path := "/studio/videos/" + created.ID.String()
	other, _ := app.author(t)
	for _, method := range []string{"GET", "DELETE"} {
		other.want(http.StatusNotFound, method, path, nil, nil)
	}
	other.want(http.StatusNotFound, "PUT", path, input, nil)
	other.want(http.StatusNotFound, "POST", path+"/upload", object{"contentType": "video/mp4", "sizeBytes": 1}, nil)
	other.want(http.StatusNotFound, "POST", path+"/upload/complete", nil, nil)

	c.want(http.StatusNoContent, "DELETE", path, nil, nil)
	c.want(http.StatusNotFound, "GET", path, nil, nil)
	if got := app.events(t, created.ID); !slices.Equal(got, []string{"video.deleted"}) {
		t.Errorf("events = %v", got)
	}
}

func TestUpload(t *testing.T) {
	app := newTestApp(t)
	c, _ := app.author(t)
	created := app.newVideo(t, c)
	path := "/studio/videos/" + created.ID.String()
	file := []byte("not a real video, only bytes")

	c.want(http.StatusConflict, "POST", path+"/upload/complete", nil, nil)
	c.want(http.StatusBadRequest, "POST", path+"/upload", object{"contentType": "text/html", "sizeBytes": 10}, nil)
	c.want(http.StatusBadRequest, "POST", path+"/upload", object{"contentType": "video/mp4", "sizeBytes": video.MaxSourceSize + 1}, nil)

	var target struct {
		URL string `json:"url"`
	}
	c.want(http.StatusOK, "POST", path+"/upload", object{"contentType": "video/mp4", "sizeBytes": len(file)}, &target)
	if got := put(t, target.URL, "text/html", file); got != http.StatusForbidden {
		t.Errorf("another type: status = %d, want 403", got)
	}
	if got := put(t, target.URL, "video/mp4", append(file, '!')); got != http.StatusForbidden {
		t.Errorf("another size: status = %d, want 403", got)
	}
	c.want(http.StatusConflict, "POST", path+"/upload/complete", nil, nil)
	if got := put(t, target.URL, "video/mp4", file); got != http.StatusOK {
		t.Fatalf("upload: status = %d, want 200", got)
	}

	var accepted studioVideoBody
	for range 2 { // the second call must change nothing
		c.want(http.StatusAccepted, "POST", path+"/upload/complete", nil, &accepted)
		if accepted.Status != video.StatusUploaded {
			t.Errorf("status = %s, want uploaded", accepted.Status)
		}
	}
	if got := app.events(t, created.ID); !slices.Equal(got, []string{"video.uploaded"}) {
		t.Errorf("events = %v, want one video.uploaded", got)
	}
	c.want(http.StatusConflict, "POST", path+"/upload", object{"contentType": "video/mp4", "sizeBytes": 1}, nil)

	// After a failure the author sees the reason and uploads another file.
	_, err := app.pool.Exec(context.Background(), `
		WITH job AS (UPDATE transcode_jobs SET status = 'failed', last_error = 'broken file' WHERE video_id = $1)
		UPDATE videos SET status = 'failed' WHERE id = $1`, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var failed studioVideoBody
	c.want(http.StatusOK, "GET", path, nil, &failed)
	if failed.Reason == nil || *failed.Reason != "broken file" {
		t.Errorf("reason = %v, want the error of the job", failed.Reason)
	}
	c.want(http.StatusConflict, "POST", path+"/upload/complete", nil, nil)
	c.want(http.StatusOK, "POST", path+"/upload", object{"contentType": "video/webm", "sizeBytes": 5}, nil)
}

func TestTextChangeReturnsVideoToModeration(t *testing.T) {
	app := newTestApp(t)
	c, _ := app.author(t)
	category := app.categoryID(t)

	for _, tc := range []struct {
		name   string
		status video.Status
		title  string
		tags   []string
		want   video.Status
		events int
	}{
		{"published, new title", video.StatusPublished, "Інша назва", nil, video.StatusModeration, 1},
		{"published, new tag", video.StatusPublished, "Відео", []string{"go"}, video.StatusModeration, 1},
		{"published, same texts", video.StatusPublished, "Відео", nil, video.StatusPublished, 0},
		{"rejected, new title", video.StatusRejected, "Інша назва", nil, video.StatusModeration, 1},
		{"processing, new title", video.StatusProcessing, "Інша назва", nil, video.StatusProcessing, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			created := app.newVideo(t, c)
			app.setStatus(t, created.ID, tc.status)
			var updated studioVideoBody
			c.want(http.StatusOK, "PUT", "/studio/videos/"+created.ID.String(),
				object{"title": tc.title, "description": "", "categoryId": category + 1, "tags": tc.tags}, &updated)
			if updated.Status != tc.want || updated.CategoryID != category+1 {
				t.Errorf("status = %s, category = %d, want %s, %d", updated.Status, updated.CategoryID, tc.want, category+1)
			}
			if got := app.events(t, created.ID); len(got) != tc.events {
				t.Errorf("events = %v, want %d", got, tc.events)
			}
		})
	}
}

func TestListMyVideos(t *testing.T) {
	app := newTestApp(t)
	c, _ := app.author(t)
	other, _ := app.author(t)
	app.newVideo(t, other)
	want := []uuid.UUID{}
	for range 3 {
		want = append(want, app.newVideo(t, c).ID)
	}
	slices.Reverse(want)

	got := []uuid.UUID{}
	path := "/studio/videos?limit=2"
	for {
		var p pageBody[studioVideoBody]
		c.want(http.StatusOK, "GET", path, nil, &p)
		for _, v := range p.Items {
			got = append(got, v.ID)
		}
		if p.NextCursor == nil {
			break
		}
		path = "/studio/videos?limit=2&cursor=" + *p.NextCursor
	}
	if !slices.Equal(got, want) {
		t.Errorf("listed %v, want own videos, newest first: %v", got, want)
	}

	var none pageBody[studioVideoBody]
	c.want(http.StatusOK, "GET", "/studio/videos?status=published", nil, &none)
	if len(none.Items) != 0 {
		t.Errorf("published videos = %d, want 0", len(none.Items))
	}
	c.want(http.StatusBadRequest, "GET", "/studio/videos?status=unknown", nil, nil)
}
