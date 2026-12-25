package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func (a *testApp) publishedVideo(t *testing.T, owner *client) uuid.UUID {
	t.Helper()
	id := a.newVideo(t, owner).ID
	a.setStatus(t, id, video.StatusPublished)
	return id
}

func (c *client) newPlaylist(isPublic bool) playlistBody {
	c.t.Helper()
	var p playlistBody
	c.want(http.StatusCreated, "POST", "/playlists", object{"title": "Гори", "isPublic": isPublic}, &p)
	return p
}

func (c *client) addToPlaylist(status int, playlistID, videoID uuid.UUID) {
	c.t.Helper()
	c.want(status, "PUT", playlistPath(playlistID)+"/videos/"+videoID.String(), nil, nil)
}

func (c *client) reorder(status int, playlistID uuid.UUID, videoIDs ...uuid.UUID) {
	c.t.Helper()
	c.want(status, "PUT", playlistPath(playlistID)+"/videos", object{"videoIds": videoIDs}, nil)
}

// wantPlaylist checks the videos and that both counters agree with them.
func (c *client) wantPlaylist(id uuid.UUID, want ...uuid.UUID) {
	c.t.Helper()
	var p playlistDetailsBody
	c.want(http.StatusOK, "GET", playlistPath(id), nil, &p)
	got := []uuid.UUID{}
	for _, v := range p.Videos {
		got = append(got, v.ID)
	}
	if !slices.Equal(got, want) {
		c.t.Fatalf("videos = %v, want %v", got, want)
	}
	var list []playlistBody
	c.want(http.StatusOK, "GET", "/playlists", nil, &list)
	i := slices.IndexFunc(list, func(p playlistBody) bool { return p.ID == id })
	if i < 0 || list[i].ItemCount != len(want) || p.ItemCount != len(want) {
		c.t.Fatalf("itemCount in %+v and %d, want %d", list, p.ItemCount, len(want))
	}
}

func playlistPath(id uuid.UUID) string {
	return "/playlists/" + id.String()
}

func TestPlaylistAccess(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	videoID := app.publishedVideo(t, author)
	owner := app.client(t)
	ownerUser := owner.register(newEmail())
	stranger := app.client(t)
	stranger.register(newEmail())
	moderator := app.client(t)
	modUser := moderator.register(newEmail())
	if _, err := app.identity.GrantRole(t.Context(), modUser.Email, identity.RoleModerator); err != nil {
		t.Fatal(err)
	}
	guest := app.client(t)

	guest.want(http.StatusUnauthorized, "GET", "/playlists", nil, nil)
	guest.want(http.StatusUnauthorized, "POST", "/playlists", object{"title": "Гори", "isPublic": true}, nil)

	p := owner.newPlaylist(false)
	if p.OwnerID != ownerUser.ID || p.Title != "Гори" || p.IsPublic || p.ItemCount != 0 {
		t.Fatalf("created = %+v", p)
	}
	path := playlistPath(p.ID)
	itemPath := path + "/videos/" + videoID.String()
	owner.addToPlaylist(http.StatusNoContent, p.ID, videoID)
	input := object{"title": "Інша назва", "isPublic": true}

	checkChangesRejected := func() {
		t.Helper()
		for _, who := range []*client{stranger, moderator} {
			who.want(http.StatusNotFound, "PUT", path, input, nil)
			who.want(http.StatusNotFound, "DELETE", path, nil, nil)
			who.want(http.StatusNotFound, "PUT", itemPath, nil, nil)
			who.want(http.StatusNotFound, "DELETE", itemPath, nil, nil)
			who.want(http.StatusNotFound, "PUT", path+"/videos", object{"videoIds": []uuid.UUID{videoID}}, nil)
		}
		guest.want(http.StatusUnauthorized, "PUT", path, input, nil)
		guest.want(http.StatusUnauthorized, "DELETE", path, nil, nil)
		guest.want(http.StatusUnauthorized, "PUT", itemPath, nil, nil)
		guest.want(http.StatusUnauthorized, "DELETE", itemPath, nil, nil)
	}

	// A private playlist looks the same as a missing one.
	var hidden, missing errorBody
	stranger.want(http.StatusNotFound, "GET", path, nil, &hidden)
	stranger.want(http.StatusNotFound, "GET", playlistPath(uuid.New()), nil, &missing)
	if hidden.Error != missing.Error {
		t.Errorf("the answers differ: %q and %q", hidden.Error, missing.Error)
	}
	guest.want(http.StatusNotFound, "GET", path, nil, nil)
	guest.want(http.StatusNotFound, "GET", "/playlists/not-a-uuid", nil, nil)
	moderator.want(http.StatusNotFound, "GET", path, nil, nil)
	checkChangesRejected()

	var updated playlistBody
	owner.want(http.StatusOK, "PUT", path, input, &updated)
	if updated.Title != "Інша назва" || !updated.IsPublic || updated.ItemCount != 1 || updated.OwnerID != ownerUser.ID {
		t.Fatalf("updated = %+v", updated)
	}
	// Nobody has checked the title yet.
	guest.want(http.StatusNotFound, "GET", path, nil, nil)
	moderator.want(http.StatusNotFound, "GET", path, nil, nil)
	app.approve(t, "playlist", p.ID)
	var public playlistDetailsBody
	guest.want(http.StatusOK, "GET", path, nil, &public)
	if public.Title != "Інша назва" || len(public.Videos) != 1 || public.Videos[0].ID != videoID {
		t.Fatalf("a guest sees %+v", public)
	}
	stranger.want(http.StatusOK, "GET", path, nil, nil)
	checkChangesRejected()
	owner.wantPlaylist(p.ID, videoID)

	var others []playlistBody
	stranger.want(http.StatusOK, "GET", "/playlists", nil, &others)
	if len(others) != 0 {
		t.Errorf("a stranger has playlists %+v", others)
	}

	owner.want(http.StatusNoContent, "DELETE", path, nil, nil)
	owner.want(http.StatusNotFound, "DELETE", path, nil, nil)
	guest.want(http.StatusNotFound, "GET", path, nil, nil)
}

func TestPlaylistInput(t *testing.T) {
	app := newTestApp(t)
	owner := app.client(t)
	owner.register(newEmail())
	path := playlistPath(owner.newPlaylist(true).ID)

	for field, bad := range map[string][]object{
		"title": {
			{"title": "  ", "isPublic": true},
			{"title": strings.Repeat("ї", 101), "isPublic": true},
			{"title": "два\nрядки", "isPublic": true},
		},
		"isPublic": {{"title": "Гори"}},
	} {
		for _, input := range bad {
			var created, updated errorBody
			owner.want(http.StatusBadRequest, "POST", "/playlists", input, &created)
			owner.want(http.StatusBadRequest, "PUT", path, input, &updated)
			if created.Fields[field] == "" || updated.Fields[field] == "" {
				t.Errorf("no message for %s of %v", field, input)
			}
		}
	}
	id := uuid.New()
	owner.want(http.StatusBadRequest, "PUT", path+"/videos", object{}, nil)
	owner.want(http.StatusBadRequest, "PUT", path+"/videos", object{"videoIds": []uuid.UUID{id, id}}, nil)
	owner.want(http.StatusBadRequest, "GET", "/playlists?videoId=1", nil, nil)
}

func TestPlaylistVideos(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	a, b := app.publishedVideo(t, author), app.publishedVideo(t, author)
	owner := app.client(t)
	owner.register(newEmail())
	p := owner.newPlaylist(false)
	empty := owner.newPlaylist(false)

	owner.addToPlaylist(http.StatusNoContent, p.ID, a)
	owner.addToPlaylist(http.StatusNoContent, p.ID, b)
	owner.addToPlaylist(http.StatusNoContent, p.ID, a) // repeated, keeps the place
	owner.wantPlaylist(p.ID, a, b)
	owner.addToPlaylist(http.StatusNotFound, p.ID, uuid.New())

	var list []playlistBody
	owner.want(http.StatusOK, "GET", "/playlists?videoId="+a.String(), nil, &list)
	if len(list) != 2 || list[0].ID != empty.ID || list[1].ID != p.ID {
		t.Fatalf("playlists = %+v, want the newest first", list)
	}
	if list[0].ContainsVideo == nil || *list[0].ContainsVideo || list[1].ContainsVideo == nil || !*list[1].ContainsVideo {
		t.Errorf("containsVideo is wrong in %+v", list)
	}
	list = nil
	owner.want(http.StatusOK, "GET", "/playlists", nil, &list)
	if list[0].ContainsVideo != nil {
		t.Error("containsVideo is present without videoId")
	}

	// Nobody can add a video they may not watch; its author can.
	draft := app.newVideo(t, author).ID
	app.setStatus(t, draft, video.StatusModeration)
	owner.addToPlaylist(http.StatusNotFound, p.ID, draft)
	own := author.newPlaylist(true)
	author.addToPlaylist(http.StatusNoContent, own.ID, draft)
	author.wantPlaylist(own.ID)
	app.setStatus(t, draft, video.StatusPublished)
	author.wantPlaylist(own.ID, draft)

	item := playlistPath(p.ID) + "/videos/" + a.String()
	owner.want(http.StatusNoContent, "DELETE", item, nil, nil)
	owner.want(http.StatusNoContent, "DELETE", item, nil, nil)
	owner.wantPlaylist(p.ID, b)
	owner.addToPlaylist(http.StatusNoContent, p.ID, a)
	owner.wantPlaylist(p.ID, b, a)

	// A deleted video leaves the playlist.
	author.want(http.StatusNoContent, "DELETE", "/studio/videos/"+b.String(), nil, nil)
	owner.wantPlaylist(p.ID, a)
}

func TestPlaylistOrderKeepsHiddenVideos(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	owner := app.client(t)
	owner.register(newEmail())
	p := owner.newPlaylist(true)
	ids := make([]uuid.UUID, 4)
	for i := range ids {
		ids[i] = app.publishedVideo(t, author)
		owner.addToPlaylist(http.StatusNoContent, p.ID, ids[i])
	}
	a, hidden, b, c := ids[0], ids[1], ids[2], ids[3]

	app.setStatus(t, hidden, video.StatusReview)
	owner.wantPlaylist(p.ID, a, b, c)
	owner.reorder(http.StatusNoContent, p.ID, c, a, b)
	owner.wantPlaylist(p.ID, c, a, b)

	// The list must name exactly the videos that are visible now.
	owner.reorder(http.StatusConflict, p.ID, a, b)
	owner.reorder(http.StatusConflict, p.ID, a, b, hidden)
	owner.reorder(http.StatusConflict, p.ID, a, b, c, hidden)
	owner.reorder(http.StatusConflict, p.ID, a, b, uuid.New())
	owner.wantPlaylist(p.ID, c, a, b)

	app.setStatus(t, hidden, video.StatusPublished)
	owner.wantPlaylist(p.ID, c, hidden, a, b)

	// A hidden video can be removed by its owner, who still knows the address.
	app.setStatus(t, hidden, video.StatusRejected)
	owner.want(http.StatusNoContent, "DELETE", playlistPath(p.ID)+"/videos/"+hidden.String(), nil, nil)
	app.setStatus(t, hidden, video.StatusPublished)
	owner.wantPlaylist(p.ID, c, a, b)
}

func TestParallelPlaylistChanges(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	owner := app.client(t)
	owner.register(newEmail())
	p := owner.newPlaylist(false)

	// Every video is added twice at the same time.
	ids := make([]uuid.UUID, 10)
	for i := range ids {
		ids[i] = app.publishedVideo(t, author)
	}
	codes := make(chan int, 2*len(ids))
	var wg sync.WaitGroup
	for i := range 2 * len(ids) {
		wg.Go(func() {
			codes <- owner.do("PUT", playlistPath(p.ID)+"/videos/"+ids[i%len(ids)].String(), nil, nil).StatusCode
		})
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusNoContent {
			t.Errorf("status = %d, want %d", code, http.StatusNoContent)
		}
	}
	var items, last int
	err := app.pool.QueryRow(t.Context(),
		"SELECT count(*), max(position) FROM playlist_items WHERE playlist_id = $1", p.ID).Scan(&items, &last)
	if err != nil {
		t.Fatal(err)
	}
	if items != len(ids) || last != len(ids)-1 {
		t.Errorf("items = %d, last position = %d, want %d without gaps", items, last, len(ids))
	}
}

func TestPlaylistLimits(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	owner := app.client(t)
	user := owner.register(newEmail())
	p := owner.newPlaylist(false)
	inside := app.publishedVideo(t, author)
	outside := app.publishedVideo(t, author)

	// One place is left in the playlist. Hidden videos count too.
	owner.addToPlaylist(http.StatusNoContent, p.ID, inside)
	_, err := app.pool.Exec(t.Context(), `
		WITH added AS (
			INSERT INTO videos (channel_id, category_id, title)
			SELECT channel_id, category_id, 'Чернетка' FROM videos, generate_series(1, $3::integer) WHERE id = $2
			RETURNING id)
		INSERT INTO playlist_items (playlist_id, video_id, position)
		SELECT $1, id, row_number() OVER () FROM added`, p.ID, inside, playlist.MaxVideos-2)
	if err != nil {
		t.Fatal(err)
	}
	last := app.publishedVideo(t, author)
	owner.addToPlaylist(http.StatusNoContent, p.ID, last)
	owner.addToPlaylist(http.StatusConflict, p.ID, outside)
	owner.addToPlaylist(http.StatusNoContent, p.ID, last) // repeated
	owner.wantPlaylist(p.ID, inside, last)

	// Two places are left for playlists, and several requests want them.
	_, err = app.pool.Exec(t.Context(),
		"INSERT INTO playlists (owner_id, title) SELECT $1, 'Список' FROM generate_series(1, $2::integer)",
		user.ID, playlist.MaxPlaylists-3)
	if err != nil {
		t.Fatal(err)
	}
	const requests = 8
	codes := make(chan int, requests)
	var wg sync.WaitGroup
	for range requests {
		wg.Go(func() {
			codes <- owner.do("POST", "/playlists", object{"title": "Ще один", "isPublic": false}, nil).StatusCode
		})
	}
	wg.Wait()
	close(codes)
	count := map[int]int{}
	for code := range codes {
		count[code]++
	}
	if count[http.StatusCreated] != 2 || count[http.StatusConflict] != requests-2 {
		t.Errorf("statuses = %v, want 2 created and the rest rejected", count)
	}
}

func TestPlaylistRateLimit(t *testing.T) {
	app := newTestApp(t)
	owner := app.client(t)
	owner.register(newEmail())
	path := playlistPath(owner.newPlaylist(false).ID)
	input := object{"title": "Гори", "isPublic": false}
	for range playlistLimit.Max - 1 {
		owner.want(http.StatusOK, "PUT", path, input, nil)
	}
	resp := owner.want(http.StatusTooManyRequests, "PUT", path, input, nil)
	if resp.Header.Get("Retry-After") == "" {
		t.Error("Retry-After is missing")
	}
	owner.want(http.StatusTooManyRequests, "DELETE", path, nil, nil)
	owner.want(http.StatusOK, "GET", path, nil, nil)

	other := app.client(t)
	other.register(newEmail())
	other.newPlaylist(false)
}
