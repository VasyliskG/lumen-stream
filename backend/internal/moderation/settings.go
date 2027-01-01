package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// changeTimeout bounds a change of the settings. The wait for another change and
// the call have their own limits, so the audit log always has time left.
const changeTimeout = 3 * queueTimeout

// Errors that callers are expected to handle.
var (
	ErrRuleNotFound = errors.New("rule not found")
	ErrRuleConflict = errors.New("this rule already exists or there are too many rules")
)

// RuleKind tells what a rule looks at. The service knows the possible values.
type RuleKind string

// RuleInput is what a moderator can change. Value is a word or a phrase, or a
// number for the kinds that limit something.
type RuleInput struct {
	Kind      RuleKind `json:"kind"`
	Value     string   `json:"value"`
	Action    Verdict  `json:"action"`
	IsEnabled bool     `json:"isEnabled"`
}

// Rule is a condition that every text of the platform must meet.
type Rule struct {
	ID        uuid.UUID `json:"id"`
	Kind      RuleKind  `json:"kind"`
	Value     string    `json:"value"`
	Action    Verdict   `json:"action"`
	IsEnabled bool      `json:"isEnabled"`
	CreatedAt time.Time `json:"createdAt"`
}

func (r Rule) input() RuleInput {
	return RuleInput{Kind: r.Kind, Value: r.Value, Action: r.Action, IsEnabled: r.IsEnabled}
}

// Threshold tells how confident a finding of the category must be to send the
// content to a moderator or to reject it.
type Threshold struct {
	Category string  `json:"category"`
	ReviewAt float64 `json:"reviewAt"`
	RejectAt float64 `json:"rejectAt"`
}

// Settings changes the rules and thresholds of the platform. The service keeps
// and checks them, the platform writes down who has changed what.
type Settings struct {
	auditor
	client *Client
}

// NewSettings returns the settings of the platform. Without a client every call
// answers ErrUnavailable.
func NewSettings(pool *pgxpool.Pool, client *Client, logger *slog.Logger) *Settings {
	return &Settings{auditor: newAuditor(pool, logger), client: client}
}

// Rules returns all rules, the oldest first.
func (s *Settings) Rules(ctx context.Context) ([]Rule, error) {
	if s.client == nil {
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	rules, err := s.client.rules(ctx)
	if err != nil {
		return nil, s.serviceError(ctx, err)
	}
	return rules, nil
}

// CreateRule adds a rule.
func (s *Settings) CreateRule(ctx context.Context, moderatorID uuid.UUID, in RuleInput) (Rule, error) {
	var created Rule
	err := s.change(ctx, moderatorID, func(ctx context.Context) (*change, error) {
		var err error
		if created, err = s.client.saveRule(ctx, http.MethodPost, s.client.rulesURL, in); err != nil {
			return nil, err
		}
		return ruleChange("create", created.ID, nil, &created), nil
	})
	return created, err
}

// UpdateRule replaces a rule.
func (s *Settings) UpdateRule(ctx context.Context, moderatorID, id uuid.UUID, in RuleInput) (Rule, error) {
	var updated Rule
	err := s.change(ctx, moderatorID, func(ctx context.Context) (*change, error) {
		before, err := s.client.rule(ctx, id)
		if err != nil {
			return nil, err
		}
		updated, err = s.client.saveRule(ctx, http.MethodPut, s.client.rulesURL+"/"+id.String(), in)
		if err != nil {
			return nil, ruleGone(err)
		}
		if updated.input() == before.input() {
			return nil, nil
		}
		return ruleChange("update", id, &before, &updated), nil
	})
	return updated, err
}

// DeleteRule removes a rule.
func (s *Settings) DeleteRule(ctx context.Context, moderatorID, id uuid.UUID) error {
	return s.change(ctx, moderatorID, func(ctx context.Context) (*change, error) {
		before, err := s.client.rule(ctx, id)
		if err != nil {
			return nil, err
		}
		address := s.client.rulesURL + "/" + id.String()
		if err := s.client.call(ctx, http.MethodDelete, address, nil, nil, maxResponseSize, nil); err != nil {
			return nil, ruleGone(err)
		}
		return ruleChange("delete", id, &before, nil), nil
	})
}

// Thresholds returns the thresholds by category.
func (s *Settings) Thresholds(ctx context.Context) ([]Threshold, error) {
	if s.client == nil {
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	thresholds, err := s.client.thresholds(ctx, http.MethodGet, nil)
	if err != nil {
		return nil, s.serviceError(ctx, err)
	}
	return thresholds, nil
}

// SetThresholds replaces all thresholds and returns the new ones.
func (s *Settings) SetThresholds(ctx context.Context, moderatorID uuid.UUID, thresholds []Threshold) ([]Threshold, error) {
	var saved []Threshold
	err := s.change(ctx, moderatorID, func(ctx context.Context) (*change, error) {
		before, err := s.client.thresholds(ctx, http.MethodGet, nil)
		if err != nil {
			return nil, err
		}
		body, err := json.Marshal(thresholds)
		if err != nil {
			return nil, fmt.Errorf("encode thresholds: %w", err)
		}
		if saved, err = s.client.thresholds(ctx, http.MethodPut, body); err != nil {
			return nil, err
		}
		if slices.Equal(before, saved) {
			return nil, nil
		}
		return &change{
			action: "moderation.thresholds.update", targetType: "moderation_settings", targetID: "thresholds",
			before: before, after: saved,
		}, nil
	})
	return saved, err
}

// change describes a finished change for the audit log.
type change struct {
	action, targetType, targetID string
	before, after                any
}

func ruleChange(verb string, id uuid.UUID, before, after *Rule) *change {
	return &change{
		action: "moderation.rule." + verb, targetType: "moderation_rule", targetID: id.String(),
		before: before, after: after,
	}
}

func (s *Settings) change(ctx context.Context, moderatorID uuid.UUID, call func(context.Context) (*change, error)) error {
	if s.client == nil {
		return ErrUnavailable
	}
	return s.auditor.change(ctx, moderatorID, call, s.serviceError)
}

// auditor writes the changes in the moderation service to the audit log of the
// platform.
type auditor struct {
	pool   *pgxpool.Pool
	q      *moderationdb.Queries
	logger *slog.Logger
}

func newAuditor(pool *pgxpool.Pool, logger *slog.Logger) auditor {
	return auditor{pool: pool, q: moderationdb.New(pool), logger: logger}
}

// change calls the service and writes the result to the audit log in one
// transaction. Changes go one after another, otherwise the old values in the log
// could be wrong. No change means that there is nothing to write.
func (s auditor) change(
	ctx context.Context, actorID uuid.UUID, call func(context.Context) (*change, error),
	serviceError func(context.Context, error) error,
) error {
	// A closed browser must not leave a change without an entry in the log.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), changeTimeout)
	defer cancel()
	var done *change
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		lockCtx, cancel := context.WithTimeout(ctx, queueTimeout)
		defer cancel()
		if err := q.LockSettings(lockCtx); err != nil {
			return fmt.Errorf("lock settings: %w", err)
		}
		callCtx, cancel := context.WithTimeout(ctx, queueTimeout)
		defer cancel()
		var err error
		if done, err = call(callCtx); err != nil {
			return serviceError(callCtx, err)
		}
		if done == nil {
			return nil
		}
		details, err := json.Marshal(map[string]any{"before": done.before, "after": done.after})
		if err != nil {
			return fmt.Errorf("encode audit details: %w", err)
		}
		if err := q.AddAuditEntry(ctx, moderationdb.AddAuditEntryParams{
			ActorID: &actorID, Action: done.action, TargetType: done.targetType, TargetID: done.targetID, Details: details,
		}); err != nil {
			return fmt.Errorf("add audit entry: %w", err)
		}
		return nil
	})
	if err != nil && done != nil {
		// The service has the change already, so at least this log must know about it.
		s.logger.ErrorContext(ctx, "a change in the moderation service is not in the audit log",
			"actor", actorID, "action", done.action, "target", done.targetID, "error", err)
	}
	return err
}

// serviceError passes on the errors that the moderator can correct and hides the
// others.
func (s *Settings) serviceError(ctx context.Context, err error) error {
	if errors.Is(err, ErrRuleNotFound) {
		return err
	}
	var answer *statusError
	if errors.As(err, &answer) {
		switch {
		case answer.status == http.StatusBadRequest && len(answer.fields) > 0:
			return &validation.Error{Fields: answer.fields}
		case answer.status == http.StatusConflict:
			return ErrRuleConflict
		case answer.status == http.StatusForbidden:
			err = fmt.Errorf("MODERATION_API_KEY needs the scope configure to work with rules and thresholds: %w", err)
		}
	}
	return unavailable(ctx, s.logger, err)
}

// ruleGone recognises a rule that another client of the service has deleted. The
// list was read a moment ago, so 404 does not mean a wrong address.
func ruleGone(err error) error {
	var answer *statusError
	if errors.As(err, &answer) && answer.status == http.StatusNotFound {
		return ErrRuleNotFound
	}
	return err
}

func (c *Client) rules(ctx context.Context) ([]Rule, error) {
	var rules []Rule
	if err := c.call(ctx, http.MethodGet, c.rulesURL, nil, nil, maxListSize, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

// rule finds one rule in the list: the service has no operation for it.
func (c *Client) rule(ctx context.Context, id uuid.UUID) (Rule, error) {
	rules, err := c.rules(ctx)
	if err != nil {
		return Rule{}, err
	}
	i := slices.IndexFunc(rules, func(r Rule) bool { return r.ID == id })
	if i < 0 {
		return Rule{}, ErrRuleNotFound
	}
	return rules[i], nil
}

func (c *Client) saveRule(ctx context.Context, method, address string, in RuleInput) (Rule, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return Rule{}, fmt.Errorf("encode rule: %w", err)
	}
	var rule Rule
	header := http.Header{"Content-Type": {"application/json"}}
	if err := c.call(ctx, method, address, header, body, maxResponseSize, &rule); err != nil {
		return Rule{}, err
	}
	if rule.ID == uuid.Nil {
		return Rule{}, errors.New("moderation answer: no rule ID")
	}
	return rule, nil
}

func (c *Client) thresholds(ctx context.Context, method string, body []byte) ([]Threshold, error) {
	var thresholds []Threshold
	header := http.Header{"Content-Type": {"application/json"}}
	if err := c.call(ctx, method, c.thresholdsURL, header, body, maxResponseSize, &thresholds); err != nil {
		return nil, err
	}
	return thresholds, nil
}
