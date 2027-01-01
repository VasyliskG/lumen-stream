package video_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	if err := e.pool.QueryRow(e.ctx, "SELECT min(id) FROM categories").Scan(&e.category); err != nil {
		t.Fatal(err)
	}
	e.owner = e.author("first")
	return e
}

// author creates a user with a channel.
func (e *env) author(handle string) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	err := e.pool.QueryRow(e.ctx, `
		WITH u AS (INSERT INTO users (email, password_hash, display_name) VALUES ($1 || '@example.com', 'x', 'Author') RETURNING id),
		     c AS (INSERT INTO channels (owner_id, handle, title) SELECT id, $1, 'Author' FROM u)
		SELECT id FROM u`, handle).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// uploaded creates a video whose file is already accepted.
func (e *env) uploaded(ffmpegArgs ...string) uuid.UUID {
	e.t.Helper()
	return e.uploadedBy(e.owner, ffmpegArgs...)
}

func (e *env) uploadedBy(owner uuid.UUID, ffmpegArgs ...string) uuid.UUID {
	e.t.Helper()
	path := filepath.Join(e.t.TempDir(), "source.mp4")
	if len(ffmpegArgs) == 0 {
		if err := os.WriteFile(path, []byte("not a video"), 0o600); err != nil {
			e.t.Fatal(err)
		}
	} else if out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error"}, ffmpegArgs...), path)...).CombinedOutput(); err != nil {
		e.t.Fatalf("generate: %v: %s", err, out)
	}
	v, err := e.service.Create(e.ctx, owner, video.Input{Title: "Відео", CategoryID: e.category})
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = e.files.DeletePrefix(e.ctx, video.FilePrefix(v.ID)) })
	if _, err := e.service.StartUpload(e.ctx, owner, v.ID, "video/mp4", 1); err != nil {
		e.t.Fatal(err)
	}
	if err := e.files.Upload(e.ctx, video.SourceKey(v.ID), path, "video/mp4"); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.service.CompleteUpload(e.ctx, owner, v.ID); err != nil {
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

// tiny is a video that is converted at once.
var tiny = []string{"-f", "lavfi", "-i", "color=size=64x64:rate=5:duration=1"}

// startJob makes the video look like one that another worker converts now.
func (e *env) startJob(id uuid.UUID) {
	e.t.Helper()
	e.exec("UPDATE videos SET status = 'processing' WHERE id = $1", id)
	e.exec("UPDATE transcode_jobs SET status = 'running', attempts = 1, updated_at = now() WHERE video_id = $1", id)
}

// abandon moves the last sign of life of the conversion into the past.
func (e *env) abandon(id uuid.UUID) {
	e.t.Helper()
	e.exec("UPDATE transcode_jobs SET updated_at = now() - interval '1 minute' WHERE video_id = $1", id)
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(e.ctx, query, args...); err != nil {
		e.t.Fatal(err)
	}
}

// wantStatus checks videos of any author.
func (e *env) wantStatus(want video.Status, ids ...uuid.UUID) {
	e.t.Helper()
	for _, id := range ids {
		var got video.Status
		if err := e.pool.QueryRow(e.ctx, "SELECT status FROM videos WHERE id = $1", id).Scan(&got); err != nil {
			e.t.Fatal(err)
		}
		if got != want {
			e.t.Errorf("video %s: status = %s, want %s", id, got, want)
		}
	}
}

func TestAuthorsTakeTurns(t *testing.T) {
	e := newEnv(t)
	second, third := e.author("second"), e.author("third")
	first1, first2, first3 := e.uploaded(tiny...), e.uploaded(tiny...), e.uploaded(tiny...)
	second1, second2 := e.uploadedBy(second, tiny...), e.uploadedBy(second, tiny...)
	third1 := e.uploadedBy(third, tiny...)

	// The event of any video starts the work on all.
	e.process(third1)

	rows, err := e.pool.Query(e.ctx, "SELECT video_id FROM transcode_jobs WHERE status = 'done' ORDER BY updated_at")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatal(err)
	}
	if want := []uuid.UUID{first1, second1, third1, first2, second2, first3}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestBusyAuthorWaits(t *testing.T) {
	e := newEnv(t)
	running, waiting := e.uploaded(tiny...), e.uploaded(tiny...)
	other := e.uploadedBy(e.author("second"), tiny...)
	e.startJob(running)

	e.process(waiting)
	e.wantStatus(video.StatusModeration, other)
	e.wantStatus(video.StatusProcessing, running)
	e.wantStatus(video.StatusUploaded, waiting)

	// The worker of the first video was killed. Its event comes to another one.
	e.abandon(running)
	e.process(running)
	e.wantStatus(video.StatusModeration, running, waiting)
	if n := e.count("SELECT attempts FROM transcode_jobs WHERE video_id = $1", running); n != 2 {
		t.Errorf("attempts = %d, want 2", n)
	}
}

func TestFailureDoesNotStopTheQueue(t *testing.T) {
	e := newEnv(t)
	broken := e.uploaded(tiny...)
	if err := e.files.Delete(e.ctx, video.SourceKey(broken)); err != nil {
		t.Fatal(err)
	}
	other := e.uploadedBy(e.author("second"), tiny...)
	if err := e.processor.HandleUploaded(e.ctx, event(broken)); err == nil {
		t.Error("no error, so the event would not come again")
	}
	e.wantStatus(video.StatusModeration, other)
	e.wantStatus(video.StatusProcessing, broken)
}

func TestTwoWorkersConvertEveryVideoOnce(t *testing.T) {
	e := newEnv(t)
	second := e.author("second")
	ids := []uuid.UUID{}
	for range 3 {
		ids = append(ids, e.uploaded(tiny...), e.uploadedBy(second, tiny...))
	}

	var wg sync.WaitGroup
	for range 2 {
		processor := video.NewProcessor(e.pool, e.files, slog.New(slog.DiscardHandler))
		wg.Go(func() {
			for _, id := range ids {
				if err := processor.HandleUploaded(e.ctx, event(id)); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()

	e.wantStatus(video.StatusModeration, ids...)
	for _, id := range ids {
		if n := e.count("SELECT attempts FROM transcode_jobs WHERE video_id = $1", id); n != 1 {
			t.Errorf("attempts = %d, want 1", n)
		}
		if n := e.count("SELECT count(*) FROM outbox_events WHERE topic = '"+string(outbox.VideoProcessed)+"' AND payload->>'videoId' = $1::uuid::text", id); n != 1 {
			t.Errorf("events = %d, want 1", n)
		}
	}
}

func TestLostVideoStopsTheConversion(t *testing.T) {
	long := []string{"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=30", "-preset", "ultrafast"}
	for name, lose := range map[string]func(*env, uuid.UUID){
		"deleted": func(e *env, id uuid.UUID) {
			if err := e.service.Delete(e.ctx, e.owner, id); err != nil {
				e.t.Fatal(err)
			}
		},
		"taken by another worker": func(e *env, id uuid.UUID) {
			e.exec("UPDATE transcode_jobs SET attempts = attempts + 1, updated_at = now() WHERE video_id = $1", id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.processor.SetHeartbeat(50 * time.Millisecond)
			id := e.uploaded(long...)
			ctx, cancel := context.WithTimeout(e.ctx, time.Minute)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- e.processor.HandleUploaded(ctx, event(id)) }()
			for e.count("SELECT count(*) FROM transcode_jobs WHERE status = 'running' AND video_id = $1", id) == 0 {
				time.Sleep(10 * time.Millisecond)
			}
			lose(e, id)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			for _, key := range e.keys(id) {
				// The finished parts are of use for the worker that has the video now.
				if key != "source" && (name == "deleted" || !strings.HasPrefix(key, "parts/")) {
					t.Errorf("the conversion went on and stored %s", key)
				}
			}
		})
	}
}

func TestProcessVideo(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded("-f", "lavfi", "-i", "testsrc2=size=426x240:rate=25:duration=6")

	// An earlier try has left files that the new one does not have.
	old := filepath.Join(t.TempDir(), "old.wav")
	if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{video.AudioKey(id, time.Minute), video.FilePrefix(id) + "hls/old/144/0009.ts", video.FilePrefix(id) + "thumbnails/old.jpg"} {
		if err := e.files.Upload(e.ctx, key, old, "audio/wav"); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 { // a repeated event must change nothing
		e.process(id)
	}

	v := e.get(id)
	if v.Status != video.StatusModeration || v.DurationMs == nil || *v.DurationMs != 6000 || v.ThumbnailURL == nil || v.Reason != nil {
		t.Errorf("video = %+v", v)
	}
	want := []string{
		"frames/01.jpg", "frames/02.jpg",
		"hls/*/144/0000.m4s", "hls/*/144/0001.m4s", "hls/*/144/index.m3u8", "hls/*/144/init.mp4",
		"hls/*/240/0000.m4s", "hls/*/240/0001.m4s", "hls/*/240/index.m3u8", "hls/*/240/init.mp4",
		"thumbnails/*.jpg",
	}
	if got := withoutVersion(e.keys(id)); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	if n := e.count("SELECT count(*) FROM video_renditions WHERE video_id = $1", id); n != 2 {
		t.Errorf("renditions = %d, want 2", n)
	}
	if n := e.count("SELECT count(*) FROM outbox_events WHERE topic = '"+string(outbox.VideoProcessed)+"' AND payload->>'videoId' = $1::uuid::text", id); n != 1 {
		t.Errorf("events = %d, want 1", n)
	}
}

var version = regexp.MustCompile(`^(hls|thumbnails)/[0-9a-f]{8}`)

func withoutVersion(keys []string) []string {
	replaced := make([]string, len(keys))
	for i, key := range keys {
		replaced[i] = version.ReplaceAllString(key, "$1/*")
	}
	return replaced
}

// Browsers and the gateway keep files by their keys, so a key must never get new content.
func TestRepeatedConversionUsesNewKeys(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded(tiny...)
	source := filepath.Join(t.TempDir(), "source")
	if err := e.files.Download(e.ctx, video.SourceKey(id), source); err != nil {
		t.Fatal(err)
	}
	e.process(id)
	first := e.keys(id)

	if err := e.files.Upload(e.ctx, video.SourceKey(id), source, "video/mp4"); err != nil {
		t.Fatal(err)
	}
	e.exec("UPDATE videos SET status = 'uploaded' WHERE id = $1", id)
	e.exec("UPDATE transcode_jobs SET status = 'queued', attempts = 0 WHERE video_id = $1", id)
	e.process(id)
	second := e.keys(id)
	if !slices.Equal(withoutVersion(first), withoutVersion(second)) {
		t.Errorf("files = %v, then %v", first, second)
	}
	for _, key := range second {
		if !strings.HasPrefix(key, "frames/") && slices.Contains(first, key) {
			t.Errorf("%s was written twice", key)
		}
	}
}

func TestProcessKeepsSoundForModeration(t *testing.T) {
	e := newEnv(t)
	id := e.uploaded("-f", "lavfi", "-i", "testsrc2=size=128x72:rate=5:duration=61", "-f", "lavfi", "-i", "sine=duration=61")
	e.process(id)
	e.wantStatus(video.StatusModeration, id)
	got := slices.DeleteFunc(e.keys(id), func(key string) bool { return !strings.HasPrefix(key, "audio/") })
	if !slices.Equal(got, []string{"audio/00000000.wav", "audio/00058000.wav"}) {
		t.Errorf("sound = %v", got)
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
		e.abandon(id) // the event comes again after a pause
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
