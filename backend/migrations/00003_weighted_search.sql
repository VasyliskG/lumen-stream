-- +goose Up
-- Words of the title count more than words of the description.
ALTER TABLE videos DROP COLUMN search;
ALTER TABLE videos ADD COLUMN search tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('simple', title), 'A') ||
    setweight(to_tsvector('simple', description), 'D')) STORED;
CREATE INDEX videos_search_idx ON videos USING gin (search);

-- +goose Down
ALTER TABLE videos DROP COLUMN search;
ALTER TABLE videos ADD COLUMN search tsvector GENERATED ALWAYS AS (
    to_tsvector('simple', title || ' ' || description)) STORED;
CREATE INDEX videos_search_idx ON videos USING gin (search);
