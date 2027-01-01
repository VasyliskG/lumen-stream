package monitor

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandlerShowsWhatWasCounted(t *testing.T) {
	Request("GET /v1/checks/{checkId}", 200, 20*time.Millisecond)
	Analysis("toxicity", time.Now(), nil)
	Analysis("toxicity", time.Now(), errors.New("late"))
	ModelMemory("toxicity", 0)

	answer := httptest.NewRecorder()
	Handler().ServeHTTP(answer, httptest.NewRequest("GET", "/metrics", nil))
	for _, want := range []string{
		`moderation_http_requests_total{route="GET /v1/checks/{checkId}",status="200"} 1`,
		`moderation_http_request_duration_seconds_count{route="GET /v1/checks/{checkId}"} 1`,
		`moderation_analysis_seconds_count{analyzer="toxicity",result="done"} 1`,
		`moderation_analysis_seconds_count{analyzer="toxicity",result="failed"} 1`,
		`moderation_model_memory_bytes{analyzer="toxicity"} `,
		`process_resident_memory_bytes `,
	} {
		if !strings.Contains(answer.Body.String(), want) {
			t.Errorf("no %s", want)
		}
	}
	if Memory() == 0 {
		t.Error("the memory of the process is unknown")
	}
}

func TestServeEnds(_ *testing.T) {
	log := slog.New(slog.DiscardHandler)
	Serve(context.Background(), "", log)
	Serve(context.Background(), "wrong address", log)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	Serve(ctx, "127.0.0.1:0", log)
}
