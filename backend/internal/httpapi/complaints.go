package httpapi

import (
	"net/http"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/complaint"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
)

// Every report and appeal is work for a person, so both are limited per user.
var (
	reportLimit = ratelimit.Rule{Name: "report", Max: 20, Window: time.Hour}
	appealLimit = ratelimit.Rule{Name: "appeal", Max: 10, Window: time.Hour}
)

type appealBody struct {
	Text      string     `json:"text"`
	Status    string     `json:"status"`
	Answer    *string    `json:"answer"`
	CreatedAt time.Time  `json:"createdAt"`
	DecidedAt *time.Time `json:"decidedAt"`
}

type rejectionBody struct {
	Reason string      `json:"reason"`
	Appeal *appealBody `json:"appeal"`
}

func newRejectionBody(r complaint.Rejection) rejectionBody {
	body := rejectionBody{Reason: r.Reason}
	if r.Appeal != nil {
		appeal := appealBody(*r.Appeal)
		body.Appeal = &appeal
	}
	return body
}

// pathTarget reads the type and the identifier of content. The service answers
// 404 to a type that it does not know.
func pathTarget(w http.ResponseWriter, r *http.Request) (complaint.Target, bool) {
	id, ok := pathID(w, r, "contentId")
	return complaint.Target{Type: moderation.ContentType(r.PathValue("contentType")), ID: id}, ok
}

func (s *server) reportContent(w http.ResponseWriter, r *http.Request) {
	target, ok := pathTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason  complaint.Reason `json:"reason"`
		Details string           `json:"details"`
	}
	user := currentUser(r.Context()).ID
	if !readJSON(w, r, &in) || !s.allow(w, r, reportLimit, user.String()) {
		return
	}
	isNew, err := s.Complaints.Report(r.Context(), user, target, in.Reason, in.Details)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		IsNew bool `json:"isNew"`
	}{isNew})
}

func (s *server) getRejection(w http.ResponseWriter, r *http.Request) {
	target, ok := pathTarget(w, r)
	if !ok {
		return
	}
	found, err := s.Complaints.Rejection(r.Context(), currentUser(r.Context()).ID, target)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newRejectionBody(found))
}

func (s *server) appealRejection(w http.ResponseWriter, r *http.Request) {
	target, ok := pathTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	user := currentUser(r.Context()).ID
	if !readJSON(w, r, &in) || !s.allow(w, r, appealLimit, user.String()) {
		return
	}
	created, err := s.Complaints.Appeal(r.Context(), user, target, in.Text)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newRejectionBody(created))
}
