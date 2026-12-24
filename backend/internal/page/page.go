// Package page implements cursors for lists sorted by time, newest first.
package page

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrCursor means that the cursor was not produced by this package.
var ErrCursor = errors.New("cursor is not valid")

// Position points to the last item of a page.
type Position struct {
	Time time.Time
	ID   uuid.UUID
}

// Cursor returns the opaque form of the position.
func (p Position) Cursor() string {
	raw := strconv.FormatInt(p.Time.UnixMicro(), 10) + "." + p.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// Parse reads a cursor. An empty cursor means the first page.
func Parse(cursor string) (*Position, error) {
	if cursor == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, ErrCursor
	}
	micros, id, ok := strings.Cut(string(raw), ".")
	if !ok {
		return nil, ErrCursor
	}
	n, err := strconv.ParseInt(micros, 10, 64)
	if err != nil {
		return nil, ErrCursor
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, ErrCursor
	}
	return &Position{Time: time.UnixMicro(n), ID: parsed}, nil
}

// Cut returns at most limit items and the position of the next page, if there
// is one. The query must ask for limit+1 rows.
func Cut[T any](items []T, limit int32, position func(T) Position) ([]T, *Position) {
	if len(items) <= int(limit) {
		return items, nil
	}
	items = items[:limit]
	next := position(items[len(items)-1])
	return items, &next
}
