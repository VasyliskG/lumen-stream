package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/history"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
)

// A player sends an event every ten seconds and on every pause, and in the feed of
// short videos two for every video, so the limit leaves room for a viewer who goes
// through one a second.
var watchEventLimit = ratelimit.Rule{Name: "watch-event", Max: 120, Window: time.Minute}

type watchEventInput struct {
	ViewID      uuid.UUID       `json:"viewId"`
	Kind        history.Kind    `json:"kind"`
	PositionMs  *int32          `json:"positionMs"`
	Source      *history.Source `json:"source"`
	SearchQuery *string         `json:"searchQuery"`
}

type historyItemBody struct {
	Video      videoCardBody `json:"video"`
	PositionMs int32         `json:"positionMs"`
	IsFinished bool          `json:"isFinished"`
	WatchedAt  time.Time     `json:"watchedAt"`
}

func (s *server) addWatchEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	var in watchEventInput
	if !readJSON(w, r, &in) || !s.allow(w, r, watchEventLimit, currentUser(r.Context()).ID.String()) {
		return
	}
	if err := s.History.Record(r.Context(), currentViewer(r), id, history.Event(in)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listHistory(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	items, next, err := s.History.List(r.Context(), currentUser(r.Context()).ID, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(items, next, func(i history.Item) historyItemBody {
		return historyItemBody{
			Video: newVideoCardBody(i.Video), PositionMs: i.PositionMs, IsFinished: i.IsFinished, WatchedAt: i.WatchedAt,
		}
	}))
}

func (s *server) deleteHistoryItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	if err := s.History.Delete(r.Context(), currentUser(r.Context()).ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) clearHistory(w http.ResponseWriter, r *http.Request) {
	if err := s.History.Clear(r.Context(), currentUser(r.Context()).ID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
