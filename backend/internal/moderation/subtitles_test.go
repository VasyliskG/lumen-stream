package moderation_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// spoken is a transcript where every word takes half a second, from startMs on.
func spoken(startMs int, text string) string {
	words := []map[string]any{}
	for i, word := range strings.Fields(text) {
		words = append(words, map[string]any{"text": word, "startMs": startMs + i*500, "endMs": startMs + (i+1)*500})
	}
	raw, err := json.Marshal([]any{words})
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func (e *env) subtitles(id uuid.UUID) subtitle.Subtitles {
	e.t.Helper()
	found, err := subtitle.NewService(e.pool).Get(e.ctx, e.owner, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return found
}

// wantSubtitles compares the state and the lines, e.g. "published: Привіт / Бувай".
// A draft stands in brackets after its text.
func (e *env) wantSubtitles(id uuid.UUID, want string) {
	e.t.Helper()
	found := e.subtitles(id)
	lines := make([]string, 0, len(found.Lines))
	for _, l := range found.Lines {
		if l.Draft != nil {
			l.Text += "[" + *l.Draft + "]"
		}
		lines = append(lines, l.Text)
	}
	if got := string(found.Status) + ": " + strings.Join(lines, " / "); got != want {
		e.t.Errorf("subtitles = %q, want %q", got, want)
	}
}

func (e *env) correct(id uuid.UUID, startMs int32, text string) {
	e.t.Helper()
	_, err := subtitle.NewService(e.pool).Update(e.ctx, e.owner, id, e.subtitles(id).Version, []subtitle.Edit{{StartMs: startMs, Text: text}})
	if err != nil {
		e.t.Error(err)
	}
}

// subtitled creates a video whose sound was recognized.
func (e *env) subtitled(text string) uuid.UUID {
	e.t.Helper()
	id := e.withSound(1)
	e.sound = []answer{{verdict: "allow", transcript: spoken(0, text)}}
	e.check(id, 1, answer{verdict: "allow"})
	e.listen(id, 1)
	e.wantStatus(id, video.StatusPublished)
	return id
}

func (e *env) checkSubtitles(id uuid.UUID, a answer) {
	e.t.Helper()
	e.answer = a
	if err := e.handleWith(e.checker.HandleSubtitles, id, e.subtitles(id).Version); err != nil {
		e.t.Fatal(err)
	}
}

func TestSoundGivesSubtitles(t *testing.T) {
	e := newEnv(t)
	id := e.withSound(2)
	e.sound = []answer{
		{verdict: "allow", transcript: spoken(57_000, "Добрий день усім глядачам")},
		{verdict: "review", transcript: spoken(0, "усім глядачам каналу")},
	}
	e.requests = nil
	e.check(id, 1, answer{verdict: "allow"})
	e.wantSubtitles(id, "missing: ")
	e.listen(id, 1)
	// The moderator decides about the sound together with the video.
	e.wantStatus(id, video.StatusReview)
	e.wantSubtitles(id, "published: Добрий день усім глядачам каналу")
	for _, r := range e.requests {
		if r.WithTranscript != (r.labels() == "audio") {
			t.Errorf("request %s: withTranscript = %t", r.Key, r.WithTranscript)
		}
	}
	n := 0
	for _, r := range e.requests {
		if r.labels() == "audio" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("the model has listened %d times, want once to each excerpt", n)
	}
}

func TestVideoWithoutWords(t *testing.T) {
	e := newEnv(t)
	silent := e.withSound(1)
	e.sound = []answer{{verdict: "allow", transcript: "[]"}}
	e.check(silent, 1, answer{verdict: "allow"})
	e.listen(silent, 1)
	e.wantSubtitles(silent, "published: ")

	// A service without the model does not say that nobody speaks.
	unknown := e.withSound(1)
	e.sound = []answer{{verdict: "allow"}}
	e.check(unknown, 1, answer{verdict: "allow"})
	e.listen(unknown, 1)
	e.wantStatus(unknown, video.StatusPublished)
	e.wantSubtitles(unknown, "missing: ")
}

// Until the first approval every version of the video is heard again.
func TestNewRecognitionKeepsCorrections(t *testing.T) {
	e := newEnv(t)
	hear := func(id uuid.UUID, version int32, text string) {
		t.Helper()
		e.sound = []answer{{verdict: "review", transcript: spoken(0, text)}}
		e.check(id, version, answer{verdict: "allow"})
		e.listen(id, version)
	}
	id := e.withSound(1)
	hear(id, 1, "перша спроба звуку")
	e.rename(id, "Друга назва")
	hear(id, 2, "друга спроба звуку")
	e.wantSubtitles(id, "published: друга спроба звуку")

	e.correct(id, 0, "Друга спроба звуку!")
	e.rename(id, "Третя назва")
	hear(id, 3, "третя спроба звуку")
	e.wantSubtitles(id, "moderation: друга спроба звуку[Друга спроба звуку!]")
	e.checkSubtitles(id, answer{verdict: "allow"})
	e.rename(id, "Четверта назва")
	hear(id, 4, "четверта спроба звуку")
	e.wantSubtitles(id, "published: Друга спроба звуку!")
}

func TestCorrectionGoesThroughModeration(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name   string
		answer answer
		want   string
		reason string
	}{
		{"allow", answer{verdict: "allow"}, "published: Печемо білий хліб", ""},
		{"review", answer{verdict: "review"}, "review: пичемо білий хліб[Печемо білий хліб]", ""},
		{"reject", answer{verdict: "reject"}, "rejected: пичемо білий хліб[Печемо білий хліб]", "subtitles_violation"},
		{"refused by the service", answer{status: http.StatusBadRequest}, "review: пичемо білий хліб[Печемо білий хліб]", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := e.subtitled("пичемо білий хліб")
			e.correct(id, 0, "  Печемо білий\nхліб ")
			e.wantSubtitles(id, "moderation: пичемо білий хліб[Печемо білий хліб]")
			if !e.subtitles(id).IsAutomatic {
				t.Error("viewers still see the recognized text")
			}
			e.requests = nil
			version := e.subtitles(id).Version
			e.checkSubtitles(id, tc.answer)
			e.wantSubtitles(id, tc.want)
			found := e.subtitles(id)
			if tc.reason == "" && found.Reason != nil || tc.reason != "" && (found.Reason == nil || *found.Reason != tc.reason) {
				t.Errorf("reason = %v, want %q", found.Reason, tc.reason)
			}
			if found.IsAutomatic != (tc.name != "allow") {
				t.Errorf("isAutomatic = %t", found.IsAutomatic)
			}
			if len(e.requests) != 1 || e.requests[0].Key != fmt.Sprintf("subtitles:%s:%d", id, version) ||
				e.requests[0].labels() != "subtitles" || e.requests[0].Items[0].Text != "Печемо білий хліб" {
				t.Errorf("requests = %+v", e.requests)
			}
			e.wantStatus(id, video.StatusPublished)

			e.checkSubtitles(id, answer{verdict: "allow"}) // the event comes twice
			if len(e.requests) != 1 {
				t.Error("a repeated event asks the service again")
			}
		})
	}
}

func TestVerdictAboutOldCorrectionIsIgnored(t *testing.T) {
	e := newEnv(t)
	id := e.subtitled("пичемо білий хліб")
	e.correct(id, 0, "Погане слово")
	e.checkSubtitles(id, answer{verdict: "allow", before: func() { e.correct(id, 0, "Печемо білий хліб") }})
	e.wantSubtitles(id, "moderation: пичемо білий хліб[Печемо білий хліб]")
	// The author takes the correction back while it is checked.
	e.checkSubtitles(id, answer{verdict: "reject", before: func() { e.correct(id, 0, "пичемо білий хліб") }})
	e.wantSubtitles(id, "published: пичемо білий хліб")
	if !e.subtitles(id).IsAutomatic {
		t.Error("the text is the recognized one")
	}
}

func TestLongCorrectionIsSentInParts(t *testing.T) {
	e := newEnv(t)
	id := e.subtitled("перше слово тут")
	// 300 lines of 80 characters are more than one item can have.
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO subtitle_lines (video_id, start_ms, end_ms, text, draft_text)
		SELECT $1, n * 1000, n * 1000 + 500, 'a', repeat('б', 80) FROM generate_series(1, 300) n`, id); err != nil {
		t.Fatal(err)
	}
	e.correct(id, 0, "Перше слово тут")
	e.requests = nil
	e.checkSubtitles(id, answer{verdict: "allow"})
	if len(e.requests) != 1 || e.requests[0].labels() != "subtitles subtitles" {
		t.Fatalf("requests = %d, labels = %q", len(e.requests), e.requests[0].labels())
	}
	lines := 0
	for _, item := range e.requests[0].Items {
		lines += len(strings.Split(item.Text, "\n"))
	}
	if lines != 301 {
		t.Errorf("lines = %d, want 301", lines)
	}
}

func runFFmpeg(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-nostdin"}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, out)
	}
}

// withSegments stores the video as it was before the platform kept the sound.
func (e *env) withSegments(id uuid.UUID) {
	e.t.Helper()
	dir := e.t.TempDir()
	prefix := video.FilePrefix(id) + "hls/144/"
	out := filepath.Join(dir, "whole.ts")
	runFFmpeg(e.t, "-f", "lavfi", "-i", "testsrc=s=64x64:d=2", "-f", "lavfi", "-i", "sine=d=2",
		"-c:v", "libx264", "-c:a", "aac", "-f", "mpegts", out)
	playlist := filepath.Join(dir, "index.m3u8")
	if err := os.WriteFile(playlist, []byte("#EXTM3U\n#EXTINF:2.0,\n0000.ts\n#EXT-X-ENDLIST\n"), 0o600); err != nil {
		e.t.Fatal(err)
	}
	for name, path := range map[string]string{"0000.ts": out, "index.m3u8": playlist} {
		if err := e.files.Upload(e.ctx, prefix+name, path, "video/mp2t"); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *env) old(id uuid.UUID, status video.Status) uuid.UUID {
	e.t.Helper()
	if _, err := e.pool.Exec(e.ctx, `
		WITH v AS (UPDATE videos SET status = $2, published_at = now() WHERE id = $1 RETURNING id)
		INSERT INTO video_renditions (video_id, height, bitrate_kbps, playlist_key) SELECT id, 144, 200, $3 FROM v`,
		id, string(status), video.FilePrefix(id)+"hls/144/index.m3u8"); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestSubtitleOldVideos(t *testing.T) {
	e := newEnv(t)
	e.checker.SetHearPause(0)
	clean := e.old(e.withSound(1), video.StatusPublished)
	cut := e.old(e.processed(), video.StatusPublished)
	e.withSegments(cut)
	waiting := e.withSound(1) // moderation will give it subtitles
	done := e.old(e.subtitled("усе вже готово"), video.StatusPublished)

	e.requests = nil
	e.sound = []answer{{status: http.StatusTooManyRequests}, {verdict: "allow", transcript: spoken(0, "дуже старе відео")}}
	if err := e.checker.SubtitleOld(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.wantSubtitles(clean, "published: дуже старе відео")
	e.wantSubtitles(cut, "published: дуже старе відео")
	e.wantSubtitles(waiting, "missing: ")
	e.wantSubtitles(done, "published: усе вже готово")
	if len(e.requests) != 3 {
		t.Errorf("requests = %d, want 3: two videos and a repeated one", len(e.requests))
	}
	if err := e.checker.SubtitleOld(e.ctx); err != nil || len(e.requests) != 3 {
		t.Errorf("the second run: %v, requests = %d, want no new ones", err, len(e.requests))
	}
}

// Nobody has decided about the sound of an old video, so a doubtful text waits.
func TestDoubtfulTextOfOldVideoIsChecked(t *testing.T) {
	e := newEnv(t)
	id := e.old(e.withSound(1), video.StatusPublished)
	e.sound = []answer{{verdict: "review", transcript: spoken(0, "дуже погане слово")}}
	if err := e.checker.SubtitleOld(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.wantSubtitles(id, "moderation: [дуже погане слово]")
	e.wantStatus(id, video.StatusPublished)
	e.checkSubtitles(id, answer{verdict: "allow"})
	e.wantSubtitles(id, "published: дуже погане слово")
	if !e.subtitles(id).IsAutomatic {
		t.Error("nobody has corrected the text")
	}
}

func TestSubtitleOldVideosFailure(t *testing.T) {
	e := newEnv(t)
	first := e.old(e.withSound(1), video.StatusPublished)
	second := e.old(e.withSound(1), video.StatusPublished)
	e.sound = []answer{{status: http.StatusBadRequest}, {verdict: "allow", transcript: spoken(0, "друге")}}
	if err := e.checker.SubtitleOld(e.ctx); err == nil {
		t.Error("no error about the refused video")
	}
	states := []string{string(e.subtitles(first).Status), string(e.subtitles(second).Status)}
	slices.Sort(states)
	if !slices.Equal(states, []string{"missing", "published"}) {
		t.Errorf("states = %v, one failure must not stop the other video", states)
	}

	e.requests = nil
	e.sound = []answer{{verdict: "allow"}}
	if err := e.checker.SubtitleOld(e.ctx); err == nil || !strings.Contains(err.Error(), "MODERATION_SPEECH_MODEL") {
		t.Errorf("error = %v, want one about the model", err)
	}
	if len(e.requests) != 1 {
		t.Errorf("requests = %d, want 1", len(e.requests))
	}
}
