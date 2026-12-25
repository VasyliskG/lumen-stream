-- +goose Up
-- title and description stay what everyone may see, so no query can show a text
-- that is not approved. The new text of the owner waits in the draft columns.
-- Existing channels are published already.
ALTER TABLE channels ADD COLUMN draft_title text CHECK (char_length(draft_title) BETWEEN 1 AND 100);
ALTER TABLE channels ADD COLUMN draft_description text;
ALTER TABLE channels ADD COLUMN content_version integer NOT NULL DEFAULT 1;
ALTER TABLE channels ADD COLUMN status text NOT NULL DEFAULT 'published'
    CHECK (status IN ('moderation', 'review', 'published', 'rejected'));
-- Until the first approval the title is the handle with @.
ALTER TABLE channels ADD COLUMN was_approved boolean NOT NULL DEFAULT true;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE channels ADD CONSTRAINT channels_draft_check CHECK (
    (status = 'published') = (draft_title IS NULL)
    AND (draft_title IS NULL) = (draft_description IS NULL));

-- A private playlist is not checked. Others see a playlist that is public and published.
ALTER TABLE playlists ADD COLUMN content_version integer NOT NULL DEFAULT 1;
ALTER TABLE playlists ADD COLUMN status text NOT NULL DEFAULT 'unchecked'
    CHECK (status IN ('unchecked', 'moderation', 'review', 'published', 'rejected'));
UPDATE playlists SET status = 'published' WHERE is_public;

-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE content_checks ADD COLUMN channel_id uuid REFERENCES channels ON DELETE CASCADE;
-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE content_checks ADD COLUMN playlist_id uuid REFERENCES playlists ON DELETE CASCADE;
-- The next constraint replaces this one.
-- squawk-ignore ban-drop-constraint
ALTER TABLE content_checks DROP CONSTRAINT content_checks_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE content_checks ADD CONSTRAINT content_checks_target_check
    CHECK (num_nonnulls(video_id, comment_id, channel_id, playlist_id) = 1);
CREATE UNIQUE INDEX content_checks_channel_version_key ON content_checks (channel_id, content_version)
    WHERE channel_id IS NOT NULL;
CREATE UNIQUE INDEX content_checks_playlist_version_key ON content_checks (playlist_id, content_version)
    WHERE playlist_id IS NOT NULL;

-- squawk-ignore ban-drop-constraint
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment',
    'channel_rejected', 'playlist_rejected'));

-- The worker looks for waiting content every few minutes.
CREATE INDEX videos_waiting_idx ON videos (id) WHERE status IN ('uploaded', 'processing', 'moderation');
CREATE INDEX comments_waiting_idx ON comments (id) WHERE status = 'moderation';

-- +goose Down
DROP INDEX comments_waiting_idx;
DROP INDEX videos_waiting_idx;
DELETE FROM notifications WHERE kind IN ('channel_rejected', 'playlist_rejected');
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment'));
DELETE FROM content_checks WHERE channel_id IS NOT NULL OR playlist_id IS NOT NULL;
ALTER TABLE content_checks DROP COLUMN playlist_id;
ALTER TABLE content_checks DROP COLUMN channel_id;
ALTER TABLE content_checks ADD CONSTRAINT content_checks_check CHECK (num_nonnulls(video_id, comment_id) = 1);
-- The older version would show the titles that nobody has approved.
UPDATE playlists SET is_public = false WHERE status <> 'published';
ALTER TABLE playlists DROP COLUMN status;
ALTER TABLE playlists DROP COLUMN content_version;
ALTER TABLE channels DROP CONSTRAINT channels_draft_check;
ALTER TABLE channels DROP COLUMN was_approved;
ALTER TABLE channels DROP COLUMN status;
ALTER TABLE channels DROP COLUMN content_version;
ALTER TABLE channels DROP COLUMN draft_description;
ALTER TABLE channels DROP COLUMN draft_title;
