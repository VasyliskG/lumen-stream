-- +goose Up
-- The statistics of an author start from the counted views of a video. They are a
-- small part of the events.
CREATE INDEX watch_events_counted_idx ON watch_events (video_id, created_at) WHERE is_counted;

-- +goose Down
DROP INDEX watch_events_counted_idx;
