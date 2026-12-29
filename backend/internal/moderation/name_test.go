package moderation_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

type nameEnv struct {
	*env
	channels  *channel.Service
	playlists *playlist.Service
	channel   uuid.UUID
}

func newNameEnv(t *testing.T) *nameEnv {
	t.Helper()
	e := &nameEnv{env: newEnv(t)}
	e.channels, e.playlists = channel.NewService(e.pool), playlist.NewService(e.pool, e.files)
	if err := e.pool.QueryRow(e.ctx, "SELECT id FROM channels").Scan(&e.channel); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *nameEnv) save(title, description string) {
	e.t.Helper()
	if _, err := e.channels.Update(e.ctx, e.owner, e.channel,
		channel.Input{Handle: "author", Title: title, Description: description}); err != nil {
		e.t.Error(err)
	}
}

func (e *nameEnv) checkChannel(version int32, a answer) error {
	e.t.Helper()
	e.answer = a
	payload, err := json.Marshal(outbox.ChannelEvent{ChannelID: e.channel, ContentVersion: version})
	if err != nil {
		e.t.Fatal(err)
	}
	return e.checker.HandleChannel(e.ctx, payload)
}

func (e *nameEnv) mustCheck(version int32, a answer) {
	e.t.Helper()
	if err := e.checkChannel(version, a); err != nil {
		e.t.Fatal(err)
	}
}

// wantChannel compares the public title and what the owner sees.
func (e *nameEnv) wantChannel(public, own string, status channel.Status) {
	e.t.Helper()
	seen, err := e.channels.Get(e.ctx, e.channel, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	mine, err := e.channels.Get(e.ctx, e.channel, &e.owner)
	if err != nil {
		e.t.Fatal(err)
	}
	if seen.Title != public || seen.Status != "" || mine.Title != own || mine.Status != status {
		e.t.Errorf("public %q, own %q, %s; want %q, %q, %s", seen.Title, mine.Title, mine.Status, public, own, status)
	}
}

func TestExistingChannelStaysVisible(t *testing.T) {
	e := newNameEnv(t)
	e.wantChannel("Author", "Author", channel.StatusPublished)
}

func TestVerdictForOldNameIsIgnored(t *testing.T) {
	e := newNameEnv(t)
	e.save("Друга", "Опис")
	e.mustCheck(2, answer{verdict: "allow", before: func() { e.save("Третя", "") }})
	e.wantChannel("Author", "Третя", channel.StatusModeration)
	e.mustCheck(2, answer{verdict: "allow"}) // the old event comes again
	if len(e.requests) != 1 || e.requests[0].labels() != "title description" {
		t.Errorf("requests = %+v", e.requests)
	}
	e.mustCheck(3, answer{verdict: "allow"})
	e.mustCheck(3, answer{verdict: "reject"})
	e.wantChannel("Третя", "Третя", channel.StatusPublished)
	if r := e.requests[1]; len(e.requests) != 2 || r.Key != "channel:"+e.channel.String()+":3" || r.Items[0].Text != "Третя" {
		t.Errorf("requests = %+v", e.requests)
	}

	// The owner returns to the public name while the new one is checked.
	e.save("Четверта", "")
	e.mustCheck(4, answer{verdict: "allow", before: func() { e.save("Третя", "") }})
	e.wantChannel("Третя", "Третя", channel.StatusPublished)
}

func TestNameWaitsForTheService(t *testing.T) {
	e := newNameEnv(t)
	e.save("Нова", "")
	if err := e.checkChannel(2, answer{status: http.StatusServiceUnavailable}); err == nil {
		t.Error("no error, so the event would not come again")
	}
	e.wantChannel("Author", "Нова", channel.StatusModeration)
	e.mustCheck(2, answer{status: http.StatusBadRequest})
	e.wantChannel("Author", "Нова", channel.StatusReview)
}

func TestRejectionNamesThePart(t *testing.T) {
	e := newNameEnv(t)
	e.save("Нова", "Поганий опис")
	e.mustCheck(2, answer{verdict: "reject", findings: `[{"itemPosition":1,"category":"stop_word","confidence":1}]`})
	mine, err := e.channels.Get(e.ctx, e.channel, &e.owner)
	if err != nil {
		t.Fatal(err)
	}
	if mine.Reason == nil || *mine.Reason != "channel_description" {
		t.Errorf("reason = %v", mine.Reason)
	}
}

func TestDeletedPlaylistIsIgnored(t *testing.T) {
	e := newNameEnv(t)
	isPublic := true
	p, err := e.playlists.Create(e.ctx, e.owner, playlist.Input{Title: "Гори", IsPublic: &isPublic})
	if err != nil {
		t.Fatal(err)
	}
	e.answer = answer{verdict: "allow", before: func() {
		if err := e.playlists.Delete(e.ctx, e.owner, p.ID); err != nil {
			t.Error(err)
		}
	}}
	payload, err := json.Marshal(outbox.PlaylistEvent{PlaylistID: p.ID, ContentVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := e.checker.HandlePlaylist(e.ctx, payload); err != nil {
			t.Error(err)
		}
	}
}

func TestBrokenNameEvent(t *testing.T) {
	checker := moderation.NewChecker(nil, nil, nil, slog.New(slog.DiscardHandler))
	for _, payload := range []string{`{`, `{}`} {
		for _, handle := range []func(context.Context, json.RawMessage) error{checker.HandleChannel, checker.HandlePlaylist} {
			if err := handle(context.Background(), json.RawMessage(payload)); err == nil {
				t.Errorf("%s: no error", payload)
			}
		}
	}
}

func topics(t *testing.T, pool *pgxpool.Pool) map[string]int {
	t.Helper()
	rows, err := pool.Query(t.Context(), "SELECT topic FROM outbox_events WHERE published_at IS NULL")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := map[string]int{}
	for rows.Next() {
		var topic string
		if err := rows.Scan(&topic); err != nil {
			t.Fatal(err)
		}
		found[topic]++
	}
	return found
}

// Every kind of waiting content gets a new event after all of them are lost. The
// real streams may have other events, but never about this new content.
func TestSourcesFindAllWaitingContent(t *testing.T) {
	e := newCommentEnv(t)
	n := &nameEnv{env: e.env, channels: channel.NewService(e.pool), playlists: playlist.NewService(e.pool, e.files)}
	if err := e.pool.QueryRow(e.ctx, "SELECT id FROM channels").Scan(&n.channel); err != nil {
		t.Fatal(err)
	}
	e.add("Текст")
	n.save("Нова", "")
	isPublic := true
	if _, err := n.playlists.Create(e.ctx, e.owner, playlist.Input{Title: "Гори", IsPublic: &isPublic}); err != nil {
		t.Fatal(err)
	}
	e.processed()
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO subtitles (video_id, video_version, status) SELECT id, 1, 'moderation' FROM videos LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	uploaded := e.processed()
	if _, err := e.pool.Exec(e.ctx, "UPDATE videos SET status = 'uploaded' WHERE id = $1", uploaded); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(e.ctx, "DELETE FROM outbox_events"); err != nil {
		t.Fatal(err)
	}

	recovery := outbox.NewRecovery(e.pool, testenv.Redis(t), slog.New(slog.DiscardHandler),
		append(moderation.Sources(), video.Source())...)
	for range 2 { // the second time everything waits in the outbox
		if _, err := recovery.Recover(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	got := topics(t, e.pool)
	for _, topic := range []outbox.Topic{
		outbox.VideoProcessed, outbox.CommentSubmitted, outbox.ChannelSubmitted, outbox.PlaylistSubmitted, outbox.SubtitlesSubmitted,
		outbox.VideoUploaded,
	} {
		if got[string(topic)] != 1 {
			t.Errorf("events = %v, want one %s", got, topic)
		}
	}
}
