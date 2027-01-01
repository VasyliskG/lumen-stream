package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/config"
	"github.com/VasyliskG/lumen-stream/backend/internal/media"
)

var quiet = slog.New(slog.DiscardHandler)

func testClient(t *testing.T, handler http.HandlerFunc) *client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := newClient(srv.URL, "", quiet)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCheckSettings(t *testing.T) {
	ready := config.Config{Env: "development", ModerationURL: "http://localhost:8090"}
	production, alone := ready, ready
	production.Env = "production"
	alone.ModerationURL = ""
	tests := []struct {
		name     string
		cfg      config.Config
		password string
		want     string // part of the error
	}{
		{"ready", ready, "secret password", ""},
		{"a short password in production", production, "nineteen characters", "20 characters"},
		{"production", production, "exactly 20 character", ""},
		{"no password", ready, "", "DEMO_PASSWORD"},
		{"no moderation", alone, "secret password", "MODERATION_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkSettings(tt.cfg, tt.password)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("checkSettings() = %v, want an error about %q", err, tt.want)
			}
		})
	}
}

func TestProductionNeedsPermission(t *testing.T) {
	production := config.Config{Env: "production"}
	for _, allowed := range []string{"", "no", "true"} {
		if err := checkPermission(production, allowed); err == nil || !strings.Contains(err.Error(), "DEMO_ALLOW_PRODUCTION") {
			t.Errorf("checkPermission(production, %q) = %v, want a refusal", allowed, err)
		}
	}
	if err := checkPermission(production, "yes"); err != nil {
		t.Error(err)
	}
	if err := checkPermission(config.Config{Env: "development"}, ""); err != nil {
		t.Error(err)
	}
}

func TestPutFileThroughAnotherAddress(t *testing.T) {
	var host, query, body string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		host, query, body = r.Host, r.URL.RawQuery, string(data)
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := putFile(t.Context(), "https://site.example/media/a?X-Amz-Signature=abc", srv.URL, path, "video/mp4"); err != nil {
		t.Fatal(err)
	}
	if host != "site.example" || query != "X-Amz-Signature=abc" || body != "video" {
		t.Errorf("got host %q, query %q, body %q", host, query, body)
	}
}

func TestSignInRegistersOnce(t *testing.T) {
	password := "" // of the account on the server
	var registered int
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		right := password != "" && strings.Contains(string(body), password)
		switch {
		case r.URL.Path == "/api/v1/auth/login" && right:
			_, _ = io.WriteString(w, `{"id":"1","roles":["viewer"]}`)
		case r.URL.Path == "/api/v1/auth/login":
			w.WriteHeader(http.StatusUnauthorized)
		case password != "":
			w.WriteHeader(http.StatusConflict)
		default:
			password = "first password"
			registered++
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":"1","roles":["viewer"]}`)
		}
	})
	user := demoUser{Key: "demo-ivan", Name: "Іван"}
	s := &seeder{password: "first password", logger: quiet}
	for range 2 {
		if me, err := s.signIn(t.Context(), c, user); err != nil || me.ID != "1" {
			t.Fatalf("signIn() = %+v, %v", me, err)
		}
	}
	if registered != 1 {
		t.Errorf("registered %d times, want 1", registered)
	}

	s.password = "second secret"
	_, err := s.signIn(t.Context(), c, user)
	if err == nil || !strings.Contains(err.Error(), "another password") {
		t.Errorf("signIn() error = %v, want one about the password", err)
	}
	if strings.Contains(err.Error(), s.password) {
		t.Error("the error shows the password")
	}
}

func TestListAllReadsEveryPage(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "" {
			_, _ = io.WriteString(w, `{"items":[1,2],"nextCursor":"a b"}`)
			return
		}
		_, _ = io.WriteString(w, `{"items":[3],"nextCursor":null}`)
	})
	got, err := listAll[int](t.Context(), c, "/list")
	if err != nil || len(got) != 3 {
		t.Errorf("listAll() = %v, %v, want 3 items", got, err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	for value, want := range map[string]time.Duration{"": minRetryWait, "1": minRetryWait, "600": 10 * time.Minute} {
		if got := parseRetryAfter(value); got != want {
			t.Errorf("parseRetryAfter(%q) = %s, want %s", value, got, want)
		}
	}
}

func TestPutFileHidesTheSignature(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	address := srv.URL
	srv.Close()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := putFile(t.Context(), address+"/media?X-Amz-Signature=abc", "", path, "video/mp4")
	if err == nil || strings.Contains(err.Error(), "abc") {
		t.Errorf("putFile() error = %v, want one without the signature", err)
	}
}

func TestSettle(t *testing.T) {
	tests := []struct {
		name  string
		items []content
		want  string // part of the error
	}{
		{"held content stays in the queue", []content{
			{id: "1", status: statusPublished}, {id: "2", status: statusReview, held: true}, {id: "3", status: statusRejected},
		}, ""},
		{"without a moderator the queue is final", []content{{id: "1", status: statusReview}}, ""},
		{"a broken video stops the run", []content{{id: "1", name: "Вок", status: statusFailed, reason: "no picture"}}, "no picture"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &seeder{logger: quiet}
			err := s.settle(t.Context(), func(context.Context) ([]content, error) { return tt.items, nil })
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("settle() = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestApproveSkipsOtherContent(t *testing.T) {
	var decided []string
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"items":[{"id":"c1","contentId":"mine"},{"id":"c2","contentId":"foreign"}],"nextCursor":null}`)
			return
		}
		decided = append(decided, r.URL.Path)
		w.WriteHeader(http.StatusConflict) // another moderator was faster
	})
	s := &seeder{logger: quiet, users: map[string]*account{demoModerator: {client: c}}}
	if err := s.approve(t.Context(), map[string]bool{"mine": true}); err != nil {
		t.Fatal(err)
	}
	if len(decided) != 1 || decided[0] != "/api/v1/moderation/queue/c1/decision" {
		t.Errorf("decided %v, want only c1", decided)
	}
}

func TestFetch(t *testing.T) {
	const body = "film"
	sum := sha256.Sum256([]byte(body))
	var requests int
	answer := body
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = io.WriteString(w, answer)
	}))
	defer srv.Close()
	src := source{URL: srv.URL + "/film.webm", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}
	dir := t.TempDir()
	films := &library{dir: dir, logger: quiet}

	answer = "another film"
	if _, err := films.fetch(t.Context(), src); err == nil {
		t.Fatal("fetch() accepts a changed file")
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("a failed download left %v", files)
	}

	answer, requests = body, 0
	path, err := films.fetch(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := films.fetch(t.Context(), src); err != nil || requests != 1 {
		t.Errorf("second fetch: error %v, %d requests, want the cached file", err, requests)
	}
	if err := os.WriteFile(path, []byte("dama"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := films.fetch(t.Context(), src); err != nil || requests != 2 {
		t.Errorf("fetch after damage: error %v, %d requests, want a new download", err, requests)
	}
}

func TestCut(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg must be installed in CI")
		}
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.mkv"), filepath.Join(dir, "out.mp4")
	// Pixels are 4:3, so a 1440x1080 picture is shown as 1920x1080.
	made, err := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=1440x1080:rate=10:duration=4", "-f", "lavfi", "-i", "sine=duration=4",
		"-vf", "setsar=4/3", "-c:v", "libx264", "-preset", "ultrafast", input).CombinedOutput()
	if err != nil {
		t.Fatalf("make a test video: %v: %s", err, made)
	}
	if err := cut(t.Context(), input, output, clip{Start: time.Second, Length: 2 * time.Second, Mute: true}); err != nil {
		t.Fatal(err)
	}
	info, err := media.Probe(t.Context(), output)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 1280 || info.Height != 720 || info.HasAudio || info.Duration.Round(100*time.Millisecond) != 2*time.Second {
		t.Errorf("got %+v, want 1280x720, 2s, no audio", info)
	}
	if err := cut(t.Context(), input, output, clip{Length: 2 * time.Second, Upright: true}); err != nil {
		t.Fatal(err)
	}
	if info, err = media.Probe(t.Context(), output); err != nil || info.Width != 606 || info.Height != 1080 || !info.IsShort() {
		t.Errorf("an upright clip is %+v, %v, want 606x1080", info, err)
	}
	if err := cut(t.Context(), filepath.Join(dir, "missing"), output, clip{}); err == nil || errors.Is(err, context.Canceled) {
		t.Errorf("cut() of a missing file: error = %v", err)
	}
}

func TestLockAllowsOneCommand(t *testing.T) {
	dir := t.TempDir()
	unlock, err := lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock(dir); err == nil {
		t.Error("two commands can run together")
	}
	unlock()
	if unlock, err = lock(dir); err != nil {
		t.Fatalf("lock() after unlock: %v", err)
	}
	unlock()
}
