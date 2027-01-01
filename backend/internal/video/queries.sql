-- name: CreateVideo :one
INSERT INTO videos (channel_id, category_id, title, description)
SELECT c.id, sqlc.arg(category_id), sqlc.arg(title), sqlc.arg(description)
FROM channels c
WHERE c.owner_id = sqlc.arg(owner_id)
RETURNING id;

-- name: GetOwnVideo :one
SELECT v.id, v.title, v.description, v.category_id, v.status, v.source_key, v.thumbnail_key,
       v.duration_ms, v.is_short, v.view_count, v.like_count, v.created_at, v.published_at,
       ARRAY(SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
             WHERE vt.video_id = v.id ORDER BY t.name)::text[] AS tags,
       COALESCE(CASE v.status
           WHEN 'failed' THEN (SELECT j.last_error FROM transcode_jobs j WHERE j.video_id = v.id)
           WHEN 'rejected' THEN (SELECT k.reason FROM content_checks k
                                 WHERE k.video_id = v.id AND k.status = 'rejected'
                                 ORDER BY k.created_at DESC LIMIT 1)
       END, '')::text AS reason
FROM videos v
JOIN channels c ON c.id = v.channel_id
WHERE v.id = $1 AND c.owner_id = $2;

-- name: ListOwnVideos :many
SELECT v.id, v.title, v.description, v.category_id, v.status, v.source_key, v.thumbnail_key,
       v.duration_ms, v.is_short, v.view_count, v.like_count, v.created_at, v.published_at,
       ARRAY(SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
             WHERE vt.video_id = v.id ORDER BY t.name)::text[] AS tags,
       COALESCE(CASE v.status
           WHEN 'failed' THEN (SELECT j.last_error FROM transcode_jobs j WHERE j.video_id = v.id)
           WHEN 'rejected' THEN (SELECT k.reason FROM content_checks k
                                 WHERE k.video_id = v.id AND k.status = 'rejected'
                                 ORDER BY k.created_at DESC LIMIT 1)
       END, '')::text AS reason
FROM videos v
JOIN channels c ON c.id = v.channel_id
WHERE c.owner_id = sqlc.arg(owner_id)
  AND (sqlc.arg(status)::text = '' OR v.status = sqlc.arg(status))
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (v.created_at, v.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY v.created_at DESC, v.id DESC
LIMIT sqlc.arg(max_rows);

-- name: LockOwnVideo :one
SELECT v.id, v.status, v.source_key, v.title, v.description, v.content_version
FROM videos v
JOIN channels c ON c.id = v.channel_id
WHERE v.id = $1 AND c.owner_id = $2
FOR UPDATE OF v;

-- name: UpdateVideo :exec
UPDATE videos
SET title = $2, description = $3, category_id = $4, content_version = $5, status = $6
WHERE id = $1;

-- name: StartUpload :exec
UPDATE videos SET source_key = $2, status = 'awaiting_upload' WHERE id = $1;

-- name: MarkUploaded :exec
UPDATE videos SET status = 'uploaded' WHERE id = $1;

-- name: QueueTranscoding :exec
INSERT INTO transcode_jobs (video_id) VALUES ($1)
ON CONFLICT (video_id) DO UPDATE
SET status = 'queued', attempts = 0, last_error = NULL, updated_at = now();

-- name: DeleteVideo :exec
DELETE FROM videos WHERE id = $1;

-- name: ListTags :many
SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
WHERE vt.video_id = $1
ORDER BY t.name;

-- name: ClearTags :exec
DELETE FROM video_tags WHERE video_id = $1;

-- name: CreateTags :exec
INSERT INTO tags (name) SELECT unnest(sqlc.arg(names)::text[])
ON CONFLICT (name) DO NOTHING;

-- name: AddTags :exec
INSERT INTO video_tags (video_id, tag_id)
SELECT sqlc.arg(video_id), t.id FROM tags t WHERE t.name = ANY (sqlc.arg(names)::text[]);

-- name: ListUnprocessed :many
-- The conversion goes on after the first quality, when the video has left these statuses.
SELECT v.id FROM videos v
WHERE v.status IN ('uploaded', 'processing')
   OR EXISTS (SELECT 1 FROM transcode_jobs j WHERE j.video_id = v.id AND j.status IN ('queued', 'running'))
ORDER BY v.created_at, v.id;

-- name: LockQueue :exec
-- Two workers choose the next video one after another, otherwise both could take
-- the videos of one author.
SELECT pg_advisory_xact_lock(hashtext('video.queue'));

-- name: NextForProcessing :one
-- The next video belongs to the author who waits longest and has no conversion now.
-- The wait of an author starts when their oldest video joins the queue or when their
-- previous conversion ends, whichever is later, so authors take turns. A running job
-- without a recent sign of life belongs to a worker that has stopped or failed.
WITH jobs AS (
    SELECT j.video_id, v.channel_id, j.updated_at,
           j.status = 'running' AND j.updated_at > now() - sqlc.arg(lease)::interval AS is_active
    FROM videos v
    JOIN transcode_jobs j ON j.video_id = v.id
    WHERE j.status IN ('queued', 'running')
), authors AS (
    SELECT channel_id, min(updated_at) AS waits_since
    FROM jobs
    GROUP BY channel_id
    HAVING NOT bool_or(is_active)
)
SELECT jobs.video_id
FROM authors
JOIN jobs USING (channel_id)
ORDER BY GREATEST(authors.waits_since, (
             SELECT max(j.updated_at)
             FROM videos v
             JOIN transcode_jobs j ON j.video_id = v.id
             WHERE v.channel_id = authors.channel_id AND j.status IN ('done', 'failed'))),
         jobs.updated_at, jobs.video_id
LIMIT 1;

-- name: KeepJob :execrows
-- Shows that the attempt goes on. No row means that it has lost the video.
UPDATE transcode_jobs SET updated_at = now()
WHERE video_id = $1 AND attempts = $2 AND status = 'running';

-- name: LockForProcessing :one
SELECT v.status, v.content_version, j.attempts, j.status AS job_status
FROM videos v
JOIN transcode_jobs j ON j.video_id = v.id
WHERE v.id = $1
FOR UPDATE OF v, j;

-- name: SetStatus :exec
UPDATE videos SET status = $2 WHERE id = $1;

-- name: SetJob :exec
UPDATE transcode_jobs
SET status = $2, attempts = $3, last_error = $4, updated_at = now()
WHERE video_id = $1;

-- name: SaveProcessed :exec
UPDATE videos
SET status = 'moderation', duration_ms = $2, thumbnail_key = $3, width = $4, height = $5, is_short = $6
WHERE id = $1;

-- name: ListUnmeasured :many
-- Videos processed before their size was stored, with the best quality of each.
SELECT DISTINCT ON (v.id) v.id, v.duration_ms::integer AS duration_ms, r.playlist_key
FROM videos v
JOIN video_renditions r ON r.video_id = v.id
WHERE v.width IS NULL AND v.duration_ms IS NOT NULL
ORDER BY v.id, r.height DESC;

-- name: SaveSize :execrows
UPDATE videos SET width = $2, height = $3, is_short = $4 WHERE id = $1 AND width IS NULL;

-- name: DeleteRenditions :exec
DELETE FROM video_renditions WHERE video_id = $1;

-- name: AddRendition :exec
INSERT INTO video_renditions (video_id, height, codec, codecs, bitrate_kbps, playlist_key)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListOldFormat :many
-- Videos with segments in MPEG-TS that nothing else works on now.
SELECT v.id FROM videos v
JOIN transcode_jobs j ON j.video_id = v.id
WHERE j.status = 'done'
  AND EXISTS (SELECT 1 FROM video_renditions r WHERE r.video_id = v.id AND r.codecs IS NULL)
ORDER BY v.created_at, v.id;

-- name: ReplaceFiles :execrows
-- No row means that the quality is gone or has other files already.
UPDATE video_renditions SET playlist_key = sqlc.arg(new_key), codecs = sqlc.arg(codecs)::text
WHERE video_id = sqlc.arg(video_id) AND height = sqlc.arg(height) AND codec = sqlc.arg(codec)
  AND playlist_key = sqlc.arg(old_key);

-- name: GetWatchable :one
-- Everyone sees published videos. Their author and moderators also see the ones
-- whose files are ready.
SELECT v.id, v.title, v.description, v.status, v.thumbnail_key, v.duration_ms, v.view_count,
       v.like_count, v.published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title,
       k.id AS category_id, k.slug AS category_slug, k.name AS category_name, k.name_en AS category_name_en,
       ARRAY(SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
             WHERE vt.video_id = v.id ORDER BY t.name)::text[] AS tags,
       EXISTS (SELECT 1 FROM likes l
               WHERE l.video_id = v.id AND l.user_id = sqlc.narg(viewer_id)) AS is_liked,
       COALESCE((SELECT p.position_ms FROM watch_progress p
                 WHERE p.video_id = v.id AND p.user_id = sqlc.narg(viewer_id)
                   AND NOT p.is_finished), 0)::integer AS resume_at_ms
FROM videos v
JOIN channels c ON c.id = v.channel_id
JOIN categories k ON k.id = v.category_id
WHERE v.id = sqlc.arg(id)
  AND (v.status = 'published'
       OR (v.status IN ('moderation', 'review', 'rejected')
           AND (c.owner_id = sqlc.narg(viewer_id) OR sqlc.arg(is_moderator)::boolean)));

-- name: ListRenditions :many
SELECT height, codec, codecs, bitrate_kbps, playlist_key FROM video_renditions
WHERE video_id = $1
ORDER BY codec DESC, height DESC;
