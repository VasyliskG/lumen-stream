package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
)

func TestShutdownFinishesRequests(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "done")
	})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- run(ctx, listener, handler, 10*time.Second) }()

	url := "http://" + listener.Addr().String()
	answer := make(chan string, 1)
	go func() {
		resp, err := http.Get(url)
		if err != nil {
			answer <- err.Error()
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		answer <- string(body)
	}()

	<-started
	stop()
	// The listener closes first, while the request is still in progress.
	for {
		conn, err := net.Dial("tcp", listener.Addr().String())
		if err != nil {
			break
		}
		_ = conn.Close()
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case err := <-stopped:
		t.Fatalf("run() returned %v before the request ended", err)
	default:
	}
	close(release)
	if got := <-answer; got != "done" {
		t.Errorf("answer = %q, want done", got)
	}
	if err := <-stopped; err != nil {
		t.Errorf("run() = %v, want nil", err)
	}
}

func TestParseCreateClient(t *testing.T) {
	name, scopes, perMinute, err := parseCreateClient([]string{"platform", "--scopes", "check, admin", "--requests-per-minute", "600"})
	if err != nil || name != "platform" || perMinute != 600 ||
		!slices.Equal(scopes, []client.Scope{client.ScopeCheck, client.ScopeAdmin}) {
		t.Errorf("parseCreateClient() = %q, %v, %d, %v", name, scopes, perMinute, err)
	}
	for _, args := range [][]string{
		{"platform"},
		{"--scopes", "check"},
		{"platform", "--scopes", "check", "extra"},
	} {
		if _, _, _, err := parseCreateClient(args); err == nil {
			t.Errorf("parseCreateClient(%q) error = nil, want an error", args)
		}
	}
}
