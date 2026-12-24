package video_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

type env struct {
	t         *testing.T
	ctx       context.Context
	pool      *pgxpool.Pool
	files     *storage.Storage
	service   *video.Service
	processor *video.Processor
	owner     uuid.UUID
	category  int16
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, ctx: context.Background(), pool: testenv.Database(t), files: testenv.Storage(t)}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg must be installed in CI")
		}
		t.Skip("ffmpeg is not installed")
	}
	e.service = video.NewService(e.pool, e.files)
	e.processor = video.NewProcessor(e.pool, e.files, slog.New(slog.DiscardHandler))
	err := e.pool.QueryRow(e.ctx, `
		WITH u AS (INSERT INTO users (email, password_hash, display_name) VALUES ('a@example.com', 'x', 'Author') RETURNING id),
		     c AS (INSERT INTO channels (owner_id, handle, title) SELECT id, 'author', 'Author' FROM u)
		SELECT u.id, (SELECT min(id) FROM categories) FROM u`).Scan(&e.owner, &e.category)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// uploaded creates a video whose file is already accepted.
func (e *env) uploaded(ffmpegArgs ...string) uuid.UUID {
	e.t.Helper()
	path := filepath.Join(e.t.TempDir(), "source.mp4")
	if len(ffmpegArgs) == 0 {
		if err := os.WriteFile(path, []byte("not a video"), 0o600); err != nil {
			e.t.Fatal(err)
		}
	} else if out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error"}, ffmpegArgs...), path)...).CombinedOutput(); err != nil {
		e.t.Fatalf("generate: %v: %s", err, out)
	}
	v, err := e.service.Create(e.ctx, e.owner, video.Input{Title: "Відео", CategoryID: e.category})
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = e.files.DeletePrefix(e.ctx, video.FilePrefix(v.ID)) })
	if _, err := e.service.StartUpload(e.ctx, e.owner, v.ID, "video/mp4", 1); err != nil {
		e.t.Fatal(err)
	}
	if err := e.files.Upload(e.ctx, video.SourceKey(v.ID), path, "video/mp4"); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.service.CompleteUpload(e.ctx, e.owner, v.ID); err != nil {
		e.t.Fatal(err)
	}
	return v.ID
}

func event(id uuid.UUID) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"videoId":%q,"contentVersion":1}`, id))
}

func (e *env) process(id uuid.UUID) {
	e.t.Helper()
	if err := e.processor.HandleUploaded(e.ctx, event(id)); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) get(id uuid.UUID) video.Video {
	e.t.Helper()
	v, err := e.service.Get(e.ctx, e.owner, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

// keys lists the files of the video without the common prefix.
func (e *env) keys(id uuid.UUID) []string {
	e.t.Helper()
	keys, err := e.files.Keys(e.ctx, video.FilePrefix(id))
	if err != nil {
		e.t.Fatal(err)
	}
	for i := range keys {
		keys[i] = strings.TrimPrefix(keys[i], video.FilePrefix(id))
	}
	slices.Sort(keys)
	return keys
}

func (e *env) count(query string, id uuid.UUID) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, query, id).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestProcessVideo(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded("-f", "lavfi", "-i", "testsrc2=size=426x240:rate=25:duration=6")

	for range 2 { // a repeated event must change nothing
		e.process(id)
	}

	v := e.get(id)
	if v.Status != video.StatusModeration || v.DurationMs == nil || *v.DurationMs != 6000 || v.ThumbnailURL == nil || v.Reason != nil {
		t.Errorf("video = %+v", v)
	}
	want := []string{
		"frames/01.jpg", "frames/02.jpg",
		"hls/144/0000.ts", "hls/144/0001.ts", "hls/144/index.m3u8",
		"hls/240/0000.ts", "hls/240/0001.ts", "hls/240/index.m3u8",
		"thumbnail.jpg",
	}
	if got := e.keys(id); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	if n := e.count("SELECT count(*) FROM video_renditions WHERE video_id = $1", id); n != 2 {
		t.Errorf("renditions = %d, want 2", n)
	}
	if n := e.count("SELECT count(*) FROM outbox_events WHERE topic = '"+string(outbox.VideoProcessed)+"' AND payload->>'videoId' = $1::uuid::text", id); n != 1 {
		t.Errorf("events = %d, want 1", n)
	}
}

func TestProcessRejectsFile(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"not a video", nil, video.ReasonNotVideo},
		{"too long", []string{"-f", "lavfi", "-i", "color=size=64x64:rate=1:duration=905"}, video.ReasonTooLong},
		{"too small", []string{"-f", "lavfi", "-i", "color=size=32x32:rate=5:duration=1"}, video.ReasonResolution},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := e.uploaded(tc.args...)
			e.process(id)
			v := e.get(id)
			if v.Status != video.StatusFailed || v.Reason == nil || *v.Reason != tc.want {
				t.Errorf("status = %s, reason = %v, want failed, %s", v.Status, v.Reason, tc.want)
			}
			if keys := e.keys(id); len(keys) != 0 {
				t.Errorf("files are left: %v", keys)
			}
		})
	}
}

func TestProcessGivesUpAfterThreeAttempts(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded("-f", "lavfi", "-i", "color=size=64x64:rate=5:duration=1")
	// The file disappears, which is an error of the server and not of the author.
	if err := e.files.Delete(e.ctx, video.SourceKey(id)); err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		if err := e.processor.HandleUploaded(e.ctx, event(id)); err == nil {
			t.Fatalf("attempt %d: no error, so the event would not come again", attempt)
		}
		if got := e.get(id).Status; got != video.StatusProcessing {
			t.Fatalf("attempt %d: status = %s", attempt, got)
		}
	}
	e.process(id)
	if v := e.get(id); v.Status != video.StatusFailed || *v.Reason != video.ReasonFailed {
		t.Errorf("status = %s, reason = %v", v.Status, v.Reason)
	}
}

func TestStoppedWorkerReturnsTheAttempt(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded("-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=20")
	ctx, cancel := context.WithCancel(e.ctx)
	done := make(chan error)
	go func() { done <- e.processor.HandleUploaded(ctx, event(id)) }()
	for e.get(id).Status != video.StatusProcessing {
		select {
		case err := <-done:
			t.Fatalf("processing ended too early: %v", err)
		default:
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if v := e.get(id); v.Status != video.StatusUploaded {
		t.Errorf("status = %s, want uploaded", v.Status)
	}
	if n := e.count("SELECT attempts FROM transcode_jobs WHERE video_id = $1", id); n != 0 {
		t.Errorf("attempts = %d, want 0", n)
	}
}

func TestDeletedVideo(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded("-f", "lavfi", "-i", "color=size=64x64:rate=5:duration=1")
	if err := e.service.Delete(e.ctx, e.owner, id); err != nil {
		t.Fatal(err)
	}
	e.process(id) // the upload event comes after the deletion
	if err := e.processor.HandleDeleted(e.ctx, event(id)); err != nil {
		t.Fatal(err)
	}
	if keys := e.keys(id); len(keys) != 0 {
		t.Errorf("files are left: %v", keys)
	}
}

func TestCleanTempKeepsFreshDirectories(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	old, fresh := filepath.Join(os.TempDir(), "lumen-video-old"), filepath.Join(os.TempDir(), "lumen-video-fresh")
	for _, dir := range []string{old, fresh} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	if err := video.CleanTemp(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("the old directory is left")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("the fresh directory is removed")
	}
}
