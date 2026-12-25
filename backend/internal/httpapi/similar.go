package httpapi

import "net/http"

func (s *server) listSimilarVideos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	cards, err := s.Recommender.Similar(r.Context(), currentViewer(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]videoCardBody, 0, len(cards))
	for _, card := range cards {
		body = append(body, newVideoCardBody(card))
	}
	writeJSON(w, http.StatusOK, body)
}
