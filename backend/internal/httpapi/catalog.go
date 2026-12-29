package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
)

const maxSearchLength = 200

// All lists of videos share one limit per address, and requests with a text have a
// lower one, because the search costs the database more. A viewer who clicks without
// a pause makes about 70 requests to the lists or 50 to the search in a minute: the
// browser reads all opened pages of a list again when the viewer returns to it. The
// rest is for people who share an address.
var (
	catalogLimit = ratelimit.Rule{Name: "catalog", Max: 300, Window: time.Minute}
	searchLimit  = ratelimit.Rule{Name: "search", Max: 100, Window: time.Minute}
)

type videoCardBody struct {
	ID           uuid.UUID      `json:"id"`
	Title        string         `json:"title"`
	Channel      channelRefBody `json:"channel"`
	ThumbnailURL *string        `json:"thumbnailUrl"`
	DurationMs   int32          `json:"durationMs"`
	IsShort      bool           `json:"isShort"`
	ViewCount    int64          `json:"viewCount"`
	PublishedAt  time.Time      `json:"publishedAt"`
	Moment       *momentBody    `json:"moment,omitempty"`
}

type momentBody struct {
	Phrase  string `json:"phrase"`
	StartMs int32  `json:"startMs"`
}

func newVideoCardBody(c catalog.Card) videoCardBody {
	body := videoCardBody{
		ID: c.ID, Title: c.Title, Channel: channelRefBody(c.Channel), ThumbnailURL: c.ThumbnailURL,
		DurationMs: c.DurationMs, IsShort: c.IsShort, ViewCount: c.ViewCount, PublishedAt: c.PublishedAt,
	}
	if c.Moment != nil {
		moment := momentBody(*c.Moment)
		body.Moment = &moment
	}
	return body
}

// readFormat reads which videos a list has. Nil means all of them.
func readFormat(w http.ResponseWriter, r *http.Request) (isShort *bool, ok bool) {
	short := false
	switch r.URL.Query().Get("format") {
	case "", "all":
		return nil, true
	case "short":
		short = true
	case "regular":
	default:
		writeError(w, http.StatusBadRequest, "format must be all, regular or short")
		return nil, false
	}
	return &short, true
}

// isText reports whether PostgreSQL accepts the value.
func isText(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func (s *server) searchVideos(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	f := catalog.Filter{
		Text: query.Get("q"), Tag: query.Get("tag"), Sort: catalog.SortNewest, Before: before, Limit: limit,
	}
	if !isText(f.Text) || utf8.RuneCountInString(f.Text) > maxSearchLength {
		writeError(w, http.StatusBadRequest, "q must be text of at most 200 characters")
		return
	}
	if !isText(f.Tag) {
		writeError(w, http.StatusBadRequest, "tag is not valid")
		return
	}
	if raw := query.Get("categoryId"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			writeError(w, http.StatusBadRequest, "categoryId is not valid")
			return
		}
		category := int16(id)
		f.CategoryID = &category
	}
	if f.IsShort, ok = readFormat(w, r); !ok {
		return
	}
	if raw := query.Get("sort"); raw != "" {
		f.Sort = catalog.Sort(raw)
		if !f.Sort.Valid() {
			writeError(w, http.StatusBadRequest, "sort is unknown")
			return
		}
	}
	rule := catalogLimit
	if f.Text != "" {
		rule = searchLimit
	}
	if !s.allow(w, r, rule, s.clientIP(r)) {
		return
	}
	cards, next, err := s.Catalog.Search(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(cards, next, newVideoCardBody))
}

func (s *server) listChannelVideos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "channelId")
	if !ok {
		return
	}
	isShort, ok := readFormat(w, r)
	if !ok {
		return
	}
	before, limit, ok := readPage(w, r)
	if !ok || !s.allow(w, r, catalogLimit, s.clientIP(r)) {
		return
	}
	if _, err := s.Channels.Get(r.Context(), id, nil); err != nil {
		s.fail(w, r, err)
		return
	}
	cards, next, err := s.Catalog.ChannelVideos(r.Context(), id, isShort, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(cards, next, newVideoCardBody))
}
