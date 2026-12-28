-- +goose Up
-- A thread has one level: parent_id is always a comment of the first level, and
-- reply_to_id is the comment that was answered, which may be another reply.
-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE comments ADD COLUMN parent_id uuid REFERENCES comments ON DELETE CASCADE;
-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE comments ADD COLUMN reply_to_id uuid REFERENCES comments ON DELETE SET NULL;

-- A deleted comment with replies stays as an empty row that holds the thread.
-- squawk-ignore ban-drop-constraint
ALTER TABLE comments DROP CONSTRAINT comments_status_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE comments ADD CONSTRAINT comments_status_check CHECK (status IN (
    'moderation', 'review', 'published', 'rejected', 'deleted'));
-- squawk-ignore ban-drop-constraint
ALTER TABLE comments DROP CONSTRAINT comments_body_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE comments ADD CONSTRAINT comments_body_check CHECK (
    CASE WHEN status = 'deleted' THEN body = '' ELSE char_length(body) BETWEEN 1 AND 2000 END);

CREATE INDEX comments_threads_idx ON comments (video_id, created_at DESC, id DESC) WHERE parent_id IS NULL;
CREATE INDEX comments_replies_idx ON comments (parent_id, created_at, id) WHERE parent_id IS NOT NULL;
-- For ON DELETE SET NULL.
CREATE INDEX comments_reply_to_id_idx ON comments (reply_to_id) WHERE reply_to_id IS NOT NULL;

-- squawk-ignore ban-drop-constraint
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment',
    'channel_rejected', 'playlist_rejected', 'appeal_approved', 'appeal_rejected', 'comment_reply'));

-- +goose Down
DELETE FROM notifications WHERE kind = 'comment_reply';
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment',
    'channel_rejected', 'playlist_rejected', 'appeal_approved', 'appeal_rejected'));
-- The older version would show the replies as separate comments.
DELETE FROM comments WHERE parent_id IS NOT NULL OR status = 'deleted';
ALTER TABLE comments DROP COLUMN reply_to_id;
ALTER TABLE comments DROP COLUMN parent_id;
ALTER TABLE comments DROP CONSTRAINT comments_body_check;
ALTER TABLE comments ADD CONSTRAINT comments_body_check CHECK (char_length(body) BETWEEN 1 AND 2000);
ALTER TABLE comments DROP CONSTRAINT comments_status_check;
ALTER TABLE comments ADD CONSTRAINT comments_status_check CHECK (status IN (
    'moderation', 'review', 'published', 'rejected'));
