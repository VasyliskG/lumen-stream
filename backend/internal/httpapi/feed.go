package httpapi

import (
	"net/http"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

type feedItemBody struct {
	Video  videoCardBody         `json:"video"`
	Source recommendation.Source `json:"source"`
	// SimilarTo is the title of a video from the history.
	SimilarTo    *string `json:"similarTo"`
	IsSubscribed bool    `json:"isSubscribed"`
}

func newFeedItemBody(item recommendation.FeedItem) feedItemBody {
	return feedItemBody{Video: newVideoCardBody(item.Card), Source: item.Source, SimilarTo: item.SimilarTo, IsSubscribed: item.IsSubscribed}
}

func (s *server) getFeed(w http.ResponseWriter, r *http.Request) {
	after, limit, ok := readPage(w, r)
	if !ok || !s.allow(w, r, catalogLimit, s.clientIP(r)) {
		return
	}
	items, next, err := s.Recommender.Feed(r.Context(), currentViewer(r).ID, after, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(items, next, newFeedItemBody))
}
