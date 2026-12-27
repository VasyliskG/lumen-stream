-- +goose Up
-- The name that an application gives to its device at sign-in. A browser has none.
ALTER TABLE sessions ADD COLUMN device_name text CHECK (char_length(device_name) BETWEEN 1 AND 100);

-- +goose Down
ALTER TABLE sessions DROP COLUMN device_name;
