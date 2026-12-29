-- +goose Up
-- What was recognized in the excerpt: a list of phrases, each one a list of words with
-- times. NULL when the service has no speech model or has refused the excerpt.
ALTER TABLE audio_checks ADD COLUMN words jsonb;

-- No row means that nobody has listened to the video yet. A row without lines means
-- that nobody speaks there.
CREATE TABLE subtitles (
    video_id        uuid PRIMARY KEY REFERENCES videos ON DELETE CASCADE,
    -- The version of the video whose sound was recognized.
    video_version   integer NOT NULL,
    -- The version of the text. It works as in comments.
    content_version integer NOT NULL DEFAULT 1,
    status          text NOT NULL DEFAULT 'published'
        CHECK (status IN ('moderation', 'review', 'published', 'rejected')),
    is_enabled      boolean NOT NULL DEFAULT true,
    -- Viewers see the text as it was recognized.
    is_automatic    boolean NOT NULL DEFAULT true,
    -- The author has changed something, so a new recognition must not replace it.
    is_edited       boolean NOT NULL DEFAULT false,
    created_at      timestamptz NOT NULL DEFAULT now()
);
-- The worker looks for waiting content every few minutes.
CREATE INDEX subtitles_waiting_idx ON subtitles (created_at) WHERE status = 'moderation';

CREATE TABLE subtitle_lines (
    video_id   uuid NOT NULL REFERENCES subtitles ON DELETE CASCADE,
    start_ms   integer NOT NULL CHECK (start_ms >= 0),
    end_ms     integer NOT NULL,
    -- What viewers see, so no query can show a text that is not approved. An empty line
    -- is not shown.
    text       text NOT NULL,
    -- The new text while it waits for a decision or after a rejection.
    draft_text text,
    -- The words of this line and of the next one, because a phrase can stand on the
    -- border. The module updates it together with the texts.
    search     tsvector NOT NULL DEFAULT ''::tsvector,
    PRIMARY KEY (video_id, start_ms),
    CHECK (end_ms > start_ms)
);
CREATE INDEX subtitle_lines_search_idx ON subtitle_lines USING gin (search);

-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE content_checks ADD COLUMN subtitles_id uuid REFERENCES subtitles ON DELETE CASCADE;
-- The next constraint replaces this one.
-- squawk-ignore ban-drop-constraint
ALTER TABLE content_checks DROP CONSTRAINT content_checks_target_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE content_checks ADD CONSTRAINT content_checks_target_check
    CHECK (num_nonnulls(video_id, comment_id, channel_id, playlist_id, subtitles_id) = 1);
CREATE UNIQUE INDEX content_checks_subtitles_version_key ON content_checks (subtitles_id, content_version)
    WHERE subtitles_id IS NOT NULL;

-- +goose Down
DELETE FROM content_checks WHERE subtitles_id IS NOT NULL;
ALTER TABLE content_checks DROP COLUMN subtitles_id;
ALTER TABLE content_checks ADD CONSTRAINT content_checks_target_check
    CHECK (num_nonnulls(video_id, comment_id, channel_id, playlist_id) = 1);
DROP TABLE subtitle_lines;
DROP TABLE subtitles;
ALTER TABLE audio_checks DROP COLUMN words;
