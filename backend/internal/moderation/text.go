package moderation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// submission is one version of content that is checked as a whole: a comment, a post, or
// the name of a channel or a playlist.
type submission struct {
	kind    ContentType
	id      uuid.UUID
	version int32
	reasons reasons
	// begin stores a pending check and returns what to send. Both functions return
	// errStale if this version does not wait for a check any more.
	begin  func(ctx context.Context) ([]Item, error)
	finish func(ctx context.Context, result outcome) error
}

// checkTexts asks the service about the submission and applies the verdict.
func (c *Checker) checkTexts(ctx context.Context, s submission) error {
	log := c.logger.With(string(s.kind), s.id, "version", s.version)

	items, err := s.begin(ctx)
	if errors.Is(err, errStale) {
		log.InfoContext(ctx, "skip the check", "reason", err)
		return nil
	}
	if err != nil {
		return err
	}

	result, err := c.send(ctx, fmt.Sprintf("%s:%s", s.kind, s.id), s.version, items, s.reasons)
	if errors.Is(err, ErrContent) {
		log.ErrorContext(ctx, "the content needs a moderator", "error", err)
		result = notChecked(s.reasons)
	} else if err != nil {
		return fmt.Errorf("check %s %s: %w", s.kind, s.id, err)
	}

	err = s.finish(ctx, result)
	if errors.Is(err, errStale) {
		log.InfoContext(ctx, "ignore the verdict", "reason", err)
		return nil
	}
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "content checked", "verdict", result.verdict, "check", result.checkID, "categories", result.categories)
	return nil
}

// notChecked leaves content that the service refuses to a moderator.
func notChecked(r reasons) outcome {
	return outcome{verdict: VerdictReview, reason: &r.notChecked, categories: []string{}, escalated: true}
}
