-- +goose Up
-- The size of the picture as viewers see it, after the rotation that a phone writes
-- into the file. It is unknown for videos processed before this migration until
-- "worker measure-videos" reads it from their files.
ALTER TABLE videos ADD COLUMN width integer CHECK (width > 0);
ALTER TABLE videos ADD COLUMN height integer CHECK (height > 0);
-- Counted only by media.Info.IsShort, so the rule is in one place.
ALTER TABLE videos ADD COLUMN is_short boolean NOT NULL DEFAULT false;
CREATE INDEX videos_shorts_idx ON videos (published_at DESC, id DESC) WHERE status = 'published' AND is_short;

-- is_finished belongs to the last viewing, and a short video plays in a circle, so
-- the next round would erase the interest.
ALTER TABLE watch_progress ADD COLUMN finish_count integer NOT NULL DEFAULT 0;
UPDATE watch_progress SET finish_count = 1 WHERE is_finished;
-- When the viewer went on to the next short video at once.
ALTER TABLE watch_progress ADD COLUMN skipped_at timestamptz;

-- squawk-ignore ban-drop-constraint
ALTER TABLE watch_events DROP CONSTRAINT watch_events_kind_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE watch_events ADD CONSTRAINT watch_events_kind_check
    CHECK (kind IN ('start', 'progress', 'finish', 'skip'));

-- +goose Down
DELETE FROM watch_events WHERE kind = 'skip';
ALTER TABLE watch_events DROP CONSTRAINT watch_events_kind_check;
ALTER TABLE watch_events ADD CONSTRAINT watch_events_kind_check
    CHECK (kind IN ('start', 'progress', 'finish'));
ALTER TABLE watch_progress DROP COLUMN skipped_at;
ALTER TABLE watch_progress DROP COLUMN finish_count;
DROP INDEX videos_shorts_idx;
ALTER TABLE videos DROP COLUMN is_short;
ALTER TABLE videos DROP COLUMN height;
ALTER TABLE videos DROP COLUMN width;
