package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func startServer(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)

	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return ":" + port
}

func TestHealthcheckHealthy(t *testing.T) {
	if err := healthcheck(startServer(t, http.StatusOK)); err != nil {
		t.Fatalf("healthcheck() error = %v, want nil", err)
	}
}

func TestHealthcheckUnhealthy(t *testing.T) {
	if err := healthcheck(startServer(t, http.StatusServiceUnavailable)); err == nil {
		t.Fatal("healthcheck() error = nil, want an error for 503")
	}
}

func TestHealthcheckBadAddress(t *testing.T) {
	if err := healthcheck("not-an-address"); err == nil {
		t.Fatal("healthcheck() error = nil, want an error for a bad address")
	}
}
