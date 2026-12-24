package moderation

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestSettingsLogTheReason(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		log    string
	}{
		{403, `{"error":"the API key has no configure scope"}`, "MODERATION_API_KEY needs the scope configure"},
		{401, `{"error":"invalid key"}`, "invalid key"},
		{503, `<html>`, "answered 503"},
	} {
		client := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		})
		var log bytes.Buffer
		settings := NewSettings(nil, client, slog.New(slog.NewTextHandler(&log, nil)))
		if _, err := settings.Rules(t.Context()); !errors.Is(err, ErrUnavailable) || err.Error() != ErrUnavailable.Error() {
			t.Errorf("%d: error = %v, want no details", tc.status, err)
		}
		if !strings.Contains(log.String(), tc.log) {
			t.Errorf("%d: log = %q, want %q", tc.status, log.String(), tc.log)
		}
	}
}
