// Package monitor counts what the service does and shows the numbers to the monitoring
// system, see docs/monitoring.md.
package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/VictoriaMetrics/metrics"
)

const headerTimeout = 5 * time.Second

// Handler answers with all numbers of the process.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		metrics.WritePrometheus(w, true)
	})
	return mux
}

// Serve shows the numbers on an own address until the context is cancelled. Without an
// address it does nothing. A failure never stops the service itself.
func Serve(ctx context.Context, addr string, logger *slog.Logger) {
	if addr == "" {
		return
	}
	srv := &http.Server{Addr: addr, Handler: Handler(), ReadHeaderTimeout: headerTimeout}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		logger.ErrorContext(ctx, "metrics are not available", "addr", addr, "error", err)
	}
}

// Request counts one answer. The route is a pattern such as "GET /v1/checks/{checkId}".
func Request(route string, status int, took time.Duration) {
	metrics.GetOrCreateCounter(fmt.Sprintf(`moderation_http_requests_total{route=%q,status="%d"}`, route, status)).Inc()
	metrics.GetOrCreateHistogram(fmt.Sprintf(`moderation_http_request_duration_seconds{route=%q}`, route)).Update(took.Seconds())
}

// Analysis counts the time of one item in a model, without the time in the queue for it.
func Analysis(analyzer string, started time.Time, err error) {
	result := "done"
	if err != nil {
		result = "failed"
	}
	metrics.GetOrCreateHistogram(fmt.Sprintf(`moderation_analysis_seconds{analyzer=%q,result=%q}`, analyzer, result)).
		UpdateDuration(started)
}

// ModelMemory shows how much the process has grown while a model was loaded. Models keep
// their memory outside of Go, so nothing else can tell it.
func ModelMemory(analyzer string, before int64) {
	grown := float64(max(Memory()-before, 0))
	metrics.GetOrCreateGauge(fmt.Sprintf(`moderation_model_memory_bytes{analyzer=%q}`, analyzer), nil).Set(grown)
}

// Memory returns the bytes that the process takes now, 0 when the system does not say.
func Memory() int64 {
	content, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(content))
	if len(fields) < 2 {
		return 0
	}
	pages, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return pages * int64(os.Getpagesize())
}
