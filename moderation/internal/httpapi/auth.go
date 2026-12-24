package httpapi

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
)

type callerKey struct{}

// currentCaller returns the client stored by withScope.
func currentCaller(ctx context.Context) client.Caller {
	caller, _ := ctx.Value(callerKey{}).(client.Caller)
	return caller
}

// withScope lets only requests with a working key that has the scope through.
// Requests without the scope count towards the limit too.
func (s *server) withScope(scope client.Scope, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, err := s.authenticate(r)
		if err != nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			s.fail(w, r, err)
			return
		}
		if !s.allow(w, r, caller) {
			return
		}
		if !caller.Can(scope) {
			writeError(w, http.StatusForbidden, "the API key has no "+string(scope)+" scope")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, caller)))
	}
}

func (s *server) authenticate(r *http.Request) (client.Caller, error) {
	scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || key == "" {
		return client.Caller{}, client.ErrInvalidKey
	}
	return s.Clients.Authenticate(r.Context(), key)
}

// allow counts the request and answers 429 when the client is over its limit. If
// Redis is down, requests pass: moderation matters more than the limit.
func (s *server) allow(w http.ResponseWriter, r *http.Request, caller client.Caller) bool {
	wait, err := s.Limiter.Hit(r.Context(), caller.ClientID, caller.RequestsPerMinute)
	if err != nil {
		s.Logger.Warn("rate limiter is unavailable", "error", err)
		return true
	}
	if wait == 0 {
		return true
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	writeError(w, http.StatusTooManyRequests, "too many requests, try again later")
	return false
}
