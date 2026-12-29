package policy

import (
	"context"
	"slices"

	"github.com/google/uuid"
)

// Verdict tells what to do with the content.
type Verdict string

// Verdicts from the mildest to the strictest.
const (
	VerdictAllow  Verdict = "allow"
	VerdictReview Verdict = "review"
	VerdictReject Verdict = "reject"
)

var byStrictness = []Verdict{VerdictAllow, VerdictReview, VerdictReject}

// Stricter returns the stricter of two verdicts.
func Stricter(a, b Verdict) Verdict {
	if slices.Index(byStrictness, a) > slices.Index(byStrictness, b) {
		return a
	}
	return b
}

// Milder returns the milder of two verdicts.
func Milder(a, b Verdict) Verdict {
	if Stricter(a, b) == a {
		return b
	}
	return a
}

// Thresholds of the categories for which the client has set none.
const (
	defaultReviewAt = 0.5
	defaultRejectAt = 0.9
)

// Policy is a snapshot of the settings for one check.
type Policy struct {
	thresholds map[string]Threshold
	matcher    matcher
}

// New builds a policy from thresholds and rules.
func New(thresholds []Threshold, rules []Rule) (Policy, error) {
	p := Policy{thresholds: make(map[string]Threshold, len(thresholds))}
	for _, t := range thresholds {
		p.thresholds[t.Category] = t
	}
	var err error
	p.matcher, err = newMatcher(rules)
	return p, err
}

// Policy loads the settings of the client.
func (s *Service) Policy(ctx context.Context, clientID uuid.UUID) (Policy, error) {
	thresholds, err := s.Thresholds(ctx, clientID)
	if err != nil {
		return Policy{}, err
	}
	rules, err := s.Rules(ctx, clientID)
	if err != nil {
		return Policy{}, err
	}
	return New(thresholds, rules)
}

// Match returns the rules that the text breaks.
func (p Policy) Match(text string) []Match {
	return p.matcher.match(text)
}

// Judge compares the confidence of a finding with the thresholds.
func (p Policy) Judge(category string, confidence float32) Verdict {
	t, ok := p.thresholds[category]
	if !ok {
		t = Threshold{ReviewAt: defaultReviewAt, RejectAt: defaultRejectAt}
	}
	switch {
	case confidence >= t.RejectAt:
		return VerdictReject
	case confidence >= t.ReviewAt:
		return VerdictReview
	}
	return VerdictAllow
}
