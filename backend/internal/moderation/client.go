// Package moderation sends the content of the platform to the moderation
// service and applies its verdicts.
package moderation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of the contract.
const (
	maxItems     = 20
	maxTextChars = 20_000
	maxImageSize = 2_000_000
)

const (
	// The answer is synchronous and the service analyses every image.
	requestTimeout  = time.Minute
	maxResponseSize = 1 << 20
)

// ErrContent means that the service cannot check this content, so sending it
// again does not help.
var ErrContent = errors.New("the content cannot be checked")

// Verdict is the answer of the service.
type Verdict string

// The verdicts of the contract.
const (
	VerdictAllow  Verdict = "allow"
	VerdictReview Verdict = "review"
	VerdictReject Verdict = "reject"
)

// Item is one text or one image. Create it with Text or Image.
type Item struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Text  string `json:"text,omitempty"`
	Data  []byte `json:"data,omitempty"`
}

// Text returns a text item.
func Text(label, text string) Item {
	return Item{Kind: "text", Label: label, Text: text}
}

// Image returns an image item with the content of a JPEG, PNG or WebP file.
func Image(label string, data []byte) Item {
	return Item{Kind: "image", Label: label, Data: data}
}

// Finding is a problem that the service sees in one item.
type Finding struct {
	ItemPosition int     `json:"itemPosition"`
	Category     string  `json:"category"`
	Confidence   float64 `json:"confidence"`
}

// Decision is what a moderator decided. It overrides the verdict.
type Decision struct {
	Outcome Verdict `json:"outcome"`
	Reason  string  `json:"reason"`
}

// Check is the result of a check.
type Check struct {
	ID       uuid.UUID `json:"id"`
	Verdict  Verdict   `json:"verdict"`
	Findings []Finding `json:"findings"`
	Decision *Decision `json:"decision"`
}

// Client calls the moderation service.
type Client struct {
	checksURL string
	key       string
	http      *http.Client
}

// NewClient returns a client for the service at baseURL, e.g.
// "http://moderation:8081". It does not connect to the service.
func NewClient(baseURL, key string) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("moderation URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("moderation URL: %q must look like https://host or http://host:port", baseURL)
	}
	return &Client{
		checksURL: u.JoinPath("v1", "checks").String(),
		key:       key,
		http:      &http.Client{Timeout: requestTimeout},
	}, nil
}

// Check asks for one verdict about all items. A repeated request with the same
// idempotency key returns the first result. The error is ErrContent when the
// service refuses the content; after other errors the request may be repeated.
func (c *Client) Check(ctx context.Context, idempotencyKey, reference string, items []Item) (Check, error) {
	if err := validate(items); err != nil {
		return Check{}, err
	}
	body, err := json.Marshal(struct {
		Items     []Item `json:"items"`
		Reference string `json:"reference"`
	}{items, reference})
	if err != nil {
		return Check{}, fmt.Errorf("encode check: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.checksURL, bytes.NewReader(body))
	if err != nil {
		return Check{}, fmt.Errorf("create check request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotencyKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return Check{}, fmt.Errorf("call the moderation service: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return Check{}, fmt.Errorf("read the moderation answer: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return Check{}, statusError(resp.StatusCode, answer)
	}

	var check Check
	if err := json.Unmarshal(answer, &check); err != nil {
		return Check{}, fmt.Errorf("decode the moderation answer: %w", err)
	}
	if err := check.valid(); err != nil {
		return Check{}, fmt.Errorf("moderation answer: %w", err)
	}
	return check, nil
}

func validate(items []Item) error {
	if len(items) == 0 || len(items) > maxItems {
		return fmt.Errorf("%w: %d items, must be between 1 and %d", ErrContent, len(items), maxItems)
	}
	for i, item := range items {
		if n := utf8.RuneCountInString(item.Text); n > maxTextChars {
			return fmt.Errorf("%w: item %d has %d characters, the limit is %d", ErrContent, i, n, maxTextChars)
		}
		if n := len(item.Data); n > maxImageSize {
			return fmt.Errorf("%w: item %d has %d bytes, the limit is %d", ErrContent, i, n, maxImageSize)
		}
	}
	return nil
}

func statusError(status int, answer []byte) error {
	var body struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(answer, &body) // a proxy may answer with a page instead of JSON
	err := fmt.Errorf("the moderation service answered %d %q", status, body.Error)
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, // wrong key or address
		http.StatusRequestTimeout, http.StatusTooManyRequests:
		return err
	}
	if status >= 400 && status < 500 {
		return fmt.Errorf("%w: %w", ErrContent, err)
	}
	return err
}

func (c Check) valid() error {
	if c.ID == uuid.Nil {
		return errors.New("no check ID")
	}
	switch c.Verdict {
	case VerdictAllow, VerdictReview, VerdictReject:
	default:
		return fmt.Errorf("unknown verdict %q", c.Verdict)
	}
	if c.Decision != nil && c.Decision.Outcome != VerdictAllow && c.Decision.Outcome != VerdictReject {
		return fmt.Errorf("unknown decision %q", c.Decision.Outcome)
	}
	return nil
}
