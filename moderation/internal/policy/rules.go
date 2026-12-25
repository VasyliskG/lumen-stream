package policy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/moderation/internal/database"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy/policydb"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

// Errors that callers are expected to handle.
var (
	ErrRuleNotFound = errors.New("rule not found")
	ErrRuleExists   = errors.New("this rule already exists")
	ErrTooManyRules = fmt.Errorf("a client can have at most %d rules", maxRules)
)

// Every check reads all rules of the client.
const maxRules = 1000

// RuleKind tells what a rule looks at.
type RuleKind string

// Kinds of rules.
const (
	KindStopWord  RuleKind = "stop_word"
	KindMaxLinks  RuleKind = "max_links"
	KindMaxLength RuleKind = "max_length"
)

// RuleInput is what a client can change. Value is a word or a phrase for
// KindStopWord and a number for the other kinds.
type RuleInput struct {
	Kind      RuleKind
	Value     string
	Action    Verdict
	IsEnabled bool
}

// Rule is a condition that every text of the client must meet.
type Rule struct {
	RuleInput
	ID        uuid.UUID
	CreatedAt time.Time
}

// Rules returns the rules of the client, the oldest first.
func (s *Service) Rules(ctx context.Context, clientID uuid.UUID) ([]Rule, error) {
	rows, err := s.q.ListRules(ctx, clientID)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	rules := make([]Rule, 0, len(rows))
	for _, row := range rows {
		rules = append(rules, newRule(row))
	}
	return rules, nil
}

// CreateRule adds a rule.
func (s *Service) CreateRule(ctx context.Context, clientID uuid.UUID, in RuleInput) (Rule, error) {
	in, err := cleanRule(in)
	if err != nil {
		return Rule{}, err
	}
	var rule Rule
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Parallel requests could exceed the limit together.
		if err := q.LockClient(ctx, clientID); err != nil {
			return fmt.Errorf("lock client: %w", err)
		}
		count, err := q.CountRules(ctx, clientID)
		if err != nil {
			return fmt.Errorf("count rules: %w", err)
		}
		if count >= maxRules {
			return ErrTooManyRules
		}
		if err := checkRepeated(ctx, q, clientID, uuid.Nil, in); err != nil {
			return err
		}
		row, err := q.CreateRule(ctx, policydb.CreateRuleParams{
			ClientID: clientID, Kind: string(in.Kind), Value: in.Value, Action: string(in.Action), IsEnabled: in.IsEnabled,
		})
		if err != nil {
			return saveRuleError(err)
		}
		rule = newRule(policydb.ListRulesRow(row))
		return nil
	})
	return rule, err
}

// UpdateRule replaces a rule of the client.
func (s *Service) UpdateRule(ctx context.Context, clientID, id uuid.UUID, in RuleInput) (Rule, error) {
	in, err := cleanRule(in)
	if err != nil {
		return Rule{}, err
	}
	var rule Rule
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Parallel requests could save the same word in two forms.
		if err := q.LockClient(ctx, clientID); err != nil {
			return fmt.Errorf("lock client: %w", err)
		}
		if err := checkRepeated(ctx, q, clientID, id, in); err != nil {
			return err
		}
		row, err := q.UpdateRule(ctx, policydb.UpdateRuleParams{
			ID: id, ClientID: clientID,
			Kind: string(in.Kind), Value: in.Value, Action: string(in.Action), IsEnabled: in.IsEnabled,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRuleNotFound
		}
		if err != nil {
			return saveRuleError(err)
		}
		rule = newRule(policydb.ListRulesRow(row))
		return nil
	})
	return rule, err
}

// checkRepeated returns ErrRuleExists if another rule has the same stop word,
// maybe written in another way. The database compares only the exact values. The
// rule with this id is the one that changes; it may keep its word even if an
// older version of the service has let a copy in.
func checkRepeated(ctx context.Context, q *policydb.Queries, clientID, id uuid.UUID, in RuleInput) error {
	if in.Kind != KindStopWord {
		return nil
	}
	rows, err := q.ListRules(ctx, clientID)
	if err != nil {
		return fmt.Errorf("list rules: %w", err)
	}
	form := plainForm(in.Value)
	var same []uuid.UUID
	for _, row := range rows {
		if RuleKind(row.Kind) == KindStopWord && plainForm(row.Value) == form {
			same = append(same, row.ID)
		}
	}
	if len(same) == 0 || slices.Contains(same, id) {
		return nil
	}
	return ErrRuleExists
}

// DeleteRule removes a rule. Old findings stay without a link to it.
func (s *Service) DeleteRule(ctx context.Context, clientID, id uuid.UUID) error {
	n, err := s.q.DeleteRule(ctx, policydb.DeleteRuleParams{ID: id, ClientID: clientID})
	if err != nil {
		return fmt.Errorf("delete rule: %w", err)
	}
	if n == 0 {
		return ErrRuleNotFound
	}
	return nil
}

func newRule(row policydb.ListRulesRow) Rule {
	return Rule{
		RuleInput: RuleInput{
			Kind: RuleKind(row.Kind), Value: row.Value, Action: Verdict(row.Action), IsEnabled: row.IsEnabled,
		},
		ID: row.ID, CreatedAt: row.CreatedAt,
	}
}

func cleanRule(in RuleInput) (RuleInput, error) {
	in.Value = strings.TrimSpace(in.Value)
	var check validation.Checker
	check.Line("value", in.Value, 1, 200)
	switch in.Kind {
	case KindStopWord:
		if len(words(in.Value)) == 0 {
			check.Fail("value", "must contain a letter or a digit")
		}
	case KindMaxLinks:
		in.Value = cleanNumber(&check, in.Value, 0, 1000)
	case KindMaxLength:
		in.Value = cleanNumber(&check, in.Value, 1, 20000)
	default:
		check.Fail("kind", "must be stop_word, max_links or max_length")
	}
	if in.Action != VerdictReview && in.Action != VerdictReject {
		check.Fail("action", "must be review or reject")
	}
	return in, check.Err()
}

// cleanNumber returns the usual form of the number, so that 5 and 05 are the
// same rule.
func cleanNumber(check *validation.Checker, value string, least, most int) string {
	n, err := strconv.Atoi(value)
	if err != nil || n < least || n > most {
		check.Fail("value", fmt.Sprintf("must be a whole number from %d to %d", least, most))
	}
	return strconv.Itoa(n)
}

func saveRuleError(err error) error {
	if database.UniqueViolation(err) {
		return ErrRuleExists
	}
	return fmt.Errorf("save rule: %w", err)
}
