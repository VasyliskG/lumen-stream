-- +goose Up

-- Access
CREATE TABLE roles (
    code text PRIMARY KEY CHECK (code IN ('viewer', 'author', 'moderator', 'admin'))
);
INSERT INTO roles (code) VALUES ('viewer'), ('author'), ('moderator'), ('admin');

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL,
    password_hash text NOT NULL,
    display_name  text NOT NULL CHECK (char_length(display_name) BETWEEN 2 AND 50),
    is_blocked    boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE user_roles (
    user_id   uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    role_code text NOT NULL REFERENCES roles,
    PRIMARY KEY (user_id, role_code)
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE channels (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id    uuid NOT NULL UNIQUE REFERENCES users ON DELETE CASCADE,
    handle      text NOT NULL UNIQUE CHECK (handle ~ '^[a-z0-9_-]{3,30}$'),
    title       text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    description text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE subscriptions (
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    channel_id uuid NOT NULL REFERENCES channels ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, channel_id)
);
CREATE INDEX subscriptions_channel_id_idx ON subscriptions (channel_id);

-- Video
CREATE TABLE categories (
    id   smallint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug text NOT NULL UNIQUE,
    name text NOT NULL
);

CREATE TABLE user_categories (
    user_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    category_id smallint NOT NULL REFERENCES categories ON DELETE CASCADE,
    PRIMARY KEY (user_id, category_id)
);

CREATE TABLE tags (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE CHECK (char_length(name) BETWEEN 1 AND 40)
);

CREATE TABLE videos (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id      uuid NOT NULL REFERENCES channels ON DELETE CASCADE,
    category_id     smallint NOT NULL REFERENCES categories,
    title           text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    description     text NOT NULL DEFAULT '' CHECK (char_length(description) <= 5000),
    content_version integer NOT NULL DEFAULT 1,
    status          text NOT NULL DEFAULT 'awaiting_upload' CHECK (status IN (
        'awaiting_upload', 'uploaded', 'processing', 'failed',
        'moderation', 'review', 'published', 'rejected')),
    source_key      text,
    thumbnail_key   text,
    duration_ms     integer CHECK (duration_ms > 0),
    view_count      bigint NOT NULL DEFAULT 0,
    like_count      bigint NOT NULL DEFAULT 0,
    search          tsvector GENERATED ALWAYS AS (
        to_tsvector('simple', title || ' ' || description)) STORED,
    created_at      timestamptz NOT NULL DEFAULT now(),
    published_at    timestamptz,
    CHECK (status <> 'published' OR (published_at IS NOT NULL AND duration_ms IS NOT NULL))
);
CREATE INDEX videos_channel_id_idx ON videos (channel_id, created_at DESC);
CREATE INDEX videos_published_idx ON videos (published_at DESC, id) WHERE status = 'published';
CREATE INDEX videos_category_idx ON videos (category_id, published_at DESC) WHERE status = 'published';
CREATE INDEX videos_search_idx ON videos USING gin (search);

CREATE TABLE video_tags (
    video_id uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    tag_id   bigint NOT NULL REFERENCES tags ON DELETE CASCADE,
    PRIMARY KEY (video_id, tag_id)
);
CREATE INDEX video_tags_tag_id_idx ON video_tags (tag_id);

CREATE TABLE video_renditions (
    video_id     uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    height       smallint NOT NULL CHECK (height > 0),
    bitrate_kbps integer NOT NULL CHECK (bitrate_kbps > 0),
    playlist_key text NOT NULL,
    PRIMARY KEY (video_id, height)
);

CREATE TABLE transcode_jobs (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id    uuid NOT NULL UNIQUE REFERENCES videos ON DELETE CASCADE,
    status      text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'failed')),
    attempts    smallint NOT NULL DEFAULT 0,
    last_error  text,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- Interaction
CREATE TABLE watch_events (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    video_id    uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    view_id     uuid NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('start', 'progress', 'finish')),
    position_ms integer NOT NULL CHECK (position_ms >= 0),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (view_id, kind, position_ms)
);
CREATE INDEX watch_events_user_id_idx ON watch_events (user_id, created_at DESC);
CREATE INDEX watch_events_video_id_idx ON watch_events (video_id);

CREATE TABLE watch_progress (
    user_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    video_id    uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    position_ms integer NOT NULL CHECK (position_ms >= 0),
    is_finished boolean NOT NULL DEFAULT false,
    watched_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, video_id)
);
CREATE INDEX watch_progress_history_idx ON watch_progress (user_id, watched_at DESC);

CREATE TABLE likes (
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    video_id   uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, video_id)
);
CREATE INDEX likes_video_id_idx ON likes (video_id);

CREATE TABLE comments (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id        uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    author_id       uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    body            text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    content_version integer NOT NULL DEFAULT 1,
    status          text NOT NULL DEFAULT 'moderation' CHECK (status IN (
        'moderation', 'review', 'published', 'rejected')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX comments_video_id_idx ON comments (video_id, created_at DESC) WHERE status = 'published';
CREATE INDEX comments_author_id_idx ON comments (author_id);

CREATE TABLE playlists (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id   uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    title      text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    is_public  boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX playlists_owner_id_idx ON playlists (owner_id);

CREATE TABLE playlist_items (
    playlist_id uuid NOT NULL REFERENCES playlists ON DELETE CASCADE,
    video_id    uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    position    integer NOT NULL CHECK (position >= 0),
    PRIMARY KEY (playlist_id, video_id),
    UNIQUE (playlist_id, position) DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE notifications (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN (
        'video_published', 'video_rejected', 'video_failed', 'comment_rejected', 'new_video', 'new_comment')),
    payload    jsonb NOT NULL,
    dedup_key  text NOT NULL UNIQUE,
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_id_idx ON notifications (user_id, created_at DESC);

-- Moderation: platform side. Verdict details live in the moderation service.
CREATE TABLE content_checks (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id        uuid REFERENCES videos ON DELETE CASCADE,
    comment_id      uuid REFERENCES comments ON DELETE CASCADE,
    content_version integer NOT NULL,
    external_id     uuid UNIQUE,
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending', 'allowed', 'review', 'rejected')),
    reason          text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    decided_at      timestamptz,
    CHECK (num_nonnulls(video_id, comment_id) = 1),
    CHECK (status <> 'rejected' OR reason IS NOT NULL)
);
CREATE UNIQUE INDEX content_checks_video_version_key ON content_checks (video_id, content_version)
    WHERE video_id IS NOT NULL;
CREATE UNIQUE INDEX content_checks_comment_version_key ON content_checks (comment_id, content_version)
    WHERE comment_id IS NOT NULL;
CREATE INDEX content_checks_pending_idx ON content_checks (created_at) WHERE status = 'pending';

-- Recommendations
CREATE TABLE video_similarities (
    video_id   uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    similar_id uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    score      real NOT NULL,
    PRIMARY KEY (video_id, similar_id),
    CHECK (video_id <> similar_id)
);
CREATE INDEX video_similarities_similar_id_idx ON video_similarities (similar_id);

CREATE TABLE recommendations (
    user_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    video_id    uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    score       real NOT NULL,
    source      text NOT NULL CHECK (source IN ('item_based', 'content', 'popular')),
    computed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, video_id)
);
CREATE INDEX recommendations_feed_idx ON recommendations (user_id, score DESC);
CREATE INDEX recommendations_video_id_idx ON recommendations (video_id);

-- Platform
CREATE TABLE audit_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id    uuid REFERENCES users ON DELETE SET NULL,
    action      text NOT NULL,
    target_type text NOT NULL,
    target_id   text NOT NULL,
    details     jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_created_at_idx ON audit_log (created_at DESC);

CREATE TABLE outbox_events (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    topic        text NOT NULL,
    payload      jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);
CREATE INDEX outbox_events_unpublished_idx ON outbox_events (id) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE outbox_events, audit_log, recommendations, video_similarities, content_checks,
    notifications, playlist_items, playlists, comments, likes, watch_progress, watch_events,
    transcode_jobs, video_renditions, video_tags, videos, tags, user_categories, categories,
    subscriptions, channels, sessions, user_roles, users, roles;
