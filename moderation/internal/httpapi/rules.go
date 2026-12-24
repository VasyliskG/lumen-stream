package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

type ruleBody struct {
	ID        uuid.UUID       `json:"id"`
	Kind      policy.RuleKind `json:"kind"`
	Value     string          `json:"value"`
	Action    policy.Verdict  `json:"action"`
	IsEnabled bool            `json:"isEnabled"`
	CreatedAt time.Time       `json:"createdAt"`
}

func newRuleBody(r policy.Rule) ruleBody {
	return ruleBody{
		ID: r.ID, Kind: r.Kind, Value: r.Value, Action: r.Action, IsEnabled: r.IsEnabled, CreatedAt: r.CreatedAt,
	}
}

func (s *server) listRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.Policy.Rules(r.Context(), currentCaller(r.Context()).ClientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]ruleBody, 0, len(rules))
	for _, rule := range rules {
		body = append(body, newRuleBody(rule))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) createRule(w http.ResponseWriter, r *http.Request) {
	in, ok := s.readRule(w, r)
	if !ok {
		return
	}
	rule, err := s.Policy.CreateRule(r.Context(), currentCaller(r.Context()).ClientID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newRuleBody(rule))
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
	rule, err := s.Policy.UpdateRule(r.Context(), currentCaller(r.Context()).ClientID, id, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newRuleBody(rule))
}

func (s *server) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "ruleId")
	if !ok {
		return
	}
	if err := s.Policy.DeleteRule(r.Context(), currentCaller(r.Context()).ClientID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readRule reads the rule from the body. When it returns false, the error
// response is already written.
func (s *server) readRule(w http.ResponseWriter, r *http.Request) (policy.RuleInput, bool) {
	var in struct {
		Kind      policy.RuleKind `json:"kind"`
		Value     string          `json:"value"`
		Action    policy.Verdict  `json:"action"`
		IsEnabled *bool           `json:"isEnabled"`
	}
	if !readJSON(w, r, &in) {
		return policy.RuleInput{}, false
	}
	if in.IsEnabled == nil { // a missing value must not switch the rule off
		s.fail(w, r, validation.Field("isEnabled", "is required"))
		return policy.RuleInput{}, false
	}
	return policy.RuleInput{Kind: in.Kind, Value: in.Value, Action: in.Action, IsEnabled: *in.IsEnabled}, true
}
