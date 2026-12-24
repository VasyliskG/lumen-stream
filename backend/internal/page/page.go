// Package page implements cursors for lists sorted by an optional score and by
// time, highest and newest first.
package page

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrCursor means that the cursor was not produced by this package.
var ErrCursor = errors.New("cursor is not valid")

// Position points to the last item of a page.
type Position struct {
	Score int64 // 0 in lists that are sorted only by time
	Time  time.Time
	ID    uuid.UUID
}

// Cursor returns the opaque form of the position.
func (p Position) Cursor() string {
	raw := fmt.Sprintf("%d.%d.%s", p.Score, p.Time.UnixMicro(), p.ID)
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
	parts := strings.Split(string(raw), ".")
	if len(parts) != 3 {
		return nil, ErrCursor
	}
	score, scoreErr := strconv.ParseInt(parts[0], 10, 64)
	micros, timeErr := strconv.ParseInt(parts[1], 10, 64)
	id, idErr := uuid.Parse(parts[2])
	if errors.Join(scoreErr, timeErr, idErr) != nil {
		return nil, ErrCursor
	}
	return &Position{Score: score, Time: time.UnixMicro(micros), ID: id}, nil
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
