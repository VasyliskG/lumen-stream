package logs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"send to olena.k+1@mail.example.com: refused":                                        "send to [email]: refused",
		`Get "http://s3:8333/media/videos/1/a.ts?X-Amz-Signature=abc&edge-signature=d": EOF`: `Get "http://s3:8333/media/videos/1/a.ts?...": EOF`,
		"postgres://lumen:secret@postgres:5432/lumen?sslmode=disable":                        "postgres://postgres:5432/lumen?...",
		"Authorization: Bearer lm_AbC-12.x":                                                  "Authorization: Bearer [key]",
		"from 203.0.113.77:5050":                                                             "from 203.0.113.0:5050",
		"from [2001:db8:1:2::77]:443":                                                        "from [2001:db8:1::]:443",
		"dial tcp 10.43.0.5:5432: connection refused":                                        "dial tcp 10.43.0.5:5432: connection refused",
		"at 12:30:45 on 2027-01-31, version 1.2.3":                                           "at 12:30:45 on 2027-01-31, version 1.2.3",
		"what happened? nobody knows":                                                        "what happened? nobody knows",
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHandler(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(NewHandler(slog.NewJSONHandler(&out, nil))).With("user", "a@example.com")
	id := strings.Repeat("ab", 16)
	ctx := WithRequest(context.Background(), id)
	log.ErrorContext(ctx, "letter to b@example.com", "error", errors.New("c@example.com is unknown"),
		"try", 3, slog.Group("in", "to", "d@example.com"))

	if strings.Contains(out.String(), "example.com") {
		t.Errorf("the line has an email: %s", &out)
	}
	var line struct {
		Request string
		Error   string
		Try     int
	}
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line.Request != id || line.Error != "[email] is unknown" || line.Try != 3 {
		t.Errorf("line = %s", &out)
	}
}

func TestWithRequestReplacesForeignNumbers(t *testing.T) {
	for _, id := range []string{"", "short", strings.Repeat("A", 32), strings.Repeat("a", 31) + "\n"} {
		got := Request(WithRequest(context.Background(), id))
		if got == id || !requestPattern.MatchString(got) {
			t.Errorf("WithRequest(%q) gives %q", id, got)
		}
	}
	if got := Request(context.Background()); got != "" {
		t.Errorf("Request without a number = %q", got)
	}
}
