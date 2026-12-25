-- +goose Up
-- A case asks a moderator to look at checked content again: because viewers have
-- reported it, or because its author disagrees with a rejection. The moderation
-- service keeps its first decision for good, so the new one lives here.
CREATE TABLE review_cases (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind            text NOT NULL CHECK (kind IN ('report', 'appeal')),
    video_id        uuid REFERENCES videos ON DELETE CASCADE,
    comment_id      uuid REFERENCES comments ON DELETE CASCADE,
    channel_id      uuid REFERENCES channels ON DELETE CASCADE,
    playlist_id     uuid REFERENCES playlists ON DELETE CASCADE,
    -- An open report follows the content to its next versions, and the decision
    -- sets the version that the moderator has seen.
    content_version integer NOT NULL,
    status          text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'allowed', 'rejected')),
    -- What the author writes in an appeal.
    body            text NOT NULL DEFAULT '' CHECK (char_length(body) <= 1000),
    -- What the moderator answers.
    reason          text,
    decided_by      uuid REFERENCES users ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    decided_at      timestamptz,
    CHECK (num_nonnulls(video_id, comment_id, channel_id, playlist_id) = 1),
    CHECK (kind = 'appeal' OR num_nonnulls(video_id, comment_id) = 1),
    CHECK ((status = 'open') = (decided_at IS NULL)),
    CHECK ((status = 'open') = (reason IS NULL))
);
CREATE UNIQUE INDEX review_cases_video_version_key ON review_cases (video_id, kind, content_version)
    WHERE video_id IS NOT NULL;
CREATE UNIQUE INDEX review_cases_comment_version_key ON review_cases (comment_id, kind, content_version)
    WHERE comment_id IS NOT NULL;
CREATE UNIQUE INDEX review_cases_channel_version_key ON review_cases (channel_id, kind, content_version)
    WHERE channel_id IS NOT NULL;
CREATE UNIQUE INDEX review_cases_playlist_version_key ON review_cases (playlist_id, kind, content_version)
    WHERE playlist_id IS NOT NULL;
CREATE INDEX review_cases_open_idx ON review_cases (created_at, id) WHERE status = 'open';

CREATE TABLE reports (
    case_id         uuid NOT NULL REFERENCES review_cases ON DELETE CASCADE,
    reporter_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    content_version integer NOT NULL,
    reason          text NOT NULL CHECK (reason IN (
        'spam', 'insult', 'violence', 'sexual', 'dangerous', 'copyright', 'other')),
    details         text NOT NULL DEFAULT '' CHECK (char_length(details) <= 500),
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (case_id, reporter_id, content_version)
);

-- An appeal against a decision of a person goes to another person.
-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE content_checks ADD COLUMN decided_by uuid REFERENCES users ON DELETE SET NULL;
UPDATE content_checks k SET decided_by = a.actor_id
FROM audit_log a
WHERE a.action = 'moderation.decide' AND a.details->>'checkId' = k.id::text;
-- The result of the check before a case has changed it. The statistics count this
-- one, and a repeated check does not touch such a row.
ALTER TABLE content_checks ADD COLUMN overruled_status text
    CHECK (overruled_status IN ('allowed', 'rejected'));
-- The service has allowed this content, but the platform wants a person to look.
-- The service takes no decision about such a check.
ALTER TABLE content_checks ADD COLUMN is_platform_review boolean NOT NULL DEFAULT false;

-- squawk-ignore ban-drop-constraint
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment',
    'channel_rejected', 'playlist_rejected', 'appeal_approved', 'appeal_rejected'));

-- +goose Down
DELETE FROM notifications WHERE kind IN ('appeal_approved', 'appeal_rejected');
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment',
    'channel_rejected', 'playlist_rejected'));
ALTER TABLE content_checks DROP COLUMN is_platform_review;
ALTER TABLE content_checks DROP COLUMN overruled_status;
ALTER TABLE content_checks DROP COLUMN decided_by;
DROP TABLE reports, review_cases;
