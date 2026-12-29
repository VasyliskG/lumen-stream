-- +goose Up
-- The recognized words with their times: a list of phrases, each one a list of words.
-- NULL when nothing listened to the sound and for checks from before this column.
ALTER TABLE check_items ADD COLUMN words jsonb;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE check_items ADD CONSTRAINT check_items_words_check CHECK (words IS NULL OR kind = 'audio');

-- +goose Down
ALTER TABLE check_items DROP COLUMN words;
