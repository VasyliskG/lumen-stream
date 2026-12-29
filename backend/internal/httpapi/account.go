package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
)

// These limits protect the mailbox of a person from a flood and passwords from
// guessing, so they work without Redis too. The limit for an email counts unknown
// ones in the same way. Whoever uses it up for another person stops nothing: the link
// from the last letter still works.
var (
	resetIPLimit    = ratelimit.Rule{Name: "reset-ip", Max: 20, Window: time.Hour, Strict: true}
	resetEmailLimit = ratelimit.Rule{Name: "reset-email", Max: 3, Window: time.Hour, Strict: true}
	confirmLimit    = ratelimit.Rule{Name: "confirm-email", Max: 5, Window: time.Hour, Strict: true}
	linkLimit       = ratelimit.Rule{Name: "link-ip", Max: 30, Window: 15 * time.Minute, Strict: true}
	passwordLimit   = ratelimit.Rule{Name: "change-password", Max: 10, Window: 15 * time.Minute, Strict: true}
)

func (s *server) getAuthSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		CanResetPassword bool `json:"canResetPassword"`
	}{s.Identity.HasMail()})
}

// confirmed lets only users with a confirmed email through. It stands inside signedIn.
func (s *server) confirmed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Identity.MustConfirmEmail(currentUser(r.Context())) {
			s.fail(w, r, identity.ErrEmailNotConfirmed)
			return
		}
		next(w, r)
	}
}

func (s *server) sendConfirmation(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r.Context())
	if !s.allow(w, r, confirmLimit, user.ID.String()) {
		return
	}
	if err := s.Identity.SendConfirmation(r.Context(), user); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *server) confirmEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if !readJSON(w, r, &in) || !s.allow(w, r, linkLimit, s.clientIP(r)) {
		return
	}
	if err := s.Identity.ConfirmEmail(r.Context(), in.Key); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if !readJSON(w, r, &in) || !s.allow(w, r, resetIPLimit, s.clientIP(r)) ||
		!s.allow(w, r, resetEmailLimit, strings.ToLower(strings.TrimSpace(in.Email))) {
		return
	}
	if err := s.Identity.RequestPasswordReset(r.Context(), in.Email); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key      string `json:"key"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) || !s.allow(w, r, linkLimit, s.clientIP(r)) {
		return
	}
	key := deviceKey(r)
	if err := s.Identity.ResetPassword(r.Context(), in.Key, in.Password, identity.Browser(key, "")); err != nil {
		s.fail(w, r, err)
		return
	}
	s.setDeviceCookie(w, key)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	user := currentUser(r.Context())
	if !readJSON(w, r, &in) || !s.allow(w, r, passwordLimit, user.ID.String()) {
		return
	}
	token, inCookie := sessionKey(r)
	key := deviceKey(r)
	err := s.Identity.ChangePassword(r.Context(), user, token, in.CurrentPassword, in.NewPassword, identity.Browser(key, ""))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if inCookie {
		s.setDeviceCookie(w, key)
	}
	w.WriteHeader(http.StatusNoContent)
}

type sessionBody struct {
	ID           uuid.UUID `json:"id"`
	DeviceName   *string   `json:"deviceName"`
	CreatedAt    time.Time `json:"createdAt"`
	LastActiveAt time.Time `json:"lastActiveAt"`
	IsCurrent    bool      `json:"isCurrent"`
}

func (s *server) listSessions(w http.ResponseWriter, r *http.Request) {
	key, _ := sessionKey(r)
	sessions, err := s.Identity.ListSessions(r.Context(), currentUser(r.Context()).ID, key)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]sessionBody, 0, len(sessions))
	for _, session := range sessions {
		body = append(body, sessionBody(session))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) endSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "sessionId")
	if !ok {
		return
	}
	if err := s.Identity.EndSession(r.Context(), currentUser(r.Context()).ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) endOtherSessions(w http.ResponseWriter, r *http.Request) {
	key, _ := sessionKey(r)
	if err := s.Identity.EndOtherSessions(r.Context(), currentUser(r.Context()).ID, key); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
