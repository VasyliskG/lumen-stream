-- name: LockVideo :one
SELECT status, content_version, title, description FROM videos WHERE id = $1 FOR UPDATE;

-- name: GetContext :one
-- Runs after LockVideo as a separate statement: a query that waits for the lock
-- would still see the tags from before the wait.
SELECT ARRAY(SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
             WHERE vt.video_id = sqlc.arg(video_id)::uuid ORDER BY t.name)::text[] AS tags,
       EXISTS (SELECT 1 FROM content_checks k
               WHERE k.video_id = sqlc.arg(video_id)::uuid AND k.status = 'allowed') AS was_allowed;

-- name: DropOutdatedChecks :exec
-- Nobody will finish the check of a text that has been replaced.
DELETE FROM content_checks
WHERE video_id = sqlc.arg(video_id)::uuid AND content_version < sqlc.arg(content_version) AND status = 'pending';

-- name: StartCheck :exec
INSERT INTO content_checks (video_id, content_version)
VALUES (sqlc.arg(video_id)::uuid, sqlc.arg(content_version))
ON CONFLICT (video_id, content_version) WHERE video_id IS NOT NULL DO NOTHING;

-- name: FinishCheck :exec
UPDATE content_checks
SET status = sqlc.arg(status), external_id = sqlc.narg(external_id), reason = sqlc.narg(reason),
    decided_at = CASE WHEN sqlc.arg(status) = 'review' THEN NULL ELSE now() END
WHERE video_id = sqlc.arg(video_id)::uuid AND content_version = sqlc.arg(content_version);

-- name: SetVideoStatus :exec
UPDATE videos
SET status = sqlc.arg(status),
    published_at = CASE WHEN sqlc.arg(status) = 'published' THEN COALESCE(published_at, now()) ELSE published_at END
WHERE id = sqlc.arg(id);
