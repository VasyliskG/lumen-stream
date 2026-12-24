-- +goose Up

-- Deleting a rule clears it in the findings.
CREATE INDEX findings_rule_id_idx ON findings (rule_id) WHERE rule_id IS NOT NULL;

-- +goose Down
DROP INDEX findings_rule_id_idx;
