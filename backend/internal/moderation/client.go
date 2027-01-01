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
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/logs"
	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
)

// Limits of the contract.
const (
	maxItems     = 20
	maxListIDs   = 100
	maxTextChars = 20_000
	maxImageSize = 2_000_000 // excerpts of sound are smaller
)

const (
	// The answer is synchronous and the service analyses every image.
	requestTimeout  = time.Minute
	maxResponseSize = 1 << 20
	// A page of the queue has up to 100 checks with their texts and links.
	maxListSize = 16 << 20
)

// ErrContent means that the service cannot check this content, so sending it
// again does not help.
var ErrContent = errors.New("the content cannot be checked")

// errConflict means that the check has another decision or takes none.
var errConflict = errors.New("the decision was not accepted")

// errUnknownCheck means that the service works but does not have this check.
var errUnknownCheck = errors.New("the moderation service does not know the check")

// Verdict is the answer of the service.
type Verdict string

// The verdicts of the contract.
const (
	VerdictAllow  Verdict = "allow"
	VerdictReview Verdict = "review"
	VerdictReject Verdict = "reject"
)

// Item is one text, one image or one excerpt of sound. Create it with Text, Image or
// Audio.
type Item struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Text  string `json:"text,omitempty"`
	Data  []byte `json:"data,omitempty"`
}

const kindAudio = "audio"

// Text returns a text item.
func Text(label, text string) Item {
	return Item{Kind: "text", Label: label, Text: text}
}

// Image returns an image item with the content of a JPEG, PNG or WebP file.
func Image(label string, data []byte) Item {
	return Item{Kind: "image", Label: label, Data: data}
}

// Audio returns an item with the content of a WAV file.
func Audio(label string, data []byte) Item {
	return Item{Kind: kindAudio, Label: label, Data: data}
}

// Finding is a problem that the service sees in one item.
type Finding struct {
	ItemPosition int     `json:"itemPosition"`
	Analyzer     string  `json:"analyzer"`
	Category     string  `json:"category"`
	Confidence   float64 `json:"confidence"`
	Explanation  string  `json:"explanation"`
	// Speech is set for findings about recognized speech.
	Speech *Speech `json:"speech"`
}

// Speech is what was recognized and where.
type Speech struct {
	Phrase  string `json:"phrase"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	// IsExact is nil for the findings of models.
	IsExact *bool `json:"isExact"`
}

// Decision is what a moderator decided. It overrides the verdict.
type Decision struct {
	Outcome      Verdict `json:"outcome"`
	Reason       string  `json:"reason"`
	ModeratorRef string  `json:"moderatorRef"`
}

// Check is the result of a check.
type Check struct {
	ID       uuid.UUID `json:"id"`
	Verdict  Verdict   `json:"verdict"`
	Findings []Finding `json:"findings"`
	Decision *Decision `json:"decision"`
	// Transcript is nil when nobody has listened to the sound.
	Transcript *Transcript `json:"transcript"`
}

// Transcript is the recognized speech: phrases of words.
type Transcript [][]subtitle.Word

// CheckedItem is a part of the content as the service has stored it. Text is
// set for texts and ImageURL, a signed link, for images.
type CheckedItem struct {
	Position int     `json:"position"`
	Label    string  `json:"label"`
	Text     *string `json:"text"`
	ImageURL *string `json:"imageUrl"`
}

// CheckDetails is a check together with its content.
type CheckDetails struct {
	Check
	Items []CheckedItem `json:"items"`
}

// Client calls the moderation service.
type Client struct {
	checksURL     string
	rulesURL      string
	thresholdsURL string
	clientsURL    string
	key           string
	http          *http.Client
}

// NewClient returns a client for the service at baseURL, e.g.
// "http://moderation:8090". It does not connect to the service.
func NewClient(baseURL, key string) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("moderation URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("moderation URL: %q must look like https://host or http://host:port", baseURL)
	}
	return &Client{
		checksURL:     u.JoinPath("v1", "checks").String(),
		rulesURL:      u.JoinPath("v1", "rules").String(),
		thresholdsURL: u.JoinPath("v1", "thresholds").String(),
		clientsURL:    u.JoinPath("v1", "clients").String(),
		key:           key,
		http:          &http.Client{Timeout: requestTimeout},
	}, nil
}

// Check asks for one verdict about all items. A repeated request with the same
// idempotency key returns the first result. For sound the answer has the recognized
// words. The error is ErrContent when the service refuses the content; after other
// errors the request may be repeated.
func (c *Client) Check(ctx context.Context, idempotencyKey, reference string, items []Item) (Check, error) {
	if err := validate(items); err != nil {
		return Check{}, err
	}
	body, err := json.Marshal(struct {
		Items          []Item `json:"items"`
		Reference      string `json:"reference"`
		WithTranscript bool   `json:"withTranscript,omitempty"`
	}{items, reference, slices.ContainsFunc(items, func(item Item) bool { return item.Kind == kindAudio })})
	if err != nil {
		return Check{}, fmt.Errorf("encode check: %w", err)
	}
	header := http.Header{"Content-Type": {"application/json"}, "Idempotency-Key": {idempotencyKey}}
	var check Check
	if err := c.call(ctx, http.MethodPost, c.checksURL, header, body, maxResponseSize, &check); err != nil {
		return Check{}, contentError(err)
	}
	if err := check.valid(); err != nil {
		return Check{}, fmt.Errorf("moderation answer: %w", err)
	}
	return check, nil
}

// List returns the checks with the given IDs, at most maxListIDs, and their content in
// one request. Checks that the service does not have are left out.
func (c *Client) List(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]CheckDetails, error) {
	query := url.Values{"limit": {strconv.Itoa(len(ids))}}
	for _, id := range ids {
		query.Add("id", id.String())
	}
	var page struct {
		Items []CheckDetails `json:"items"`
	}
	if err := c.call(ctx, http.MethodGet, c.checksURL+"?"+query.Encode(), nil, nil, maxListSize, &page); err != nil {
		return nil, err
	}
	checks := make(map[uuid.UUID]CheckDetails, len(page.Items))
	for _, check := range page.Items {
		if err := check.valid(); err != nil {
			return nil, fmt.Errorf("moderation answer: %w", err)
		}
		checks[check.ID] = check
	}
	return checks, nil
}

// Decide stores the decision of a moderator and returns the one that the
// service has. It is another one if somebody has decided earlier. The error is
// errUnknownCheck when the service has lost the check.
func (c *Client) Decide(ctx context.Context, id uuid.UUID, decision Decision) (Decision, error) {
	body, err := json.Marshal(decision)
	if err != nil {
		return Decision{}, fmt.Errorf("encode decision: %w", err)
	}
	checkURL := c.checksURL + "/" + id.String()
	header := http.Header{"Content-Type": {"application/json"}}
	var check Check
	err = c.call(ctx, http.MethodPut, checkURL+"/decision", header, body, maxResponseSize, &check)
	if errors.Is(err, errConflict) {
		err = c.call(ctx, http.MethodGet, checkURL, nil, nil, maxResponseSize, &check)
	}
	var answer *statusError
	if errors.As(err, &answer) && answer.status == http.StatusNotFound {
		// A wrong address answers 404 too, but the list does not work there.
		if known, listErr := c.List(ctx, []uuid.UUID{id}); listErr == nil && len(known) == 0 {
			return Decision{}, errUnknownCheck
		}
	}
	if err != nil {
		return Decision{}, err
	}
	if err := check.valid(); err != nil {
		return Decision{}, fmt.Errorf("moderation answer: %w", err)
	}
	if check.ID != id || check.Decision == nil {
		return Decision{}, fmt.Errorf("the moderation service has no decision for the check %s", id)
	}
	return *check.Decision, nil
}

// call sends a request and decodes a successful answer into dst.
func (c *Client) call(
	ctx context.Context, method, address string, header http.Header, body []byte, maxSize int64, dst any,
) error {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create moderation request: %w", err)
	}
	if header != nil {
		req.Header = header
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if id := logs.Request(ctx); id != "" {
		req.Header.Set(logs.Header, id)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call the moderation service: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxSize))
	if err != nil {
		return fmt.Errorf("read the moderation answer: %w", err)
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
	case http.StatusNoContent:
		return nil
	default:
		return newStatusError(resp.StatusCode, answer)
	}
	if err := json.Unmarshal(answer, dst); err != nil {
		return fmt.Errorf("decode the moderation answer: %w", err)
	}
	return nil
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

// statusError is an answer of the service with an error status.
type statusError struct {
	status  int
	message string
	fields  map[string]string // invalid input by field name
}

func newStatusError(status int, answer []byte) *statusError {
	var body struct {
		Error  string            `json:"error"`
		Fields map[string]string `json:"fields"`
	}
	_ = json.Unmarshal(answer, &body) // a proxy may answer with a page instead of JSON
	return &statusError{status: status, message: body.Error, fields: body.Fields}
}

func (e *statusError) Error() string {
	return fmt.Sprintf("the moderation service answered %d %q", e.status, e.message)
}

// Is makes a conflict easy to recognise.
func (e *statusError) Is(target error) bool {
	return target == errConflict && e.status == http.StatusConflict
}

// contentError adds ErrContent if the service has refused the content itself.
func contentError(err error) error {
	var answer *statusError
	if !errors.As(err, &answer) || answer.status < 400 || answer.status >= 500 {
		return err
	}
	switch answer.status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, // wrong key or address
		http.StatusRequestTimeout, http.StatusTooManyRequests:
		return err
	}
	return fmt.Errorf("%w: %w", ErrContent, err)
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
