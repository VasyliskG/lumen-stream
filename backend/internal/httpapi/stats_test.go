package httpapi

import (
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const statsQuery = "/stats?days=7&timezone=Europe/Kyiv"

func (c *client) channelStats() channelStatsBody {
	c.t.Helper()
	var body channelStatsBody
	c.want(http.StatusOK, "GET", "/studio"+statsQuery, nil, &body)
	return body
}

func (c *client) videoStats(id uuid.UUID) videoStatsBody {
	c.t.Helper()
	var body videoStatsBody
	c.want(http.StatusOK, "GET", "/studio/videos/"+id.String()+statsQuery, nil, &body)
	return body
}

// played is an event of a player: the second of the clock and of the video.
type played struct {
	kind      string
	clock     int
	position  int
	isCounted bool
}

// addViewing saves the events of one viewing that started at the given time.
func (a *testApp) addViewing(t *testing.T, userID, videoID uuid.UUID, start time.Time, events ...played) {
	t.Helper()
	view := uuid.New()
	for _, e := range events {
		if _, err := a.pool.Exec(t.Context(),
			`INSERT INTO watch_events (user_id, video_id, view_id, kind, position_ms, created_at, is_counted)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			userID, videoID, view, e.kind, e.position*1000, start.Add(time.Duration(e.clock)*time.Second), e.isCounted,
		); err != nil {
			t.Fatal(err)
		}
	}
}

func (a *testApp) viewerID(t *testing.T) uuid.UUID {
	t.Helper()
	return a.client(t).register(newEmail()).ID
}

// The numbers here are counted by hand.
func TestVideoStats(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.watchVideo(t, owner)
	start := time.Now().Add(-3 * time.Hour)

	// Watches a half, comes back in an hour and sees the rest: 60 s, the end.
	a := app.viewerID(t)
	app.addViewing(t, a, id, start,
		played{"start", 0, 0, false}, played{"progress", 10, 10, true}, played{"progress", 20, 20, false},
		played{"progress", 30, 30, false})
	app.addViewing(t, a, id, start.Add(time.Hour),
		played{"start", 0, 30, false}, played{"progress", 10, 40, false}, played{"progress", 20, 50, false},
		played{"finish", 30, 60, false})
	// The connection breaks: 20 s, until 0:20.
	app.addViewing(t, app.viewerID(t), id, start,
		played{"start", 0, 0, false}, played{"progress", 10, 10, true}, played{"progress", 20, 20, false})
	// Jumps from 0:10 to 0:50: 20 s, the end.
	app.addViewing(t, app.viewerID(t), id, start,
		played{"start", 0, 0, false}, played{"progress", 10, 10, true}, played{"progress", 12, 50, false},
		played{"finish", 22, 60, false})
	// Goes back from 0:20 to 0:05 and stops at 0:15: 30 s, until 0:20.
	app.addViewing(t, app.viewerID(t), id, start,
		played{"start", 0, 0, false}, played{"progress", 10, 10, true}, played{"progress", 20, 20, false},
		played{"progress", 21, 5, false}, played{"progress", 31, 15, false})
	// Opens it for a moment, this is not a view.
	app.addViewing(t, app.viewerID(t), id, start, played{"start", 0, 0, false}, played{"progress", 3, 3, false})

	// Four people are too few to hide each other, and the author does not help.
	var ownerID uuid.UUID
	if err := app.pool.QueryRow(t.Context(),
		"SELECT owner_id FROM channels c JOIN videos v ON v.channel_id = c.id WHERE v.id = $1", id).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	finish := []played{{"start", 0, 0, false}, {"finish", 1, 60, true}}
	app.addViewing(t, ownerID, id, start.AddDate(0, 0, -7), finish...)
	app.addViewing(t, ownerID, id, start, finish...)
	few := owner.videoStats(id)
	if few.Current.Views != 5 || few.Current.Viewers != 5 {
		t.Errorf("current = %+v, want 5 views of 5 viewers", few.Current)
	}
	if few.Current.WatchedMinutes != nil || few.Current.AverageShare != nil || few.Retention != nil {
		t.Errorf("the author sees how four people watched: %+v, %v", few.Current, few.Retention)
	}
	if few.Previous.Views != 1 {
		t.Errorf("previous.views = %d, want 1", few.Previous.Views)
	}

	// The fifth one jumps straight to the end: 0 s, the end.
	app.addViewing(t, app.viewerID(t), id, start, finish...)
	got := owner.videoStats(id)
	if got.Current.WatchedMinutes == nil || *got.Current.WatchedMinutes != 2 { // 130 s
		t.Errorf("watchedMinutes = %v, want 2", got.Current.WatchedMinutes)
	}
	// 1, 1/3, 1/3, 1/2, 0 and 0 of the author.
	if want := (1 + 1.0/3 + 1.0/3 + 0.5) / 6; got.Current.AverageShare == nil || math.Abs(*got.Current.AverageShare-want) > 1e-9 {
		t.Errorf("averageShare = %v, want %v", got.Current.AverageShare, want)
	}
	if len(got.Retention) != 7 {
		t.Fatalf("retention = %v, want 7 points", got.Retention)
	}
	for i, p := range got.Retention {
		want := 1.0
		if i > 2 {
			want = 4.0 / 6
		}
		if p.PositionMs != int32(i)*10_000 || math.Abs(p.Share-want) > 1e-9 {
			t.Errorf("retention[%d] = %+v, want the share %v", i, p, want)
		}
	}
	if len(got.Daily) != 7 {
		t.Errorf("daily = %v, want 7 days", got.Daily)
	}
}

func TestStatsAgreeWithTheCounter(t *testing.T) {
	app := newTestApp(t)
	owner, channel := app.author(t)
	id := app.watchVideo(t, owner)
	other := app.watchVideo(t, owner)
	viewer := app.client(t)
	viewer.register(newEmail())
	const ok = http.StatusNoContent

	viewer.watch(ok, id, uuid.New(), "finish", testDurationMs)
	viewer.watch(ok, id, uuid.New(), "finish", testDurationMs) // the same day
	viewer.watch(ok, other, uuid.New(), "start", 0)
	app.rewind(t, 24*60*60)
	viewer.watch(ok, id, uuid.New(), "finish", testDurationMs)
	viewer.want(ok, "PUT", "/videos/"+id.String()+"/like", nil, nil)
	viewer.want(ok, "PUT", "/channels/"+channel.ID.String()+"/subscription", nil, nil)
	before := owner.channelStats()

	// The history belongs to the viewer, and the views stay.
	viewer.want(ok, "DELETE", "/history", nil, nil)
	stats := owner.channelStats()
	if stats.Current != before.Current {
		t.Errorf("current = %+v after the history was cleared, want %+v", stats.Current, before.Current)
	}
	if stats.ViewCount != 2 || stats.Current.Views != 2 || stats.Current.Viewers != 1 || stats.Current.NewSubscribers != 1 {
		t.Errorf("stats = %+v, want 2 views of 1 viewer and 1 subscriber", stats)
	}
	if len(stats.TopVideos) != 1 || stats.TopVideos[0].ID != id || stats.TopVideos[0].Views != 2 {
		t.Errorf("topVideos = %+v", stats.TopVideos)
	}
	var sum int64
	for _, day := range stats.Daily {
		sum += day.Views
	}
	if len(stats.Daily) != 7 || sum != 2 {
		t.Errorf("daily = %+v, want 7 days with 2 views", stats.Daily)
	}
	viewer.wantVideo(id, 2, 0)
	if one := owner.videoStats(id); one.ViewCount != 2 || one.Current.Views != 2 || one.Current.Likes != 1 {
		t.Errorf("video = %+v, want 2 views and 1 like", one)
	}
}

func TestStatsDaysFollowTheZone(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.watchVideo(t, owner)
	kyiv, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		t.Fatal(err)
	}
	year, month, day := time.Now().In(kyiv).Date()
	yesterday := time.Date(year, month, day-1, 0, 0, 0, 0, kyiv)
	viewer := app.viewerID(t)
	app.addViewing(t, viewer, id, yesterday.Add(-time.Second), played{"finish", 0, 60, true})
	app.addViewing(t, viewer, id, yesterday, played{"finish", 0, 60, true})
	app.addViewing(t, app.viewerID(t), id, yesterday, played{"finish", 0, 60, true})

	daily := owner.videoStats(id).Daily
	if daily[4].Views != 1 || daily[5].Views != 2 || daily[5].Date != yesterday.Format(time.DateOnly) {
		t.Errorf("daily = %+v, want 1 and 2 views around the midnight in Kyiv", daily)
	}
}

func TestStatsAccess(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.watchVideo(t, owner)
	stranger, _ := app.author(t)
	moderator := app.client(t)
	user := moderator.register(newEmail())
	for _, role := range []identity.Role{identity.RoleModerator, identity.RoleAdmin} {
		if _, err := app.identity.GrantRole(t.Context(), user.Email, role); err != nil {
			t.Fatal(err)
		}
	}
	channelPath, videoPath := "/studio"+statsQuery, "/studio/videos/"+id.String()+statsQuery

	app.client(t).want(http.StatusUnauthorized, "GET", channelPath, nil, nil)
	app.client(t).want(http.StatusUnauthorized, "GET", videoPath, nil, nil)
	stranger.want(http.StatusNotFound, "GET", videoPath, nil, nil)
	moderator.want(http.StatusNotFound, "GET", videoPath, nil, nil)
	// A channel is found by its owner, so there is no address of a foreign one.
	moderator.want(http.StatusNotFound, "GET", channelPath, nil, nil)
	owner.want(http.StatusNotFound, "GET", "/studio/videos/"+uuid.NewString()+statsQuery, nil, nil)

	// The author also sees a video that is hidden from others or has no file yet.
	app.setStatus(t, id, video.StatusRejected)
	owner.videoStats(id)
	if empty := stranger.channelStats(); empty.ViewCount != 0 || len(empty.Daily) != 7 || empty.TopVideos == nil {
		t.Errorf("a new channel = %+v", empty)
	}
	if draft := owner.videoStats(app.newVideo(t, owner).ID); draft.Retention != nil {
		t.Errorf("a video without a file = %+v", draft)
	}

	for _, query := range []string{"", "?timezone=Nowhere", "?timezone=UTC&days=30", "?timezone=UTC&days=x"} {
		owner.want(http.StatusBadRequest, "GET", "/studio/stats"+query, nil, nil)
		owner.want(http.StatusBadRequest, "GET", "/studio/videos/"+id.String()+"/stats"+query, nil, nil)
	}
}
