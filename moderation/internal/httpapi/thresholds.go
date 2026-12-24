package httpapi

import (
	"fmt"
	"net/http"

	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

type thresholdBody struct {
	Category string  `json:"category"`
	ReviewAt float32 `json:"reviewAt"`
	RejectAt float32 `json:"rejectAt"`
}

func newThresholdBodies(thresholds []policy.Threshold) []thresholdBody {
	body := make([]thresholdBody, 0, len(thresholds))
	for _, t := range thresholds {
		body = append(body, thresholdBody(t))
	}
	return body
}

func (s *server) listThresholds(w http.ResponseWriter, r *http.Request) {
	thresholds, err := s.Policy.Thresholds(r.Context(), currentCaller(r.Context()).ClientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newThresholdBodies(thresholds))
}

func (s *server) setThresholds(w http.ResponseWriter, r *http.Request) {
	var in []struct {
		Category string   `json:"category"`
		ReviewAt *float32 `json:"reviewAt"`
		RejectAt *float32 `json:"rejectAt"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in == nil { // null would silently delete everything
		writeError(w, http.StatusBadRequest, "request body must be an array")
		return
	}
	// A missing number must not become 0, which would stop all content.
	var check validation.Checker
	thresholds := make([]policy.Threshold, 0, len(in))
	for i, t := range in {
		if t.ReviewAt == nil {
			check.Fail(fmt.Sprintf("%d.reviewAt", i), "is required")
		}
		if t.RejectAt == nil {
			check.Fail(fmt.Sprintf("%d.rejectAt", i), "is required")
		}
		if t.ReviewAt != nil && t.RejectAt != nil {
			thresholds = append(thresholds, policy.Threshold{Category: t.Category, ReviewAt: *t.ReviewAt, RejectAt: *t.RejectAt})
		}
	}
	if err := check.Err(); err != nil {
		s.fail(w, r, err)
		return
	}
	saved, err := s.Policy.SetThresholds(r.Context(), currentCaller(r.Context()).ClientID, thresholds)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newThresholdBodies(saved))
}
