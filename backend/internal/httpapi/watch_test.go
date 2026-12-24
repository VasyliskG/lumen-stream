package httpapi

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// processedVideo creates a video with two qualities as the worker leaves it.
func (a *testApp) processedVideo(t *testing.T, c *client) string {
	t.Helper()
	ctx := context.Background()
	id := a.newVideo(t, c).ID
	prefix := video.FilePrefix(id)
	t.Cleanup(func() { _ = a.files.DeletePrefix(ctx, prefix) })

	dir := t.TempDir()
	for name, content := range map[string]string{
		"index.m3u8": "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4.0,\n0000.ts\n#EXTINF:2.0,\n0001.ts\n#EXT-X-ENDLIST\n",
		"0000.ts":    "first segment",
		"0001.ts":    "second segment",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := a.files.Upload(ctx, prefix+"hls/360/"+name, path, "video/mp2t"); err != nil {
			t.Fatal(err)
		}
	}
	_, err := a.pool.Exec(ctx, `
		INSERT INTO video_renditions (video_id, height, bitrate_kbps, playlist_key)
		VALUES ($1, 360, 800, $2 || 'hls/360/index.m3u8'), ($1, 720, 2800, $2 || 'hls/720/index.m3u8')`, id, prefix)
	if err != nil {
		t.Fatal(err)
	}
	return id.String()
}

func (c *client) text(status int, path string) string {
	c.t.Helper()
	req, err := http.NewRequest("GET", c.url+path, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	if resp.StatusCode != status {
		c.t.Fatalf("GET %s: status = %d, want %d", path, resp.StatusCode, status)
	}
	return string(body)
}

func TestWhoSeesVideo(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	stranger, _ := app.author(t)
	moderator := app.client(t)
	user := moderator.register(newEmail())
	if _, err := app.identity.GrantRole(context.Background(), user.Email, identity.RoleModerator); err != nil {
		t.Fatal(err)
	}
	guest := app.client(t)
	id := app.processedVideo(t, owner)

	const ok, hidden = http.StatusOK, http.StatusNotFound
	for _, tc := range []struct {
		status                            video.Status
		owner, moderator, stranger, guest int
	}{
		{video.StatusProcessing, hidden, hidden, hidden, hidden},
		{video.StatusModeration, ok, ok, hidden, hidden},
		{video.StatusRejected, ok, ok, hidden, hidden},
		{video.StatusPublished, ok, ok, ok, ok},
	} {
		app.setStatus(t, uuid.MustParse(id), tc.status)
		for _, viewer := range []struct {
			name   string
			client *client
			want   int
		}{
			{"owner", owner, tc.owner}, {"moderator", moderator, tc.moderator},
			{"stranger", stranger, tc.stranger}, {"guest", guest, tc.guest},
		} {
			for _, path := range []string{"", "/hls/master.m3u8", "/hls/360.m3u8"} {
				got := viewer.client.do("GET", "/videos/"+id+path, nil, nil).StatusCode
				if got != viewer.want {
					t.Errorf("%s video%s for %s: status = %d, want %d", tc.status, path, viewer.name, got, viewer.want)
				}
			}
		}
	}
	guest.want(hidden, "GET", "/videos/"+uuid.NewString(), nil, nil)
}

func TestPlaylists(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.processedVideo(t, owner)
	app.setStatus(t, uuid.MustParse(id), video.StatusModeration)
	path := "/videos/" + id + "/hls/"

	master := owner.text(http.StatusOK, path+"master.m3u8")
	if !strings.Contains(master, "BANDWIDTH=2928000,NAME=\"720p\"\n720.m3u8\n") ||
		strings.Index(master, "720.m3u8") > strings.Index(master, "360.m3u8") {
		t.Errorf("master playlist:\n%s", master)
	}

	links := []string{}
	for line := range strings.Lines(owner.text(http.StatusOK, path+"360.m3u8")) {
		if strings.HasPrefix(line, "http") {
			links = append(links, strings.TrimSpace(line))
		}
	}
	if len(links) != 2 {
		t.Fatalf("links = %v, want 2", links)
	}
	resp, err := http.Get(links[1])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if body, _ := io.ReadAll(resp.Body); string(body) != "second segment" {
		t.Errorf("segment = %q, status = %d", body, resp.StatusCode)
	}

	for _, name := range []string{"480.m3u8", "0.m3u8", "-360.m3u8", "360.ts", "source"} {
		owner.want(http.StatusNotFound, "GET", path+name, nil, nil)
	}
}

func TestVideoPage(t *testing.T) {
	app := newTestApp(t)
	owner, ch := app.author(t)
	id := app.processedVideo(t, owner)
	ctx := context.Background()
	app.setStatus(t, uuid.MustParse(id), video.StatusPublished)

	viewer := app.client(t)
	user := viewer.register(newEmail())
	for _, query := range []string{
		"INSERT INTO likes (user_id, video_id) VALUES ($1, $2)",
		"INSERT INTO watch_progress (user_id, video_id, position_ms) VALUES ($1, $2, 400)",
	} {
		if _, err := app.pool.Exec(ctx, query, user.ID, id); err != nil {
			t.Fatal(err)
		}
	}

	var p videoBody
	viewer.want(http.StatusOK, "GET", "/videos/"+id, nil, &p)
	if p.Channel.ID != ch.ID || p.Category.Name == "" || p.DurationMs != 1000 || p.PublishedAt == nil {
		t.Errorf("video = %+v", p)
	}
	if !p.IsLiked || p.ResumeAtMs == nil || *p.ResumeAtMs != 400 {
		t.Errorf("isLiked = %v, resumeAtMs = %v, want the viewer's own state", p.IsLiked, p.ResumeAtMs)
	}
	if _, err := app.pool.Exec(ctx, "UPDATE watch_progress SET is_finished = true"); err != nil {
		t.Fatal(err)
	}
	viewer.want(http.StatusOK, "GET", "/videos/"+id, nil, &p)
	if p.ResumeAtMs != nil {
		t.Errorf("resumeAtMs = %d for a finished video, want null", *p.ResumeAtMs)
	}
	app.client(t).want(http.StatusOK, "GET", "/videos/"+id, nil, &p)
	if p.IsLiked {
		t.Error("a guest cannot like")
	}
}
