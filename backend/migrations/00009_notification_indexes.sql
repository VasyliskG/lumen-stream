-- +goose Up
-- The header asks for the number of unread notifications on every page.
CREATE INDEX notifications_unread_idx ON notifications (user_id) WHERE read_at IS NULL;
-- The worker looks for old notifications every hour.
CREATE INDEX notifications_created_at_idx ON notifications (created_at);

-- +goose Down
DROP INDEX notifications_created_at_idx;
DROP INDEX notifications_unread_idx;
