-- +goose Up
-- Deleting a video looks for it in all playlists.
CREATE INDEX playlist_items_video_id_idx ON playlist_items (video_id);

-- +goose Down
DROP INDEX playlist_items_video_id_idx;
