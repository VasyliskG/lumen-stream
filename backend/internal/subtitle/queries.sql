-- name: GetOwn :one
SELECT s.content_version, s.status, s.is_enabled, s.is_automatic,
       COALESCE(CASE WHEN s.status = 'rejected' THEN (
           SELECT k.reason FROM content_checks k
           WHERE k.subtitles_id = s.video_id AND k.content_version = s.content_version) END, '')::text AS reason
FROM subtitles s
JOIN videos v ON v.id = s.video_id
JOIN channels c ON c.id = v.channel_id
WHERE s.video_id = $1 AND c.owner_id = $2;

-- name: IsOwnVideo :one
SELECT EXISTS (SELECT 1 FROM videos v JOIN channels c ON c.id = v.channel_id WHERE v.id = $1 AND c.owner_id = $2);

-- name: LockOwn :one
SELECT s.content_version, s.status
FROM subtitles s
JOIN videos v ON v.id = s.video_id
JOIN channels c ON c.id = v.channel_id
WHERE s.video_id = $1 AND c.owner_id = $2
FOR UPDATE OF s;

-- name: Lock :one
SELECT is_edited FROM subtitles WHERE video_id = $1 FOR UPDATE;

-- name: ListLines :many
SELECT start_ms, end_ms, text, draft_text FROM subtitle_lines WHERE video_id = $1 ORDER BY start_ms;

-- name: GetShown :one
-- What viewers may turn on. Subtitles without words are the same as none.
SELECT s.is_automatic FROM subtitles s
WHERE s.video_id = $1 AND s.is_enabled
  AND EXISTS (SELECT 1 FROM subtitle_lines l WHERE l.video_id = s.video_id AND l.text <> '');

-- name: ListShown :many
SELECT l.start_ms, l.end_ms, l.text
FROM subtitle_lines l JOIN subtitles s ON s.video_id = l.video_id
WHERE l.video_id = $1 AND s.is_enabled AND l.text <> ''
ORDER BY l.start_ms;

-- name: SetEnabled :execrows
UPDATE subtitles s SET is_enabled = $3
FROM videos v JOIN channels c ON c.id = v.channel_id
WHERE s.video_id = $1 AND v.id = s.video_id AND c.owner_id = $2;

-- name: SaveSubtitles :one
-- The switch of the author stays. The new version makes a running check outdated.
INSERT INTO subtitles (video_id, video_version, status)
VALUES (sqlc.arg(video_id), sqlc.arg(video_version), sqlc.arg(status))
ON CONFLICT (video_id) DO UPDATE
SET video_version = EXCLUDED.video_version, status = EXCLUDED.status, is_automatic = true,
    content_version = subtitles.content_version + 1
RETURNING content_version;

-- name: DeleteLines :exec
DELETE FROM subtitle_lines WHERE video_id = $1;

-- name: AddLines :copyfrom
INSERT INTO subtitle_lines (video_id, start_ms, end_ms, text, draft_text) VALUES ($1, $2, $3, $4, $5);

-- name: SetDraft :exec
UPDATE subtitle_lines SET draft_text = $3 WHERE video_id = $1 AND start_ms = $2;

-- name: Submit :one
UPDATE subtitles SET status = 'moderation', is_edited = true, content_version = content_version + 1
WHERE video_id = $1
RETURNING content_version;

-- name: DropDraft :exec
-- The author has returned the text that viewers see.
UPDATE subtitles SET status = 'published', is_edited = NOT is_automatic, content_version = content_version + 1
WHERE video_id = $1;

-- name: MarkEdited :exec
UPDATE subtitles SET is_edited = true, content_version = content_version + 1 WHERE video_id = $1;

-- name: PublishLines :exec
UPDATE subtitle_lines SET text = draft_text, draft_text = NULL, search = ''::tsvector
WHERE video_id = $1 AND draft_text IS NOT NULL;

-- name: PublishSubtitles :exec
UPDATE subtitles SET status = 'published', is_automatic = is_automatic AND NOT is_edited WHERE video_id = $1;

-- name: IndexLines :exec
UPDATE subtitle_lines l
SET search = to_tsvector('simple', n.body)
FROM (SELECT start_ms, text || ' ' || COALESCE(lead(text) OVER (ORDER BY start_ms), '') AS body
      FROM subtitle_lines WHERE video_id = sqlc.arg(video_id) AND text <> '') n
WHERE l.video_id = sqlc.arg(video_id) AND l.start_ms = n.start_ms;
