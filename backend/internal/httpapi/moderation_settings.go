package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

type ruleBody struct {
	ID        uuid.UUID           `json:"id"`
	Kind      moderation.RuleKind `json:"kind"`
	Value     string              `json:"value"`
	Action    moderation.Verdict  `json:"action"`
	IsEnabled bool                `json:"isEnabled"`
	CreatedAt time.Time           `json:"createdAt"`
}

func (s *server) listRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.Rules.Rules(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]ruleBody, 0, len(rules))
	for _, rule := range rules {
		body = append(body, ruleBody(rule))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) createRule(w http.ResponseWriter, r *http.Request) {
	in, ok := s.readRule(w, r)
	if !ok {
		return
	}
	rule, err := s.Rules.CreateRule(r.Context(), currentUser(r.Context()).ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, ruleBody(rule))
}

func (s *server) updateRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "ruleId")
	if !ok {
		return
	}
	in, ok := s.readRule(w, r)
	if !ok {
		return
	}
	rule, err := s.Rules.UpdateRule(r.Context(), currentUser(r.Context()).ID, id, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ruleBody(rule))
}

func (s *server) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "ruleId")
	if !ok {
		return
	}
	if err := s.Rules.DeleteRule(r.Context(), currentUser(r.Context()).ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readRule reads the rule from the body. The moderation service checks the
// values. When it returns false, the error response is already written.
func (s *server) readRule(w http.ResponseWriter, r *http.Request) (moderation.RuleInput, bool) {
	var in struct {
		Kind      moderation.RuleKind `json:"kind"`
		Value     string              `json:"value"`
		Action    moderation.Verdict  `json:"action"`
		IsEnabled *bool               `json:"isEnabled"`
	}
	if !readJSON(w, r, &in) {
		return moderation.RuleInput{}, false
	}
	if in.IsEnabled == nil { // a missing value must not switch the rule off
		s.fail(w, r, validation.Field("isEnabled", "is required"))
		return moderation.RuleInput{}, false
	}
	return moderation.RuleInput{Kind: in.Kind, Value: in.Value, Action: in.Action, IsEnabled: *in.IsEnabled}, true
}

type thresholdBody struct {
	Category string  `json:"category"`
	ReviewAt float64 `json:"reviewAt"`
	RejectAt float64 `json:"rejectAt"`
}

func newThresholdBodies(thresholds []moderation.Threshold) []thresholdBody {
	body := make([]thresholdBody, 0, len(thresholds))
	for _, t := range thresholds {
		body = append(body, thresholdBody(t))
	}
	return body
}

func (s *server) listThresholds(w http.ResponseWriter, r *http.Request) {
	thresholds, err := s.Rules.Thresholds(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newThresholdBodies(thresholds))
}

func (s *server) setThresholds(w http.ResponseWriter, r *http.Request) {
	var in []struct {
		Category string   `json:"category"`
		ReviewAt *float64 `json:"reviewAt"`
		RejectAt *float64 `json:"rejectAt"`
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
	thresholds := make([]moderation.Threshold, 0, len(in))
	for i, t := range in {
		if t.ReviewAt == nil {
			check.Fail(fmt.Sprintf("%d.reviewAt", i), "is required")
		}
		if t.RejectAt == nil {
			check.Fail(fmt.Sprintf("%d.rejectAt", i), "is required")
		}
		if t.ReviewAt != nil && t.RejectAt != nil {
			thresholds = append(thresholds, moderation.Threshold{Category: t.Category, ReviewAt: *t.ReviewAt, RejectAt: *t.RejectAt})
		}
	}
	if err := check.Err(); err != nil {
		s.fail(w, r, err)
		return
	}
	saved, err := s.Rules.SetThresholds(r.Context(), currentUser(r.Context()).ID, thresholds)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newThresholdBodies(saved))
}
