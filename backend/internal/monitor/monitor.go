// Package monitor counts what the servers do and shows the numbers to the monitoring
// system, see docs/monitoring.md.
package monitor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/VictoriaMetrics/metrics"
	"github.com/google/uuid"
)

const collectTimeout = 5 * time.Second

// Collector writes numbers that are read at the moment of the request.
type Collector func(ctx context.Context, w io.Writer) error

// Handler answers with all numbers of the process. A failed collector takes away only its
// own ones.
func Handler(logger *slog.Logger, collectors ...Collector) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), collectTimeout)
		defer cancel()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		metrics.WritePrometheus(w, true)
		for _, collect := range collectors {
			if err := collect(ctx, w); err != nil {
				logger.WarnContext(ctx, "collect metrics", "error", err)
			}
		}
	})
	return mux
}

// Serve shows the numbers on an own address until the context is cancelled. Without an
// address it does nothing. A failure never stops the server itself: the site matters
// more than its numbers.
func Serve(ctx context.Context, addr string, logger *slog.Logger, collectors ...Collector) {
	if addr == "" {
		return
	}
	srv := &http.Server{Addr: addr, Handler: Handler(logger, collectors...), ReadHeaderTimeout: collectTimeout}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		logger.ErrorContext(ctx, "metrics are not available", "addr", addr, "error", err)
	}
}

// Request counts one answer of the API. The route is a pattern such as
// "GET /api/v1/videos/{videoId}", so the number of series does not grow with the content.
func Request(route string, status int, took time.Duration, isStream bool) {
	metrics.GetOrCreateCounter(fmt.Sprintf(`lumen_http_requests_total{route=%q,status="%d"}`, route, status)).Inc()
	// A stream lasts as long as the page is open, and that is not a slow answer.
	if !isStream {
		metrics.GetOrCreateHistogram(fmt.Sprintf(`lumen_http_request_duration_seconds{route=%q}`, route)).Update(took.Seconds())
	}
}

// Results of a handled event.
const (
	EventDone     = "done"
	EventRepeated = "repeated"
	EventDead     = "dead"
)

// Event counts one delivery of an event to a group of consumers.
func Event(stream, group, result string) {
	metrics.GetOrCreateCounter(fmt.Sprintf(`lumen_events_total{stream=%q,group=%q,result=%q}`, stream, group, result)).Inc()
}

// Conversion is a video that this process converts now.
type Conversion struct {
	video   uuid.UUID
	started time.Time
	gauge   string // the name of the gauge of the current stage
}

// running guards the gauges of all conversions.
var running sync.Mutex

// StartConversion shows the video with its stage and time until Done is called.
func StartConversion(video uuid.UUID) *Conversion {
	return &Conversion{video: video, started: time.Now()}
}

// Stage names what happens with the video from now on.
func (c *Conversion) Stage(name string) {
	c.replace(fmt.Sprintf(`lumen_conversion_running_seconds{video="%s",stage=%q}`, c.video, name))
}

// Done takes the video away.
func (c *Conversion) Done() {
	c.replace("")
}

func (c *Conversion) replace(gauge string) {
	running.Lock()
	defer running.Unlock()
	if c.gauge != "" {
		metrics.UnregisterMetric(c.gauge)
	}
	if c.gauge = gauge; gauge != "" {
		metrics.GetOrCreateGauge(gauge, func() float64 { return time.Since(c.started).Seconds() })
	}
}
