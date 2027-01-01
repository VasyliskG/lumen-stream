// Package logs keeps the log safe and connected: every line has the number of the
// request that caused it, and no line has an email, a key or a signed link.
package logs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/netip"
	"regexp"
)

// Header carries the number of a request between the servers.
const Header = "X-Request-Id"

type requestKey struct{}

var requestPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// WithRequest puts the number of a request into the context. A number in another form
// is replaced by a new one: it may come from a viewer and would get into the log.
func WithRequest(ctx context.Context, id string) context.Context {
	if !requestPattern.MatchString(id) {
		var random [16]byte
		_, _ = rand.Read(random[:]) // it never fails
		id = hex.EncodeToString(random[:])
	}
	return context.WithValue(ctx, requestKey{}, id)
}

// Request returns the number of the request, empty when nothing has set it.
func Request(ctx context.Context) string {
	id, _ := ctx.Value(requestKey{}).(string)
	return id
}

// NewHandler adds the number of the request from the context to every line and hides
// private values before next writes it.
func NewHandler(next slog.Handler) slog.Handler {
	return handler{next}
}

type handler struct{ next slog.Handler }

func (h handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, Clean(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(cleanAttr(a))
		return true
	})
	if id := Request(ctx); id != "" {
		clean.AddAttrs(slog.String("request", id))
	}
	return h.next.Handle(ctx, clean)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		clean[i] = cleanAttr(a)
	}
	return handler{h.next.WithAttrs(clean)}
}

func (h handler) WithGroup(name string) slog.Handler {
	return handler{h.next.WithGroup(name)}
}

func cleanAttr(a slog.Attr) slog.Attr {
	value := a.Value.Resolve()
	switch value.Kind() {
	case slog.KindString:
		return slog.String(a.Key, Clean(value.String()))
	case slog.KindGroup:
		group := value.Group()
		clean := make([]slog.Attr, len(group))
		for i, inner := range group {
			clean[i] = cleanAttr(inner)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(clean...)}
	case slog.KindAny:
		if err, ok := value.Any().(error); ok {
			return slog.String(a.Key, Clean(err.Error()))
		}
	}
	return slog.Attr{Key: a.Key, Value: value}
}

var (
	// The parameters of a link: signatures, keys and what people search for.
	query    = regexp.MustCompile(`([/\w])\?[^\s"'<>]+`)
	userInfo = regexp.MustCompile(`(://)[^/\s"'@]+@`)
	email    = regexp.MustCompile(`[\w.+%-]+@[\w-]+(\.[\w-]+)+`)
	bearer   = regexp.MustCompile(`(?i)\b(bearer|basic) [\w.~+/=-]+`)
	address  = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b|\b[0-9a-fA-F]{1,4}:[0-9a-fA-F]{0,4}:[0-9a-fA-F:]+\b`)
)

// Clean hides emails, keys and the parameters of links in a text and shortens the public
// addresses in it. Addresses of the own network stay: they tell which server failed.
func Clean(text string) string {
	text = userInfo.ReplaceAllString(text, "$1")
	text = query.ReplaceAllString(text, "$1?...")
	text = email.ReplaceAllString(text, "[email]")
	text = bearer.ReplaceAllString(text, "$1 [key]")
	return address.ReplaceAllStringFunc(text, shorten)
}

func shorten(text string) string {
	ip, err := netip.ParseAddr(text)
	if err != nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() {
		return text
	}
	bits := 24
	if ip.Is6() {
		bits = 48
	}
	prefix, err := ip.Prefix(bits)
	if err != nil {
		return text
	}
	return prefix.Addr().String()
}
