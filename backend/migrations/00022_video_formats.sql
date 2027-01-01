-- +goose Up
-- A quality can exist in two codecs. The value of CODECS for the main playlist is unknown
-- for the videos processed before this migration, and their segments are MPEG-TS, until
-- "worker repack-videos" moves them to the new format.
ALTER TABLE video_renditions ADD COLUMN codec text NOT NULL DEFAULT 'h264' CHECK (codec IN ('h264', 'av1'));
ALTER TABLE video_renditions ADD COLUMN codecs text;
-- squawk-ignore ban-drop-constraint
ALTER TABLE video_renditions DROP CONSTRAINT video_renditions_pkey;
-- squawk-ignore adding-serial-primary-key-field
ALTER TABLE video_renditions ADD PRIMARY KEY (video_id, height, codec);

-- +goose Down
DELETE FROM video_renditions WHERE codec <> 'h264';
ALTER TABLE video_renditions DROP CONSTRAINT video_renditions_pkey;
ALTER TABLE video_renditions ADD PRIMARY KEY (video_id, height);
ALTER TABLE video_renditions DROP COLUMN codecs;
ALTER TABLE video_renditions DROP COLUMN codec;
