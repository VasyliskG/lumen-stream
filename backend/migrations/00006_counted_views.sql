-- +goose Up
-- Marks the event that added a view, so a repeated view of the day is not counted
-- even after the viewer has cleared the history.
ALTER TABLE watch_events ADD COLUMN is_counted boolean NOT NULL DEFAULT false;
-- The id of a view comes from the browser, so it is unique only for one user and video.
ALTER TABLE watch_events DROP CONSTRAINT watch_events_view_id_kind_position_ms_key;
ALTER TABLE watch_events ADD CONSTRAINT watch_events_key
    UNIQUE (user_id, video_id, view_id, kind, position_ms);

-- +goose Down
ALTER TABLE watch_events DROP CONSTRAINT watch_events_key;
ALTER TABLE watch_events ADD CONSTRAINT watch_events_view_id_kind_position_ms_key
    UNIQUE (view_id, kind, position_ms);
ALTER TABLE watch_events DROP COLUMN is_counted;
