-- +goose Up
-- The filter of the queue and the statistics must work without the moderation service.
ALTER TABLE content_checks ADD COLUMN categories text[] NOT NULL DEFAULT '{}';
-- Stays true after the decision, so it separates the work of moderators from automatic verdicts.
ALTER TABLE content_checks ADD COLUMN is_escalated boolean NOT NULL DEFAULT false;
UPDATE content_checks SET is_escalated = true WHERE status = 'review';
CREATE INDEX content_checks_review_idx ON content_checks (created_at, id) WHERE status = 'review';

-- +goose Down
DROP INDEX content_checks_review_idx;
ALTER TABLE content_checks DROP COLUMN is_escalated;
ALTER TABLE content_checks DROP COLUMN categories;
