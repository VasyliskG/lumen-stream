package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/check"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

// maxListIDs is the size of the largest page, so one request can return all of
// the asked checks.
const maxListIDs = 100

type findingBody struct {
	ItemPosition int        `json:"itemPosition"`
	Analyzer     string     `json:"analyzer"`
	Category     string     `json:"category"`
	Confidence   float32    `json:"confidence"`
	Explanation  string     `json:"explanation"`
	RuleID       *uuid.UUID `json:"ruleId"`
	// Speech is left out for texts and images, so the answers to clients that send
	// no sound stay as they were.
	Speech *speechBody `json:"speech,omitempty"`
}

type speechBody struct {
	Phrase  string `json:"phrase"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	IsExact *bool  `json:"isExact"`
}

type decisionBody struct {
	Outcome      policy.Verdict `json:"outcome"`
	Reason       string         `json:"reason"`
	ModeratorRef string         `json:"moderatorRef"`
	CreatedAt    time.Time      `json:"createdAt"`
}

type checkBody struct {
	ID        uuid.UUID      `json:"id"`
	Reference *string        `json:"reference"`
	Verdict   policy.Verdict `json:"verdict"`
	Findings  []findingBody  `json:"findings"`
	Decision  *decisionBody  `json:"decision"`
	// Transcript is left out unless the client asks for it.
	Transcript *[][]wordBody `json:"transcript,omitempty"`
	CreatedAt  time.Time     `json:"createdAt"`
}

type wordBody struct {
	Text    string `json:"text"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
}

type checkedItemBody struct {
	Position int           `json:"position"`
	Label    string        `json:"label"`
	Kind     analysis.Kind `json:"kind"`
	Text     *string       `json:"text"`
	ImageURL *string       `json:"imageUrl"`
}

type checkDetailsBody struct {
	checkBody
	Items []checkedItemBody `json:"items"`
}

type checkPageBody struct {
	Items      []checkDetailsBody `json:"items"`
	NextCursor *string            `json:"nextCursor"`
}

func newCheckBody(c check.Check) checkBody {
	body := checkBody{
		ID: c.ID, Reference: c.Reference, Verdict: c.Verdict,
		Findings: make([]findingBody, 0, len(c.Findings)), CreatedAt: c.CreatedAt,
	}
	for _, f := range c.Findings {
		finding := findingBody{
			ItemPosition: f.ItemPosition, Analyzer: f.Analyzer, Category: f.Category,
			Confidence: f.Confidence, Explanation: f.Explanation, RuleID: f.RuleID,
		}
		if f.Speech != nil {
			finding.Speech = &speechBody{
				Phrase: f.Speech.Phrase, IsExact: f.Speech.IsExact,
				StartMs: f.Speech.Start.Milliseconds(), EndMs: f.Speech.End.Milliseconds(),
			}
		}
		body.Findings = append(body.Findings, finding)
	}
	if c.Decision != nil {
		body.Decision = &decisionBody{
			Outcome: c.Decision.Outcome, Reason: c.Decision.Reason,
			ModeratorRef: c.Decision.ModeratorRef, CreatedAt: c.Decision.CreatedAt,
		}
	}
	if c.Transcript != nil {
		phrases := make([][]wordBody, 0, len(*c.Transcript))
		for _, u := range *c.Transcript {
			words := make([]wordBody, 0, len(u))
			for _, w := range u {
				words = append(words, wordBody{w.Text, w.Start.Milliseconds(), w.End.Milliseconds()})
			}
			phrases = append(phrases, words)
		}
		body.Transcript = &phrases
	}
	return body
}

type checkItem struct {
	Kind  analysis.Kind `json:"kind"`
	Label string        `json:"label"`
	Text  *string       `json:"text"`
	Data  []byte        `json:"data"`
}

// checkItems reads at most one item over the limit, which is enough to refuse
// the request. A body of the allowed size could hold millions of empty items.
type checkItems []checkItem

func (c *checkItems) UnmarshalJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	start, err := dec.Token()
	if err != nil {
		return err
	}
	if start == nil { // null is the same as no items
		return nil
	}
	if start != json.Delim('[') {
		return errors.New("items must be an array")
	}
	for dec.More() && len(*c) <= check.MaxItems {
		var item checkItem
		if err := dec.Decode(&item); err != nil {
			return err
		}
		*c = append(*c, item)
	}
	return nil
}

func (s *server) createCheck(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items          checkItems `json:"items"`
		Reference      *string    `json:"reference"`
		WithTranscript bool       `json:"withTranscript"`
	}
	if !readJSONUpTo(w, r, &in, maxCheckBytes) {
		return
	}
	// An item that has both parts would be checked only in part.
	var fields validation.Checker
	items := make([]analysis.Item, 0, len(in.Items))
	for i, item := range in.Items {
		if item.Kind == analysis.KindText && item.Data != nil {
			fields.Fail(fmt.Sprintf("items.%d.data", i), "is not allowed in a text")
		}
		if (item.Kind == analysis.KindImage || item.Kind == analysis.KindAudio) && item.Text != nil {
			fields.Fail(fmt.Sprintf("items.%d.text", i), "is allowed only in a text")
		}
		parsed := analysis.Item{Kind: item.Kind, Label: item.Label}
		if item.Kind == analysis.KindAudio {
			parsed.Audio = item.Data
		} else {
			parsed.Image = item.Data
		}
		if item.Text != nil {
			parsed.Text = *item.Text
		}
		items = append(items, parsed)
	}
	if err := fields.Err(); err != nil {
		s.fail(w, r, err)
		return
	}

	result, isNew, err := s.Checks.Create(r.Context(), currentCaller(r.Context()).ClientID, check.Input{
		IdempotencyKey: r.Header.Get("Idempotency-Key"), Reference: in.Reference, Items: items,
		WithTranscript: in.WithTranscript,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if isNew {
		status = http.StatusCreated
	}
	writeJSON(w, status, newCheckBody(result))
}

func (s *server) getCheck(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "checkId")
	if !ok {
		return
	}
	found, err := s.Checks.Get(r.Context(), currentCaller(r.Context()).ClientID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newCheckBody(found))
}

func (s *server) listChecks(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := check.Filter{Category: query.Get("category"), Cursor: query.Get("cursor"), Limit: 20}
	switch query.Get("state") {
	case "", "all":
	case "awaiting_decision":
		filter.AwaitingDecision = true
	default:
		s.fail(w, r, validation.Field("state", "must be awaiting_decision or all"))
		return
	}
	if len(query["id"]) > maxListIDs {
		s.fail(w, r, validation.Field("id", fmt.Sprintf("must be given at most %d times", maxListIDs)))
		return
	}
	for _, raw := range query["id"] {
		id, err := uuid.Parse(raw)
		if err != nil {
			s.fail(w, r, validation.Field("id", "must be a UUID"))
			return
		}
		filter.IDs = append(filter.IDs, id)
	}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || limit < 1 || limit > 100 {
			s.fail(w, r, validation.Field("limit", "must be between 1 and 100"))
			return
		}
		filter.Limit = int32(limit)
	}

	page, err := s.Checks.List(r.Context(), currentCaller(r.Context()).ClientID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := checkPageBody{Items: make([]checkDetailsBody, 0, len(page.Checks)), NextCursor: page.NextCursor}
	for _, c := range page.Checks {
		details := checkDetailsBody{checkBody: newCheckBody(c.Check), Items: make([]checkedItemBody, 0, len(c.Items))}
		for _, item := range c.Items {
			details.Items = append(details.Items, checkedItemBody(item))
		}
		body.Items = append(body.Items, details)
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) setDecision(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "checkId")
	if !ok {
		return
	}
	var in struct {
		Outcome      policy.Verdict `json:"outcome"`
		Reason       string         `json:"reason"`
		ModeratorRef string         `json:"moderatorRef"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	decided, err := s.Checks.Decide(r.Context(), currentCaller(r.Context()).ClientID, id, check.DecisionInput(in))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newCheckBody(decided))
}
