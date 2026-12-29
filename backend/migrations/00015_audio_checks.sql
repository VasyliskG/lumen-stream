-- +goose Up
-- The sound of a video goes to the moderation service in short excerpts. Every answer
-- is saved at once, so after a failure the check goes on from the next excerpt.
CREATE TABLE audio_checks (
    check_id    uuid NOT NULL REFERENCES content_checks ON DELETE CASCADE,
    start_ms    integer NOT NULL CHECK (start_ms >= 0),
    -- NULL when the service has refused the excerpt.
    external_id uuid UNIQUE,
    -- Sound never rejects a video.
    verdict     text NOT NULL CHECK (verdict IN ('allow', 'review')),
    categories  text[] NOT NULL,
    PRIMARY KEY (check_id, start_ms)
);

-- +goose Down
DROP TABLE audio_checks;
