package moderation_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// withSound creates a video that waits for its first check and has so many excerpts.
func (e *env) withSound(excerpts int) uuid.UUID {
	e.t.Helper()
	id := e.processed()
	path := filepath.Join(e.t.TempDir(), "sound.wav")
	if err := os.WriteFile(path, []byte("sound"), 0o600); err != nil {
		e.t.Fatal(err)
	}
	for i := range excerpts {
		if err := e.files.Upload(e.ctx, video.AudioKey(id, time.Duration(i)*58*time.Second), path, "audio/wav"); err != nil {
			e.t.Fatal(err)
		}
	}
	return id
}

func (e *env) listen(id uuid.UUID, version int32) {
	e.t.Helper()
	if err := e.handleWith(e.checker.HandleVideoAudio, id, version); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) queuedSound(id uuid.UUID) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, "SELECT count(*) FROM outbox_events WHERE topic = $1 AND payload->>'videoId' = $2",
		outbox.VideoAudioQueued, id.String()).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestSoundDecidesTogetherWithTheRest(t *testing.T) {
	e := newEnv(t)
	word := `[{"itemPosition":0,"category":"stop_word","confidence":1}]`
	for _, tc := range []struct {
		name       string
		rest       string
		sound      []answer
		status     video.Status
		categories string
		platform   bool // the checks of the texts and frames take no decision
	}{
		{"all is clean", "allow", []answer{{verdict: "allow"}}, video.StatusPublished, "", false},
		{"a word in the second excerpt", "allow", []answer{{verdict: "allow"}, {verdict: "review", findings: word}}, video.StatusReview, "stop_word", true},
		// The service never answers so. The platform does not depend on it.
		{"the sound asks to reject", "allow", []answer{{verdict: "reject", findings: word}}, video.StatusReview, "stop_word", true},
		{"both need a moderator", "review", []answer{{verdict: "review", findings: word}}, video.StatusReview, "stop_word", false},
		{"only the rest needs a moderator", "review", []answer{{verdict: "allow"}}, video.StatusReview, "", false},
		{"the service refuses the sound", "allow", []answer{{status: http.StatusBadRequest}}, video.StatusReview, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := e.withSound(2)
			e.sound, e.requests = tc.sound, nil
			e.check(id, 1, answer{verdict: tc.rest})
			e.wantStatus(id, video.StatusModeration)
			if n := e.queuedSound(id); n != 1 {
				t.Fatalf("events for the sound = %d, want 1", n)
			}
			e.listen(id, 1)
			e.wantStatus(id, tc.status)
			var categories string
			var platform bool
			if err := e.pool.QueryRow(e.ctx,
				"SELECT array_to_string(categories, ' '), is_platform_review FROM content_checks WHERE video_id = $1", id).
				Scan(&categories, &platform); err != nil {
				t.Fatal(err)
			}
			if categories != tc.categories || platform != tc.platform {
				t.Errorf("categories = %q, platform = %t, want %q, %t", categories, platform, tc.categories, tc.platform)
			}
			keys := []string{}
			for _, r := range e.requests {
				if r.labels() == "audio" {
					keys = append(keys, strings.TrimPrefix(r.Key, "video:"+id.String()))
				}
			}
			if !slices.Equal(keys, []string{":1:audio:0", ":1:audio:58000"}) {
				t.Errorf("requests about the sound = %v", keys)
			}
		})
	}
}

func TestVideoWithoutSoundIsDecidedAtOnce(t *testing.T) {
	e := newEnv(t)
	id := e.processed()
	e.check(id, 1, answer{verdict: "allow"})
	e.wantStatus(id, video.StatusPublished)
	if len(e.requests) != 1 || e.queuedSound(id) != 0 {
		t.Errorf("requests = %d, events for the sound = %d", len(e.requests), e.queuedSound(id))
	}
}

func TestRejectedVideoDoesNotNeedSound(t *testing.T) {
	e := newEnv(t)
	id := e.withSound(1)
	e.check(id, 1, answer{verdict: "reject"})
	e.wantStatus(id, video.StatusRejected)
	if e.queuedSound(id) != 0 {
		t.Error("the sound of a rejected video waits for a check")
	}
}

func TestSoundGoesOnAfterFailure(t *testing.T) {
	e := newEnv(t)
	id := e.withSound(3)
	e.check(id, 1, answer{verdict: "allow"})
	e.requests = nil
	e.sound = []answer{{verdict: "allow"}, {status: http.StatusServiceUnavailable}, {verdict: "allow"}}
	if err := e.handleWith(e.checker.HandleVideoAudio, id, 1); err == nil {
		t.Fatal("no error, so the event would not come again")
	}
	e.wantStatus(id, video.StatusModeration)
	e.listen(id, 1)
	e.wantStatus(id, video.StatusPublished)
	var starts []string
	for _, r := range e.requests {
		if _, start, ok := strings.Cut(r.Key, ":audio:"); ok {
			starts = append(starts, start)
		}
	}
	if !slices.Equal(starts, []string{"0", "58000", "58000", "116000"}) {
		t.Errorf("excerpts = %v, the first one must not go again", starts)
	}

	n := len(e.requests)
	e.listen(id, 1) // the event comes twice
	if len(e.requests) != n {
		t.Error("a repeated event asks the service again")
	}
}

// Nobody needs the rest of the sound of a text that has been replaced.
func TestNewTextStopsTheOldSound(t *testing.T) {
	e := newEnv(t)
	id := e.withSound(3)
	e.check(id, 1, answer{verdict: "allow"})
	e.requests = nil
	e.sound = []answer{{verdict: "review", before: func() { e.rename(id, "Нова назва") }}, {verdict: "allow"}}
	e.listen(id, 1)
	if len(e.requests) != 1 {
		t.Errorf("requests = %d, want 1", len(e.requests))
	}
	e.wantStatus(id, video.StatusModeration)

	e.check(id, 2, answer{verdict: "allow"})
	e.listen(id, 2)
	e.wantStatus(id, video.StatusPublished)
	// The sound is approved now, so a new name does not need it.
	e.rename(id, "Ще одна назва")
	e.check(id, 3, answer{verdict: "allow"})
	e.wantStatus(id, video.StatusPublished)
}

func TestDeletedVideoStopsTheSound(t *testing.T) {
	e := newEnv(t)
	id := e.withSound(2)
	e.check(id, 1, answer{verdict: "allow"})
	e.requests = nil
	e.sound = []answer{{verdict: "allow", before: func() {
		if err := e.service.Delete(e.ctx, e.owner, id); err != nil {
			t.Error(err)
		}
	}}}
	e.listen(id, 1)
	if len(e.requests) != 1 {
		t.Errorf("requests = %d, want 1", len(e.requests))
	}
}
