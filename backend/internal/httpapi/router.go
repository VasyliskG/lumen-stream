// Package httpapi wires the HTTP routes and middleware of the API server.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
)

// BuildInfo describes the running binary; it is filled in at build time.
type BuildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// Deps are the services and settings the HTTP layer needs.
type Deps struct {
	Logger   *slog.Logger
	Info     BuildInfo
	Identity *identity.Service
	Catalog  *catalog.Service
	Limiter  *ratelimit.Limiter
	// SecureCookies restricts cookies to HTTPS.
	SecureCookies bool
	// TrustedProxies is the number of reverse proxies in front of the server.
	TrustedProxies int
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
	mux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			Name string `json:"name"`
			BuildInfo
		}{Name: "lumen-stream", BuildInfo: s.Info})
	})

	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", s.signedIn(s.logout))
	mux.HandleFunc("GET /api/v1/me", s.signedIn(s.getMe))
	mux.HandleFunc("PUT /api/v1/me/categories", s.signedIn(s.setMyCategories))
	mux.HandleFunc("GET /api/v1/categories", s.listCategories)
	mux.HandleFunc("GET /api/v1/admin/users", s.withRole(s.listUsers, identity.RoleAdmin))
	mux.HandleFunc("PATCH /api/v1/admin/users/{userId}", s.withRole(s.updateUser, identity.RoleAdmin))

	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "cross-origin request rejected")
	}))
	return recoverer(s.Logger, logRequests(s.Logger, csrf.Handler(mux)))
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

func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start),
		)
	})
}

func recoverer(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				logger.Error("panic while serving request", "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
