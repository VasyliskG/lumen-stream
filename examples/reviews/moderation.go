package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	verdictAllow  = "allow"
	verdictReview = "review"
	verdictReject = "reject"
)

// The check is synchronous and the contract does not say how long it may take.
const requestTimeout = 45 * time.Second

const maxResponseBytes = 8 << 20

var errUnknownVerdict = errors.New("unknown verdict of the moderation service")

// The types follow api/moderation.yaml, only the fields that this site needs.
type (
	// Item is a part of the content: a text or an image.
	Item struct {
		Kind  string `json:"kind"`
		Label string `json:"label"`
		Text  string `json:"text,omitempty"`
		Data  []byte `json:"data,omitempty"` // encoding/json writes it as base64
	}
	// Finding is one thing that the service noticed.
	Finding struct {
		Category    string  `json:"category"`
		Confidence  float64 `json:"confidence"`
		Explanation string  `json:"explanation"`
	}
	// Decision is the word of a person, it overrides the verdict.
	Decision struct {
		Outcome string `json:"outcome"`
		Reason  string `json:"reason"`
	}
	// Check is the result of a check.
	Check struct {
		ID       string    `json:"id"`
		Verdict  string    `json:"verdict"`
		Findings []Finding `json:"findings"`
		Decision *Decision `json:"decision"`
	}
)

// StatusError is an answer of the service other than success.
type StatusError struct {
	Status     int
	RetryAfter time.Duration
	Message    string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("moderation service answered %d: %s", e.Status, e.Message)
}

func hasStatus(err error, status int) bool {
	var answer *StatusError
	return errors.As(err, &answer) && answer.Status == status
}

// isUnreachable tells that there was no answer at all. A slow answer is not counted:
// one heavy photo must not stop the other reviews.
func isUnreachable(err error) bool {
	var failure *url.Error
	return errors.As(err, &failure) && !failure.Timeout()
}

// Moderation calls the moderation service.
type Moderation struct {
	baseURL string
	key     string
	http    *http.Client
}

// NewModeration takes the address of the service without /v1 and an API key with the
// scopes check and review.
func NewModeration(baseURL, key string) *Moderation {
	return &Moderation{
		baseURL: strings.TrimRight(baseURL, "/") + "/v1",
		key:     key,
		http:    &http.Client{Timeout: requestTimeout},
	}
}

// Check sends a review. The same review always has the same key, so a repeated
// request returns the first result and does not make a second check.
func (m *Moderation) Check(ctx context.Context, review Review, photo []byte) (Check, error) {
	items := []Item{
		{Kind: "text", Label: "name", Text: review.Name},
		{Kind: "text", Label: "text", Text: review.Text},
	}
	if photo != nil {
		items = append(items, Item{Kind: "image", Label: "photo", Data: photo})
	}
	body := map[string]any{"reference": "review:" + review.ID, "items": items}
	return m.check(ctx, http.MethodPost, "/checks", review.ID, body)
}

// Get reads the result of a check again.
func (m *Moderation) Get(ctx context.Context, checkID string) (Check, error) {
	return m.check(ctx, http.MethodGet, "/checks/"+url.PathEscape(checkID), "", nil)
}

// Decide stores the decision of the owner.
func (m *Moderation) Decide(ctx context.Context, checkID, outcome, reason string) (Check, error) {
	body := map[string]string{"outcome": outcome, "reason": reason, "moderatorRef": "owner"}
	return m.check(ctx, http.MethodPut, "/checks/"+url.PathEscape(checkID)+"/decision", "", body)
}

// Queue returns the oldest checks that wait for a decision and tells if there are more.
func (m *Moderation) Queue(ctx context.Context) (checks []Check, more bool, err error) {
	var page struct {
		Items      []Check `json:"items"`
		NextCursor *string `json:"nextCursor"`
	}
	err = m.call(ctx, http.MethodGet, "/checks?state=awaiting_decision&limit=100", "", nil, &page)
	return page.Items, page.NextCursor != nil, err
}

func (m *Moderation) check(ctx context.Context, method, path, key string, body any) (Check, error) {
	var check Check
	if err := m.call(ctx, method, path, key, body, &check); err != nil {
		return Check{}, err
	}
	if check.ID == "" {
		return Check{}, errors.New("moderation service answered without a check")
	}
	return check, nil
}

func (m *Moderation) call(ctx context.Context, method, path, key string, body, result any) error {
	var content io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		content = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, m.baseURL+path, content)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+m.key)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := m.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()

	limited := io.LimitReader(response.Body, maxResponseBytes)
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		var answer struct {
			Error string `json:"error"`
		}
		// A proxy may answer with something else than JSON, the status is enough then.
		_ = json.NewDecoder(limited).Decode(&answer)
		seconds, _ := strconv.Atoi(response.Header.Get("Retry-After"))
		return &StatusError{
			Status:     response.StatusCode,
			RetryAfter: time.Duration(seconds) * time.Second,
			Message:    answer.Error,
		}
	}
	if err := json.NewDecoder(limited).Decode(result); err != nil {
		return fmt.Errorf("read the answer of the moderation service: %w", err)
	}
	return nil
}
