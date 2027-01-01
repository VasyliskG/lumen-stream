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
	Label       string      `json:"label"`
	Analyzer    string      `json:"analyzer"`
	Category    string      `json:"category"`
	Confidence  float64     `json:"confidence"`
	Explanation string      `json:"explanation"`
	Speech      *speechBody `json:"speech"`
}

type speechBody struct {
	Phrase  string `json:"phrase"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	IsExact *bool  `json:"isExact"`
}

type queueAuthorBody struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
}

type reasonCountBody struct {
	Reason string `json:"reason"`
	People int64  `json:"people"`
}

type queueReportsBody struct {
	People     int64             `json:"people"`
	Reasons    []reasonCountBody `json:"reasons"`
	Details    []string          `json:"details"`
	IsOutdated bool              `json:"isOutdated"`
}

type queueAppealBody struct {
	Text               string `json:"text"`
	RejectionReason    string `json:"rejectionReason"`
	IsRejectedByPerson bool   `json:"isRejectedByPerson"`
}

type queueItemBody struct {
	ID             uuid.UUID              `json:"id"`
	Source         moderation.Source      `json:"source"`
	ContentType    moderation.ContentType `json:"contentType"`
	ContentID      uuid.UUID              `json:"contentId"`
	ContentVersion int32                  `json:"contentVersion"`
	VideoID        *uuid.UUID             `json:"videoId"`
	PostID         *uuid.UUID             `json:"postId"`
	Author         queueAuthorBody        `json:"author"`
	Texts          []labeledTextBody      `json:"texts"`
	FrameURLs      []string               `json:"frameUrls"`
	Findings       []findingBody          `json:"findings"`
	Note           *string                `json:"note"`
	Reports        *queueReportsBody      `json:"reports"`
	Appeal         *queueAppealBody       `json:"appeal"`
	HasDetails     bool                   `json:"hasDetails"`
	CanDecide      bool                   `json:"canDecide"`
	CreatedAt      time.Time              `json:"createdAt"`
}

func newQueueItemBody(item moderation.QueueItem) queueItemBody {
	body := queueItemBody{
		ID: item.ID, Source: item.Source, ContentType: item.ContentType, ContentID: item.ContentID,
		ContentVersion: item.ContentVersion, VideoID: item.VideoID, PostID: item.PostID,
		Author: queueAuthorBody(item.Author), Texts: make([]labeledTextBody, 0, len(item.Texts)),
		FrameURLs: append([]string{}, item.FrameURLs...), Findings: make([]findingBody, 0, len(item.Findings)),
		Note: item.Note, HasDetails: item.HasDetails, CanDecide: item.CanDecide, CreatedAt: item.CreatedAt,
	}
	if item.Appeal != nil {
		appeal := queueAppealBody(*item.Appeal)
		body.Appeal = &appeal
	}
	if r := item.Reports; r != nil {
		body.Reports = &queueReportsBody{
			People: r.People, Reasons: make([]reasonCountBody, 0, len(r.Reasons)),
			Details: append([]string{}, r.Details...), IsOutdated: r.IsOutdated,
		}
		for _, c := range r.Reasons {
			body.Reports.Reasons = append(body.Reports.Reasons, reasonCountBody(c))
		}
	}
	for _, t := range item.Texts {
		body.Texts = append(body.Texts, labeledTextBody(t))
	}
	for _, f := range item.Findings {
		found := findingBody{
			Label: f.Label, Analyzer: f.Analyzer, Category: f.Category, Confidence: f.Confidence, Explanation: f.Explanation,
		}
		if f.Speech != nil {
			speech := speechBody(*f.Speech)
			found.Speech = &speech
		}
		body.Findings = append(body.Findings, found)
	}
	return body
}

func (s *server) listModerationQueue(w http.ResponseWriter, r *http.Request) {
	after, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	filter := moderation.QueueFilter{Category: query.Get("category"), Source: moderation.Source(query.Get("source"))}
	items, next, err := s.Moderation.List(r.Context(), currentUser(r.Context()).ID, filter, after, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(items, next, newQueueItemBody))
}

func (s *server) decideModeration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "itemId")
	if !ok {
		return
	}
	var in struct {
		Outcome        moderation.Verdict `json:"outcome"`
		Reason         string             `json:"reason"`
		ContentVersion int32              `json:"contentVersion"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	moderatorID := currentUser(r.Context()).ID
	if err := s.Moderation.Decide(r.Context(), moderatorID, id, in.Outcome, in.Reason, in.ContentVersion); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type categoryCountBody struct {
	Category string `json:"category"`
	Checks   int64  `json:"checks"`
}

type reportStatsBody struct {
	Confirmed int64 `json:"confirmed"`
	Dismissed int64 `json:"dismissed"`
}

type appealStatsBody struct {
	Approved int64 `json:"approved"`
	Rejected int64 `json:"rejected"`
}

type moderationStatsBody struct {
	Days       int                 `json:"days"`
	Allowed    int64               `json:"allowed"`
	Rejected   int64               `json:"rejected"`
	Escalated  int64               `json:"escalated"`
	Confirmed  int64               `json:"confirmed"`
	Dismissed  int64               `json:"dismissed"`
	Reports    reportStatsBody     `json:"reports"`
	Appeals    appealStatsBody     `json:"appeals"`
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
		Reports: reportStatsBody(stats.Reports), Appeals: appealStatsBody(stats.Appeals),
		Categories: make([]categoryCountBody, 0, len(stats.Categories)),
	}
	for _, c := range stats.Categories {
		body.Categories = append(body.Categories, categoryCountBody(c))
	}
	writeJSON(w, http.StatusOK, body)
}
