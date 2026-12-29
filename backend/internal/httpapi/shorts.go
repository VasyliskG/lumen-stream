package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

type shortBody struct {
	feedItemBody
	Description string `json:"description"`
	// PlaylistURL is where the player starts.
	PlaylistURL  string `json:"playlistUrl"`
	Width        int32  `json:"width"`
	Height       int32  `json:"height"`
	LikeCount    int64  `json:"likeCount"`
	CommentCount int64  `json:"commentCount"`
	IsLiked      bool   `json:"isLiked"`
	IsSubscribed bool   `json:"isSubscribed"`
}

func newShortBody(v recommendation.Short) shortBody {
	return shortBody{
		feedItemBody: newFeedItemBody(v.FeedItem), Description: v.Description,
		PlaylistURL: "/api/v1/videos/" + v.Card.ID.String() + "/hls/master.m3u8",
		Width:       v.Width, Height: v.Height, LikeCount: v.LikeCount, CommentCount: v.CommentCount,
		IsLiked: v.IsLiked, IsSubscribed: v.IsSubscribed,
	}
}

func (s *server) getShorts(w http.ResponseWriter, r *http.Request) {
	after, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	var start *uuid.UUID
	if raw := r.URL.Query().Get("start"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "start is not valid")
			return
		}
		start = &id
	}
	if !s.allow(w, r, catalogLimit, s.clientIP(r)) {
		return
	}
	items, next, err := s.Recommender.Shorts(r.Context(), currentViewer(r).ID, start, after, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(items, next, newShortBody))
}
