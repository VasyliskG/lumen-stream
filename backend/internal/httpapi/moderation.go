package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

type labeledTextBody struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

type findingBody struct {
	Label       string  `json:"label"`
	Analyzer    string  `json:"analyzer"`
	Category    string  `json:"category"`
	Confidence  float64 `json:"confidence"`
	Explanation string  `json:"explanation"`
}

type queueAuthorBody struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
}

type queueItemBody struct {
	ID          uuid.UUID              `json:"id"`
	ContentType moderation.ContentType `json:"contentType"`
	ContentID   uuid.UUID              `json:"contentId"`
	VideoID     uuid.UUID              `json:"videoId"`
	Author      queueAuthorBody        `json:"author"`
	Texts       []labeledTextBody      `json:"texts"`
	FrameURLs   []string               `json:"frameUrls"`
	Findings    []findingBody          `json:"findings"`
	Note        *string                `json:"note"`
	CreatedAt   time.Time              `json:"createdAt"`
}

func newQueueItemBody(item moderation.QueueItem) queueItemBody {
	body := queueItemBody{
		ID: item.ID, ContentType: item.ContentType, ContentID: item.ContentID, VideoID: item.VideoID,
		Author: queueAuthorBody(item.Author), Texts: make([]labeledTextBody, 0, len(item.Texts)),
		FrameURLs: append([]string{}, item.FrameURLs...), Findings: make([]findingBody, 0, len(item.Findings)),
		Note: item.Note, CreatedAt: item.CreatedAt,
	}
	for _, t := range item.Texts {
		body.Texts = append(body.Texts, labeledTextBody(t))
	}
	for _, f := range item.Findings {
		body.Findings = append(body.Findings, findingBody(f))
	}
	return body
}

func (s *server) listModerationQueue(w http.ResponseWriter, r *http.Request) {
	after, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	items, next, err := s.Moderation.List(r.Context(), r.URL.Query().Get("category"), after, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(items, next, newQueueItemBody))
}

func (s *server) decideModeration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "checkId")
	if !ok {
		return
	}
	var in struct {
		Outcome moderation.Verdict `json:"outcome"`
		Reason  string             `json:"reason"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Moderation.Decide(r.Context(), currentUser(r.Context()).ID, id, in.Outcome, in.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type categoryCountBody struct {
	Category string `json:"category"`
	Checks   int64  `json:"checks"`
}

type moderationStatsBody struct {
	Days       int                 `json:"days"`
	Allowed    int64               `json:"allowed"`
	Rejected   int64               `json:"rejected"`
	Escalated  int64               `json:"escalated"`
	Confirmed  int64               `json:"confirmed"`
	Dismissed  int64               `json:"dismissed"`
	Categories []categoryCountBody `json:"categories"`
}

func (s *server) getModerationStats(w http.ResponseWriter, r *http.Request) {
	days := 7
	if raw := r.URL.Query().Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || (n != 7 && n != 30) {
			s.fail(w, r, validation.Field("days", "must be 7 or 30"))
			return
		}
		days = n
	}
	stats, err := s.Moderation.Stats(r.Context(), days)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := moderationStatsBody{
		Days: days, Allowed: stats.Allowed, Rejected: stats.Rejected, Escalated: stats.Escalated,
		Confirmed: stats.Confirmed, Dismissed: stats.Dismissed,
		Categories: make([]categoryCountBody, 0, len(stats.Categories)),
	}
	for _, c := range stats.Categories {
		body.Categories = append(body.Categories, categoryCountBody(c))
	}
	writeJSON(w, http.StatusOK, body)
}
