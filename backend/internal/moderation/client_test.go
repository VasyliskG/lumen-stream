package moderation

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const allowed = `{"id":"0b8f6a3e-52f7-4c43-9f5c-0f8f6f3a1c11","reference":null,"verdict":"allow","findings":[],"decision":null,"createdAt":"2026-01-01T00:00:00Z"}`

func serve(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := NewClient(server.URL+"/", "secret")
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestClientFollowsTheContract(t *testing.T) {
	client := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/checks" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		for name, want := range map[string]string{
			"Authorization": "Bearer secret", "Idempotency-Key": "video:1:2", "Content-Type": "application/json",
		} {
			if got := r.Header.Get(name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
		body, _ := io.ReadAll(r.Body)
		want := `{"items":[{"kind":"text","label":"title","text":"Відео"},{"kind":"image","label":"frame","data":"AQI="}],"reference":"video:1"}`
		if string(body) != want {
			t.Errorf("body = %s, want %s", body, want)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, allowed)
	})
	check, err := client.Check(context.Background(), "video:1:2", "video:1", []Item{Text("title", "Відео"), Image("frame", []byte{1, 2})})
	if err != nil || check.Verdict != VerdictAllow {
		t.Errorf("check = %+v, %v", check, err)
	}
}

func TestClientErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		content bool // the content is to blame, so there is no use in repeating
	}{
		{"bad request", 400, `{"error":"invalid"}`, true},
		{"too large", 413, `{"error":"too large"}`, true},
		{"wrong key", 401, `{"error":"unauthorized"}`, false},
		{"no scope", 403, `{"error":"forbidden"}`, false},
		{"wrong address", 404, `<html>`, false},
		{"rate limit", 429, `{"error":"slow down"}`, false},
		{"server error", 500, `{"error":"internal"}`, false},
		{"gateway error", 502, `<html>`, false},
		{"not JSON", 200, `<html>`, false},
		{"no check", 200, `{}`, false},
		{"unknown verdict", 200, strings.Replace(allowed, `"allow"`, `"maybe"`, 1), false},
		{"unknown decision", 200, strings.Replace(allowed, `"decision":null`, `"decision":{"outcome":"review"}`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			_, err := client.Check(context.Background(), "k", "r", []Item{Text("title", "a")})
			if err == nil || errors.Is(err, ErrContent) != tc.content {
				t.Errorf("error = %v, want ErrContent: %t", err, tc.content)
			}
		})
	}
}

func TestClientTimeout(t *testing.T) {
	release := make(chan struct{})
	client := serve(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)
	client.http.Timeout = 50 * time.Millisecond
	if _, err := client.Check(context.Background(), "k", "r", []Item{Text("title", "a")}); err == nil || errors.Is(err, ErrContent) {
		t.Errorf("error = %v, want one that allows to repeat", err)
	}
}

func TestClientChecksTheLimitsFirst(t *testing.T) {
	calls := 0
	client := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = io.WriteString(w, allowed)
	})
	many := make([]Item, maxItems+1)
	for i := range many {
		many[i] = Text("title", "a")
	}
	for name, items := range map[string][]Item{
		"no items":       nil,
		"too many items": many,
		"long text":      {Text("title", strings.Repeat("ї", maxTextChars+1))},
		"large image":    {Image("frame", make([]byte, maxImageSize+1))},
	} {
		if _, err := client.Check(context.Background(), "k", "r", items); !errors.Is(err, ErrContent) {
			t.Errorf("%s: error = %v, want ErrContent", name, err)
		}
	}
	if calls != 0 {
		t.Errorf("calls = %d, want 0", calls)
	}
	largest := append(many[:maxItems-2:maxItems-2],
		Text("title", strings.Repeat("ї", maxTextChars)), Image("frame", make([]byte, maxImageSize)))
	if _, err := client.Check(context.Background(), "k", "r", largest); err != nil {
		t.Errorf("the largest allowed request: %v", err)
	}
}

func TestNewClientRejectsBadAddress(t *testing.T) {
	for _, address := range []string{"moderation:8081", "ftp://moderation", "http://", "http://a b"} {
		if _, err := NewClient(address, "k"); err == nil {
			t.Errorf("%q is accepted", address)
		}
	}
}
