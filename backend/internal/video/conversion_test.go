package video_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// stopWhen runs the worker and stops it as soon as the condition is true.
func (e *env) stopWhen(id uuid.UUID, isTime func() bool) {
	e.t.Helper()
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- e.processor.HandleUploaded(ctx, event(id)) }()
	for !isTime() {
		select {
		case err := <-done:
			e.t.Fatalf("the conversion ended too early: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	if err := <-done; err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) has(id uuid.UUID, prefix string) bool {
	return slices.ContainsFunc(e.keys(id), func(key string) bool { return strings.HasPrefix(key, prefix) })
}

const (
	countRenditions = "SELECT count(*) FROM video_renditions WHERE video_id = $1"
	countProcessed  = "SELECT count(*) FROM outbox_events WHERE topic = '" + string(outbox.VideoProcessed) + "' AND payload->>'videoId' = $1::uuid::text"
)

func (e *env) jobStatus(id uuid.UUID) (status string) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.ctx, "SELECT status FROM transcode_jobs WHERE video_id = $1", id).Scan(&status); err != nil {
		e.t.Fatal(err)
	}
	return status
}

func (e *env) wantClean(id uuid.UUID) {
	e.t.Helper()
	for _, key := range e.keys(id) {
		if key == "source" || strings.HasPrefix(key, "parts/") {
			e.t.Errorf("%s is left", key)
		}
	}
}

func TestFirstQualityComesEarly(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded("-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=25", "-f", "lavfi", "-i", "sine=duration=25", "-preset", "ultrafast")
	e.stopWhen(id, func() bool { return e.get(id).Status == video.StatusModeration })

	e.wantStatus(video.StatusModeration, id)
	if n := e.count(countRenditions, id); n != 1 {
		t.Errorf("renditions = %d, want 1", n)
	}
	if n := e.count(countProcessed, id); n != 1 {
		t.Errorf("events for moderation = %d, want 1", n)
	}
	if got := e.jobStatus(id); got != "queued" {
		t.Errorf("job = %s, want queued", got)
	}
	if !e.has(id, "frames/") || !e.has(id, "audio/") {
		t.Error("moderation has nothing to look at")
	}

	// A moderator is faster than the other qualities.
	e.exec("UPDATE videos SET status = 'published', published_at = now() WHERE id = $1", id)
	var first string
	if err := e.pool.QueryRow(e.ctx, "SELECT playlist_key FROM video_renditions WHERE video_id = $1", id).Scan(&first); err != nil {
		t.Fatal(err)
	}
	e.process(id)
	e.wantStatus(video.StatusPublished, id)
	if n := e.count(countRenditions, id); n != 6 {
		t.Errorf("renditions = %d, want 6", n)
	}
	if n := e.count(countProcessed, id); n != 1 {
		t.Errorf("events for moderation = %d, want still 1", n)
	}
	if !slices.Contains(e.keys(id), strings.TrimPrefix(first, video.FilePrefix(id))) {
		t.Error("the first quality has lost its files")
	}
	e.wantClean(id)

	master, err := e.service.MasterPlaylist(e.ctx, video.Viewer{}, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\n720.m3u8\n", "\n720-av1.m3u8\n", "\n360-av1.m3u8\n", `CODECS="avc1.64`, `CODECS="av01.0.`, `,mp4a.40.2"`} {
		if !strings.Contains(master, want) {
			t.Errorf("no %q in\n%s", want, master)
		}
	}
	playlist, err := e.service.Playlist(e.ctx, video.Viewer{}, id, "720-av1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(playlist, `#EXT-X-MAP:URI="http`) || strings.Contains(playlist, "\n0000.m4s") {
		t.Errorf("the links are not signed:\n%s", playlist)
	}
}

func TestFailureKeepsTheFirstQuality(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded("-f", "lavfi", "-i", "testsrc2=size=854x480:rate=30:duration=25", "-preset", "ultrafast")
	e.stopWhen(id, func() bool { return e.get(id).Status == video.StatusModeration })
	e.exec("UPDATE videos SET status = 'published', published_at = now() WHERE id = $1", id)
	e.exec("UPDATE transcode_jobs SET attempts = 2 WHERE video_id = $1", id)
	if err := e.files.Delete(e.ctx, video.SourceKey(id)); err != nil {
		t.Fatal(err)
	}
	e.process(id)
	e.wantStatus(video.StatusPublished, id)
	if got := e.jobStatus(id); got != "failed" {
		t.Errorf("job = %s, want failed", got)
	}
	if _, err := e.service.Playlist(e.ctx, video.Viewer{}, id, "240"); err != nil {
		t.Errorf("the first quality: %v", err)
	}
	if n := e.count(countRenditions, id); n != 1 {
		t.Errorf("renditions = %d, want 1", n)
	}
	e.wantClean(id)
}

func TestRepeatedAttemptUsesFinishedParts(t *testing.T) {
	e := newEnv(t)
	source := func(color string) []string {
		return []string{"-f", "lavfi", "-i", "color=" + color + ":size=256x144:rate=60:duration=90", "-preset", "ultrafast"}
	}
	id := e.uploaded(source("white")...)
	e.stopWhen(id, func() bool { return e.has(id, "parts/") })
	e.wantStatus(video.StatusUploaded, id)
	made := 0
	for _, key := range e.keys(id) {
		if strings.HasPrefix(key, "parts/") {
			made++
		}
	}

	// The rest is made from a black video, so the picture tells which parts are new.
	black := filepath.Join(t.TempDir(), "black.mp4")
	if out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error"}, source("black")...), black)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := e.files.Upload(e.ctx, video.SourceKey(id), black, "video/mp4"); err != nil {
		t.Fatal(err)
	}
	e.process(id)
	e.wantStatus(video.StatusModeration, id)
	e.wantClean(id)
	light := e.brightness(id)
	white := 0
	for _, l := range light {
		if l > 200 {
			white++
		}
	}
	if len(light) != 90 || white != 20*made {
		t.Errorf("%d of %d seconds are old, want %d", white, len(light), 20*made)
	}
}

// brightness has one value for every second of the smallest quality.
func (e *env) brightness(id uuid.UUID) []byte {
	e.t.Helper()
	file := filepath.Join(e.t.TempDir(), "whole")
	if err := video.JoinSegments(e.ctx, e.files, e.smallest(id), file); err != nil {
		e.t.Fatal(err)
	}
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", file, "-vf", "fps=1,scale=1:1", "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) smallest(id uuid.UUID) (key string) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.ctx, "SELECT playlist_key FROM video_renditions WHERE video_id = $1 ORDER BY height LIMIT 1", id).Scan(&key); err != nil {
		e.t.Fatal(err)
	}
	return key
}

// makeOld gives a processed video the files that the platform made before: MPEG-TS
// without the names of the codecs.
func (e *env) makeOld(id uuid.UUID) {
	e.t.Helper()
	rows, err := e.pool.Query(e.ctx, "SELECT height, playlist_key FROM video_renditions WHERE video_id = $1 AND codec = 'h264'", id)
	if err != nil {
		e.t.Fatal(err)
	}
	found := map[int]string{}
	for rows.Next() {
		var (
			height int
			key    string
		)
		if err := rows.Scan(&height, &key); err != nil {
			e.t.Fatal(err)
		}
		found[height] = key
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	e.exec("DELETE FROM video_renditions WHERE video_id = $1 AND codec <> 'h264'", id)
	for height, key := range found {
		dir := e.t.TempDir()
		whole := filepath.Join(dir, "whole")
		if err := video.JoinSegments(e.ctx, e.files, key, whole); err != nil {
			e.t.Fatal(err)
		}
		if out, err := exec.Command("ffmpeg", "-v", "error", "-i", whole, "-c", "copy", "-f", "hls", "-hls_time", "1", "-hls_playlist_type", "vod",
			"-hls_segment_filename", filepath.Join(dir, "%04d.ts"), filepath.Join(dir, "index.m3u8")).CombinedOutput(); err != nil {
			e.t.Fatalf("%v: %s", err, out)
		}
		if err := os.Remove(whole); err != nil {
			e.t.Fatal(err)
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			e.t.Fatal(err)
		}
		folder := video.FilePrefix(id) + "hls/old/" + strconv.Itoa(height) + "/"
		for _, file := range files {
			if err := e.files.Upload(e.ctx, folder+file.Name(), filepath.Join(dir, file.Name()), "video/mp2t"); err != nil {
				e.t.Fatal(err)
			}
		}
		if err := e.files.DeletePrefix(e.ctx, strings.TrimSuffix(key, "index.m3u8")); err != nil {
			e.t.Fatal(err)
		}
		e.exec("UPDATE video_renditions SET playlist_key = $3, codecs = NULL WHERE video_id = $1 AND height = $2", id, height, folder+"index.m3u8")
	}
}

func TestRepackOld(t *testing.T) {
	e := newEnv(t)
	e.processor.SetRepackPause(0)
	withSound := []string{"-f", "lavfi", "-i", "testsrc2=size=426x240:rate=25:duration=9", "-f", "lavfi", "-i", "sine=duration=9"}
	old, broken, modern := e.uploaded(withSound...), e.uploaded(tiny...), e.uploaded(tiny...)
	e.process(old)
	e.makeOld(old)
	e.makeOld(broken)
	if err := e.files.Delete(e.ctx, strings.TrimSuffix(e.smallest(broken), "index.m3u8")+"0000.ts"); err != nil {
		t.Fatal(err)
	}
	before, untouched := e.keys(broken), e.keys(modern)

	// The old format plays without the command.
	master, err := e.service.MasterPlaylist(e.ctx, video.Viewer{ID: &e.owner}, old)
	if err != nil || strings.Contains(master, "CODECS") || !strings.Contains(master, "\n240.m3u8\n") {
		t.Errorf("master = %v\n%s", err, master)
	}

	if err := e.processor.RepackOld(e.ctx); err == nil {
		t.Error("the broken video is not reported")
	}
	got := slices.DeleteFunc(withoutVersion(e.keys(old)), func(key string) bool { return !strings.HasPrefix(key, "hls/") })
	want := []string{}
	for _, quality := range []string{"144", "240"} {
		for _, file := range []string{"0000.m4s", "0001.m4s", "0002.m4s", "index.m3u8", "init.mp4"} {
			want = append(want, "hls/*/"+quality+"/"+file)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	if master, err = e.service.MasterPlaylist(e.ctx, video.Viewer{ID: &e.owner}, old); err != nil || strings.Count(master, `CODECS="avc1.`) != 2 {
		t.Errorf("master = %v\n%s", err, master)
	}
	if after := e.keys(broken); !slices.Equal(before, after) {
		t.Errorf("files of the broken video = %v, before %v", after, before)
	}
	if after := e.keys(modern); !slices.Equal(untouched, after) {
		t.Errorf("files of the new video = %v, before %v", after, untouched)
	}

	first := e.keys(old)
	_ = e.processor.RepackOld(e.ctx) // the broken video again
	if !slices.Equal(first, e.keys(old)) {
		t.Error("the second run has changed a video in the new format")
	}
}
