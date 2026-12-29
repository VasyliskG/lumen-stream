package httpapi

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

const (
	sessionCookie = "session"
	// deviceCookie stays after a sign-out, so that a sign-in from the same browser
	// does not look like a new device.
	deviceCookie = "device"
	deviceTTL    = 365 * 24 * time.Hour
)

// Sign-in is limited per address and per address with email. There is no limit
// per email alone, because it would let anyone lock another person out. These limits
// protect passwords, so they work without Redis too.
var (
	registerLimit   = ratelimit.Rule{Name: "register-ip", Max: 10, Window: time.Hour, Strict: true}
	loginIPLimit    = ratelimit.Rule{Name: "login-ip", Max: 60, Window: 15 * time.Minute, Strict: true}
	loginEmailLimit = ratelimit.Rule{Name: "login-email", Max: 10, Window: 15 * time.Minute, Strict: true}
)

type userBody struct {
	ID          uuid.UUID       `json:"id"`
	Email       string          `json:"email"`
	DisplayName string          `json:"displayName"`
	Roles       []identity.Role `json:"roles"`
	ChannelID   *uuid.UUID      `json:"channelId"`
	// MustConfirmEmail is false when the platform sends no letters.
	MustConfirmEmail bool `json:"mustConfirmEmail"`
}

func (s *server) newUserBody(u identity.User) userBody {
	return userBody{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Roles: u.Roles, ChannelID: u.ChannelID,
		MustConfirmEmail: s.Identity.MustConfirmEmail(u),
	}
}

func (s *server) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
	}
	if !readJSON(w, r, &in) || !s.allow(w, r, registerLimit, s.clientIP(r)) {
		return
	}
	key := deviceKey(r)
	user, session, err := s.Identity.Register(r.Context(), identity.Registration{
		Email: in.Email, Password: in.Password, DisplayName: in.DisplayName,
		Device: identity.Browser(key, r.UserAgent()),
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSessionCookie(w, session)
	s.setDeviceCookie(w, key)
	writeJSON(w, http.StatusCreated, s.newUserBody(user))
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	key := deviceKey(r)
	user, session, ok := s.signIn(w, r, identity.Credentials{
		Email: in.Email, Password: in.Password, Device: identity.Browser(key, r.UserAgent()),
	})
	if !ok {
		return
	}
	s.setSessionCookie(w, session)
	s.setDeviceCookie(w, key)
	writeJSON(w, http.StatusOK, s.newUserBody(user))
}

type tokenBody struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	User      userBody  `json:"user"`
}

// createToken signs in an application that keeps the key of the session itself.
func (s *server) createToken(w http.ResponseWriter, r *http.Request) {
	if fromBrowser(r) {
		writeError(w, http.StatusForbidden, "browsers sign in with a cookie")
		return
	}
	var in struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		DeviceName string `json:"deviceName"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	device, err := identity.Application(in.DeviceName)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	user, session, ok := s.signIn(w, r, identity.Credentials{Email: in.Email, Password: in.Password, Device: device})
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, tokenBody{Token: session.Token, ExpiresAt: session.ExpiresAt, User: s.newUserBody(user)})
}

// fromBrowser reports whether a page has sent the request. A browser adds Origin to
// every POST, and Sec-Fetch-Site over HTTPS, and no script can remove them. So a
// script on a page cannot get a key that it would be able to read.
func fromBrowser(r *http.Request) bool {
	return r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != ""
}

// signIn opens a session under the limits that all ways to sign in share. When it
// returns false, the error response is already written.
func (s *server) signIn(w http.ResponseWriter, r *http.Request, in identity.Credentials) (identity.User, identity.Session, bool) {
	ip := s.clientIP(r)
	emailKey := ip + " " + strings.ToLower(strings.TrimSpace(in.Email))
	if !s.allow(w, r, loginIPLimit, ip) || !s.allow(w, r, loginEmailLimit, emailKey) {
		return identity.User{}, identity.Session{}, false
	}
	user, session, err := s.Identity.Login(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return identity.User{}, identity.Session{}, false
	}
	if err := s.Limiter.Reset(r.Context(), loginEmailLimit, emailKey); err != nil {
		s.Logger.Warn("rate limiter is unavailable", "error", err)
	}
	return user, session, true
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	key, inCookie := sessionKey(r)
	if err := s.Identity.Logout(r.Context(), key); err != nil {
		s.fail(w, r, err)
		return
	}
	if inCookie {
		http.SetCookie(w, s.cookie(sessionCookie, "", -1))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) getMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.newUserBody(currentUser(r.Context())))
}

func (s *server) setMyCategories(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CategoryIDs *[]int16 `json:"categoryIds"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.CategoryIDs == nil {
		s.fail(w, r, validation.Field("categoryIds", "is required"))
		return
	}
	if err := s.Identity.SetFavouriteCategories(r.Context(), currentUser(r.Context()).ID, *in.CategoryIDs); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type categoryBody struct {
	ID     int16   `json:"id"`
	Slug   string  `json:"slug"`
	Name   string  `json:"name"`
	NameEn *string `json:"nameEn"`
}

func (s *server) listCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := s.Catalog.Categories(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]categoryBody, 0, len(categories))
	for _, c := range categories {
		body = append(body, categoryBody(c))
	}
	writeJSON(w, http.StatusOK, body)
}

type userKey struct{}

// currentUser returns the user stored by signedIn, or a zero user for a guest.
func currentUser(ctx context.Context) identity.User {
	user, _ := ctx.Value(userKey{}).(identity.User)
	return user
}

// sessionKey returns the key of the session, or an empty string. The Authorization
// header decides even when it is wrong: with a fallback to the cookie, a request
// could act for another user than its sender expects.
func sessionKey(r *http.Request) (key string, inCookie bool) {
	if header := r.Header.Values("Authorization"); len(header) > 0 {
		scheme, key, _ := strings.Cut(header[0], " ")
		if !strings.EqualFold(scheme, "Bearer") {
			return "", false
		}
		return key, false
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return "", false
	}
	return cookie.Value, true
}

// authenticate returns the user of the request, or ErrNoSession.
func (s *server) authenticate(r *http.Request) (identity.User, error) {
	key, _ := sessionKey(r)
	if key == "" {
		return identity.User{}, identity.ErrNoSession
	}
	return s.Identity.Authenticate(r.Context(), key)
}

// signedIn lets only requests with an active session through.
func (s *server) signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := s.authenticate(r)
		if err != nil {
			if _, inCookie := sessionKey(r); inCookie && errors.Is(err, identity.ErrNoSession) {
				http.SetCookie(w, s.cookie(sessionCookie, "", -1))
			}
			s.fail(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	}
}

// maybeSignedIn adds the user to the request if there is an active session.
func (s *server) maybeSignedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := s.authenticate(r)
		switch {
		case errors.Is(err, identity.ErrNoSession):
			next(w, r)
		case err != nil:
			s.fail(w, r, err)
		default:
			next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
		}
	}
}

// withRole lets only users with one of the roles through.
func (s *server) withRole(next http.HandlerFunc, roles ...identity.Role) http.HandlerFunc {
	return s.signedIn(func(w http.ResponseWriter, r *http.Request) {
		if !currentUser(r.Context()).HasRole(roles...) {
			writeError(w, http.StatusForbidden, "not enough permissions")
			return
		}
		next(w, r)
	})
}

func (s *server) setSessionCookie(w http.ResponseWriter, session identity.Session) {
	http.SetCookie(w, s.cookie(sessionCookie, session.Token, int(identity.SessionTTL.Seconds())))
}

// deviceKey returns the key of this browser, or a new one.
func deviceKey(r *http.Request) string {
	if cookie, err := r.Cookie(deviceCookie); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	return rand.Text()
}

func (s *server) setDeviceCookie(w http.ResponseWriter, key string) {
	http.SetCookie(w, s.cookie(deviceCookie, key, int(deviceTTL.Seconds())))
}

func (s *server) cookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure is off only for local HTTP development
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}

// allow counts the request and answers 429 when the limit is exceeded. If Redis
// is down, only strict rules can refuse a request: the site matters more than the
// other limits.
func (s *server) allow(w http.ResponseWriter, r *http.Request, rule ratelimit.Rule, key string) bool {
	wait, err := s.Limiter.Hit(r.Context(), rule, key)
	if err != nil {
		s.Logger.Warn("rate limiter is unavailable", "error", err)
	}
	if wait == 0 {
		return true
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	writeError(w, http.StatusTooManyRequests, "too many attempts, try again later")
	return false
}

// clientIP returns the address of the client for the limits. Each trusted proxy
// appends one entry to X-Forwarded-For; entries further left can be forged.
func (s *server) clientIP(r *http.Request) string {
	if s.TrustedProxies > 0 {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if i := len(hops) - s.TrustedProxies; i >= 0 {
			if ip, err := netip.ParseAddr(strings.TrimSpace(hops[i])); err == nil {
				return network(ip)
			}
		}
	}
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return network(addr.Addr())
}

// network returns an IPv4 address as it is and only the first half of an IPv6
// one: a home gets the whole second half, so it could take a new address for
// every request.
func network(ip netip.Addr) string {
	ip = ip.Unmap().WithZone("")
	if ip.Is4() {
		return ip.String()
	}
	prefix, _ := ip.Prefix(64) // fails only for a wrong length
	return prefix.String()
}
