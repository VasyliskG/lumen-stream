-- +goose Up
-- What an author writes to the viewers between videos. The texts live in post_versions,
-- so an edited post keeps its approved version until the new one is checked.
CREATE TABLE posts (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id        uuid NOT NULL REFERENCES channels ON DELETE CASCADE,
    -- The newest version and its state.
    content_version   integer NOT NULL DEFAULT 1,
    status            text NOT NULL DEFAULT 'processing' CHECK (status IN (
        'processing', 'failed', 'moderation', 'review', 'published', 'rejected')),
    -- The version that everyone sees. NULL means that nobody sees the post.
    published_version integer,
    published_at      timestamptz, -- the first time
    edited_at         timestamptz, -- when a later version replaced the published one
    is_pinned         boolean NOT NULL DEFAULT false,
    like_count        bigint NOT NULL DEFAULT 0 CHECK (like_count >= 0),
    created_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (published_version IS NULL OR published_at IS NOT NULL),
    CHECK (status <> 'published' OR published_version = content_version)
);
CREATE INDEX posts_channel_id_idx ON posts (channel_id, (COALESCE(published_at, created_at)) DESC, id DESC);
CREATE UNIQUE INDEX posts_pinned_key ON posts (channel_id) WHERE is_pinned;
-- The worker looks for waiting content every few minutes.
CREATE INDEX posts_waiting_idx ON posts (created_at) WHERE status IN ('processing', 'moderation');

CREATE TABLE post_versions (
    post_id   uuid NOT NULL REFERENCES posts ON DELETE CASCADE,
    version   integer NOT NULL,
    body      text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    video_id  uuid REFERENCES videos ON DELETE SET NULL,
    image_ids uuid[] NOT NULL DEFAULT '{}' CHECK (cardinality(image_ids) <= 4),
    -- The answers of a poll. They do not change after the first publication, so a vote
    -- keeps its meaning.
    options   text[] NOT NULL DEFAULT '{}' CHECK (cardinality(options) = 0 OR cardinality(options) BETWEEN 2 AND 5),
    PRIMARY KEY (post_id, version),
    CHECK (cardinality(options) = 0 OR (cardinality(image_ids) = 0 AND video_id IS NULL))
);
CREATE INDEX post_versions_video_id_idx ON post_versions (video_id) WHERE video_id IS NOT NULL;

-- An image is uploaded before its post is saved. The size is known after the worker has
-- converted the file, and only converted images are shown.
CREATE TABLE post_images (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id uuid NOT NULL REFERENCES channels ON DELETE CASCADE,
    post_id    uuid REFERENCES posts ON DELETE CASCADE,
    width      integer,
    height     integer,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nulls(width, height) <> 1)
);
CREATE INDEX post_images_channel_id_idx ON post_images (channel_id);
CREATE INDEX post_images_post_id_idx ON post_images (post_id);

-- The key gives a person one vote, also when two requests come at once.
CREATE TABLE post_votes (
    post_id    uuid NOT NULL REFERENCES posts ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    option     smallint NOT NULL CHECK (option BETWEEN 0 AND 4),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);
CREATE INDEX post_votes_user_id_idx ON post_votes (user_id);

CREATE TABLE post_likes (
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    post_id    uuid NOT NULL REFERENCES posts ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, post_id)
);
CREATE INDEX post_likes_post_id_idx ON post_likes (post_id);

-- No row means the default.
CREATE TABLE notification_settings (
    user_id   uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    new_posts boolean NOT NULL DEFAULT true
);

-- A comment stands under a video or under a post.
-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE comments ADD COLUMN post_id uuid REFERENCES posts ON DELETE CASCADE;
-- squawk-ignore ban-drop-not-null
ALTER TABLE comments ALTER COLUMN video_id DROP NOT NULL;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE comments ADD CONSTRAINT comments_target_check CHECK (num_nonnulls(video_id, post_id) = 1);
CREATE INDEX comments_post_id_idx ON comments (post_id) WHERE post_id IS NOT NULL;
-- The identifiers of videos and posts never repeat, so one index serves both lists.
-- squawk-ignore require-concurrent-index-deletion
DROP INDEX comments_threads_idx;
CREATE INDEX comments_threads_idx ON comments ((COALESCE(video_id, post_id)), created_at DESC, id DESC)
    WHERE parent_id IS NULL;

-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE content_checks ADD COLUMN post_id uuid REFERENCES posts ON DELETE CASCADE;
-- squawk-ignore ban-drop-constraint
ALTER TABLE content_checks DROP CONSTRAINT content_checks_target_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE content_checks ADD CONSTRAINT content_checks_target_check
    CHECK (num_nonnulls(video_id, comment_id, channel_id, playlist_id, subtitles_id, post_id) = 1);
CREATE UNIQUE INDEX content_checks_post_version_key ON content_checks (post_id, content_version)
    WHERE post_id IS NOT NULL;

-- squawk-ignore adding-foreign-key-constraint
ALTER TABLE review_cases ADD COLUMN post_id uuid REFERENCES posts ON DELETE CASCADE;
-- PostgreSQL has chosen these names: the first check is about the target and the second
-- one about reports.
-- squawk-ignore ban-drop-constraint
ALTER TABLE review_cases DROP CONSTRAINT review_cases_check;
-- squawk-ignore ban-drop-constraint
ALTER TABLE review_cases DROP CONSTRAINT review_cases_check1;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE review_cases ADD CONSTRAINT review_cases_target_check
    CHECK (num_nonnulls(video_id, comment_id, channel_id, playlist_id, post_id) = 1);
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE review_cases ADD CONSTRAINT review_cases_report_check
    CHECK (kind = 'appeal' OR num_nonnulls(video_id, comment_id, post_id) = 1);
CREATE UNIQUE INDEX review_cases_post_version_key ON review_cases (post_id, kind, content_version)
    WHERE post_id IS NOT NULL;

-- squawk-ignore ban-drop-constraint
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
-- squawk-ignore constraint-missing-not-valid
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment',
    'channel_rejected', 'playlist_rejected', 'appeal_approved', 'appeal_rejected', 'comment_reply',
    'new_post', 'post_rejected', 'post_failed'));

-- +goose Down
DELETE FROM notifications WHERE kind IN ('new_post', 'post_rejected', 'post_failed') OR payload->>'postId' IS NOT NULL;
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment',
    'channel_rejected', 'playlist_rejected', 'appeal_approved', 'appeal_rejected', 'comment_reply'));
DELETE FROM review_cases WHERE post_id IS NOT NULL;
ALTER TABLE review_cases DROP COLUMN post_id;
ALTER TABLE review_cases ADD CONSTRAINT review_cases_check
    CHECK (num_nonnulls(video_id, comment_id, channel_id, playlist_id) = 1);
ALTER TABLE review_cases ADD CONSTRAINT review_cases_check1
    CHECK (kind = 'appeal' OR num_nonnulls(video_id, comment_id) = 1);
DELETE FROM content_checks WHERE post_id IS NOT NULL;
ALTER TABLE content_checks DROP COLUMN post_id;
ALTER TABLE content_checks ADD CONSTRAINT content_checks_target_check
    CHECK (num_nonnulls(video_id, comment_id, channel_id, playlist_id, subtitles_id) = 1);
DELETE FROM comments WHERE post_id IS NOT NULL;
DROP INDEX comments_threads_idx;
ALTER TABLE comments DROP COLUMN post_id;
ALTER TABLE comments ALTER COLUMN video_id SET NOT NULL;
CREATE INDEX comments_threads_idx ON comments (video_id, created_at DESC, id DESC) WHERE parent_id IS NULL;
DROP TABLE notification_settings, post_likes, post_votes, post_images, post_versions, posts;
