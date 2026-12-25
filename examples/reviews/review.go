package main

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// State tells what a visitor may see. A review is public only when it is published.
type State string

// States of a review. Published and rejected are final.
const (
	StateUnchecked State = "unchecked" // the moderation service has not answered yet
	StateAwaiting  State = "awaiting"  // the owner has to decide
	StatePublished State = "published"
	StateRejected  State = "rejected"
)

// Limits of the form. The photo limit is the one of the moderation service.
const (
	maxNameLength   = 50
	maxTextLength   = 2000
	maxReasonLength = 1000
	maxPhotoBytes   = 2_000_000
)

// Review is one review with the result of its check. It never changes after it is
// sent, so its ID is also the idempotency key of the check.
type Review struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Text      string    `json:"text"`
	PhotoType string    `json:"photoType,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	State     State     `json:"state"`
	CheckID   string    `json:"checkId,omitempty"`
	Reasons   []string  `json:"reasons,omitempty"`
}

func (r Review) final() bool { return r.State == StatePublished || r.State == StateRejected }

// apply stores the result of a check. A final review stays as it is: an answer that
// was on its way during a decision must not bring the review back to the queue.
func (r *Review) apply(check Check) error {
	if r.final() {
		return nil
	}
	outcome := check.Verdict
	if check.Decision != nil {
		outcome = check.Decision.Outcome
	}
	switch outcome {
	case verdictAllow:
		r.State, r.Reasons = StatePublished, nil
	case verdictReject:
		r.State, r.Reasons = StateRejected, rejectReasons(check)
	case verdictReview:
		r.State = StateAwaiting
	default:
		return errUnknownVerdict
	}
	r.CheckID = check.ID
	return nil
}

func rejectReasons(check Check) []string {
	if check.Decision != nil {
		return []string{check.Decision.Reason}
	}
	var reasons []string
	seen := map[string]bool{}
	for _, finding := range check.Findings {
		reason := categoryName(finding.Category)
		if !seen[reason] {
			seen[reason] = true
			reasons = append(reasons, reason)
		}
	}
	return reasons
}

// categoryName explains a finding to the author. The contract does not list the
// categories of the models, so an unknown one gets a general text.
func categoryName(category string) string {
	switch category {
	case "stop_word":
		return "є заборонене слово"
	case "max_links":
		return "забагато посилань"
	case "max_length":
		return "текст задовгий"
	case "toxicity":
		return "образливий текст"
	case "nsfw":
		return "відверте зображення"
	case "unchecked":
		return "не вдалося перевірити автоматично"
	default:
		return "не відповідає правилам"
	}
}

// cleanText returns the text as it will be stored, or false if it is empty, too long
// or has characters that no person types.
func cleanText(text string, maxLength int) (string, bool) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxLength {
		return text, false
	}
	for _, char := range text {
		if unicode.IsControl(char) && char != '\n' && char != '\t' {
			return text, false
		}
	}
	return text, true
}
