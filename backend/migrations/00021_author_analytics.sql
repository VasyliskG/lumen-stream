-- +goose Up
-- From where the viewer came to the video. Only the event that added a view has it. It is
-- unknown for the views before this migration and for applications that do not send it.
ALTER TABLE watch_events ADD COLUMN source text CHECK (source IN (
    'home', 'similar', 'shorts', 'search', 'subscriptions', 'channel', 'playlist', 'external', 'other'));
-- What the viewer searched for, in lower case and with single spaces.
ALTER TABLE watch_events ADD COLUMN search_query text
    CHECK (search_query IS NULL
           OR (char_length(search_query) BETWEEN 1 AND 200 AND source IS NOT DISTINCT FROM 'search'));

-- A subscription disappears when the viewer leaves, so the changes are kept apart.
CREATE TABLE subscription_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    channel_id uuid NOT NULL REFERENCES channels ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    has_joined boolean NOT NULL, -- false when the viewer has left
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX subscription_events_channel_id_idx ON subscription_events (channel_id, created_at);
CREATE INDEX subscription_events_user_id_idx ON subscription_events (user_id);
INSERT INTO subscription_events (channel_id, user_id, has_joined, created_at)
SELECT channel_id, user_id, true, created_at FROM subscriptions ORDER BY created_at;

-- Nobody knows who left the older channels before this migration. A new channel knows
-- everything from its first day.
ALTER TABLE channels ADD COLUMN leavers_known_since timestamptz NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE channels DROP COLUMN leavers_known_since;
DROP TABLE subscription_events;
ALTER TABLE watch_events DROP COLUMN search_query;
ALTER TABLE watch_events DROP COLUMN source;
