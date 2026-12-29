-- +goose Up
-- What the viewer has asked not to recommend.
CREATE TABLE hidden_videos (
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    video_id   uuid NOT NULL REFERENCES videos ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, video_id)
);
CREATE INDEX hidden_videos_video_id_idx ON hidden_videos (video_id);

CREATE TABLE hidden_channels (
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    channel_id uuid NOT NULL REFERENCES channels ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, channel_id)
);
CREATE INDEX hidden_channels_channel_id_idx ON hidden_channels (channel_id);

-- Recommendations do not look at what the viewer did before this moment. The history,
-- the likes and the playlists themselves stay.
CREATE TABLE feed_resets (
    user_id  uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    reset_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE feed_resets;
DROP TABLE hidden_channels;
DROP TABLE hidden_videos;
