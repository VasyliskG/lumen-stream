// Package httpapi wires the HTTP routes and middleware of the moderation service.
package httpapi

import (
	"cmp"
	"log/slog"
	"net/http"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/check"
	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
	"github.com/VasyliskG/lumen-stream/moderation/internal/logs"
	"github.com/VasyliskG/lumen-stream/moderation/internal/monitor"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/ratelimit"
)

// Deps are the services the HTTP layer needs.
type Deps struct {
	Logger  *slog.Logger
	Clients *client.Service
	Policy  *policy.Service
	Checks  *check.Service
	Limiter *ratelimit.Limiter
}

type server struct {
	Deps
}

// NewRouter returns the root handler with all routes and middleware attached.
func NewRouter(deps Deps) http.Handler {
	s := &server{Deps: deps}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("POST /v1/checks", s.withScope(client.ScopeCheck, s.createCheck))
	mux.HandleFunc("GET /v1/checks", s.withScope(client.ScopeReview, s.listChecks))
	mux.HandleFunc("GET /v1/checks/{checkId}", s.withScope(client.ScopeCheck, s.getCheck))
	mux.HandleFunc("PUT /v1/checks/{checkId}/decision", s.withScope(client.ScopeReview, s.setDecision))

	mux.HandleFunc("GET /v1/thresholds", s.withScope(client.ScopeConfigure, s.listThresholds))
	mux.HandleFunc("PUT /v1/thresholds", s.withScope(client.ScopeConfigure, s.setThresholds))
	mux.HandleFunc("GET /v1/rules", s.withScope(client.ScopeConfigure, s.listRules))
	mux.HandleFunc("POST /v1/rules", s.withScope(client.ScopeConfigure, s.createRule))
	mux.HandleFunc("PUT /v1/rules/{ruleId}", s.withScope(client.ScopeConfigure, s.updateRule))
	mux.HandleFunc("DELETE /v1/rules/{ruleId}", s.withScope(client.ScopeConfigure, s.deleteRule))

	mux.HandleFunc("GET /v1/clients", s.withScope(client.ScopeAdmin, s.listClients))
	mux.HandleFunc("POST /v1/clients", s.withScope(client.ScopeAdmin, s.createClient))
	mux.HandleFunc("PUT /v1/clients/{clientId}", s.withScope(client.ScopeAdmin, s.updateClient))
	mux.HandleFunc("GET /v1/clients/{clientId}/keys", s.withScope(client.ScopeAdmin, s.listKeys))
	mux.HandleFunc("POST /v1/clients/{clientId}/keys", s.withScope(client.ScopeAdmin, s.createKey))
	mux.HandleFunc("DELETE /v1/clients/{clientId}/keys/{keyId}", s.withScope(client.ScopeAdmin, s.revokeKey))

	return logRequests(s.Logger, recoverer(s.Logger, mux))
}

// statusRecorder captures the status code written by the wrapped handler.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the original writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// logRequests writes no headers and no query string, because a client can put
// its key there.
//
// It also gives every request its number, the one of the client if there is one, and
// counts the answers.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		r = r.WithContext(logs.WithRequest(r.Context(), r.Header.Get(logs.Header)))
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		took := time.Since(start)
		// The mux has written the pattern into the request. Without one nothing was found.
		monitor.Request(cmp.Or(r.Pattern, "other"), rec.status, took)
		logger.InfoContext(r.Context(), "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", took,
		)
	})
}

func recoverer(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				logger.ErrorContext(r.Context(), "panic while serving request", "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
