-- +goose Up

-- The sound itself is never stored. The body of an audio item is the recognized
-- speech, or NULL when nothing listened to it.
-- squawk-ignore ban-drop-constraint
ALTER TABLE check_items DROP CONSTRAINT check_items_kind_check;
-- squawk-ignore ban-drop-constraint
ALTER TABLE check_items DROP CONSTRAINT check_items_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE check_items ADD CONSTRAINT check_items_kind_check CHECK (kind IN ('text', 'image', 'audio'));
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE check_items ADD CONSTRAINT check_items_check CHECK (
       (kind = 'text' AND body IS NOT NULL AND image_key IS NULL)
    OR (kind = 'image' AND image_key IS NOT NULL AND body IS NULL)
    OR (kind = 'audio' AND image_key IS NULL));

-- Where a finding is in the sound. is_exact is NULL for the findings of models.
ALTER TABLE findings
    ADD COLUMN phrase text,
    ADD COLUMN start_ms integer,
    ADD COLUMN end_ms integer,
    ADD COLUMN is_exact boolean;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE findings ADD CONSTRAINT findings_speech_check CHECK (
    num_nulls(phrase, start_ms, end_ms) IN (0, 3) AND (is_exact IS NULL OR phrase IS NOT NULL));

-- +goose Down
DELETE FROM checks WHERE id IN (SELECT check_id FROM check_items WHERE kind = 'audio');
ALTER TABLE findings DROP COLUMN phrase, DROP COLUMN start_ms, DROP COLUMN end_ms, DROP COLUMN is_exact;
ALTER TABLE check_items
    DROP CONSTRAINT check_items_kind_check,
    DROP CONSTRAINT check_items_check;
ALTER TABLE check_items
    ADD CONSTRAINT check_items_kind_check CHECK (kind IN ('text', 'image')),
    ADD CONSTRAINT check_items_check CHECK ((kind = 'text' AND body IS NOT NULL AND image_key IS NULL)
        OR (kind = 'image' AND image_key IS NOT NULL AND body IS NULL));
