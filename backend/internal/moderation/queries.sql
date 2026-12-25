-- name: LockVideo :one
SELECT status, content_version, title, description, published_at FROM videos WHERE id = $1 FOR UPDATE;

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
    categories = sqlc.arg(categories)::text[], is_escalated = sqlc.arg(is_escalated),
    decided_at = CASE WHEN sqlc.arg(status) = 'review' THEN NULL ELSE now() END
WHERE video_id = sqlc.arg(video_id)::uuid AND content_version = sqlc.arg(content_version);

-- name: SetVideoStatus :exec
UPDATE videos
SET status = sqlc.arg(status),
    published_at = CASE WHEN sqlc.arg(status) = 'published' THEN COALESCE(published_at, now()) ELSE published_at END
WHERE id = sqlc.arg(id);

-- name: LockComment :one
SELECT status, content_version, body FROM comments WHERE id = $1 FOR UPDATE;

-- name: DropOutdatedCommentChecks :exec
DELETE FROM content_checks
WHERE comment_id = sqlc.arg(comment_id)::uuid AND content_version < sqlc.arg(content_version) AND status = 'pending';

-- name: StartCommentCheck :exec
INSERT INTO content_checks (comment_id, content_version)
VALUES (sqlc.arg(comment_id)::uuid, sqlc.arg(content_version))
ON CONFLICT (comment_id, content_version) WHERE comment_id IS NOT NULL DO NOTHING;

-- name: FinishCommentCheck :exec
UPDATE content_checks
SET status = sqlc.arg(status), external_id = sqlc.narg(external_id), reason = sqlc.narg(reason),
    categories = sqlc.arg(categories)::text[], is_escalated = sqlc.arg(is_escalated),
    decided_at = CASE WHEN sqlc.arg(status) = 'review' THEN NULL ELSE now() END
WHERE comment_id = sqlc.arg(comment_id)::uuid AND content_version = sqlc.arg(content_version);

-- name: SetCommentStatus :exec
-- updated_at stays: it is the time when the author changed the text.
UPDATE comments SET status = $2 WHERE id = $1;

-- name: ListQueue :many
-- Checks of old versions keep the status review, so the versions are compared.
SELECT k.id, k.external_id, k.reason, k.created_at, k.comment_id, v.id AS video_id,
       u.id AS author_id, u.display_name AS author_name,
       v.title, v.description, COALESCE(c.body, '')::text AS body,
       ARRAY(SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
             WHERE vt.video_id = v.id ORDER BY t.name)::text[] AS tags
FROM content_checks k
LEFT JOIN comments c ON c.id = k.comment_id
JOIN videos v ON v.id = COALESCE(k.video_id, c.video_id)
JOIN channels h ON h.id = v.channel_id
JOIN users u ON u.id = COALESCE(c.author_id, h.owner_id)
WHERE k.status = 'review'
  AND CASE WHEN k.comment_id IS NULL
           THEN v.status = 'review' AND v.content_version = k.content_version
           ELSE c.status = 'review' AND c.content_version = k.content_version END
  AND (sqlc.arg(category)::text = '' OR sqlc.arg(category) = ANY (k.categories))
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (k.created_at, k.id) > (sqlc.narg(after_time)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY k.created_at, k.id
LIMIT sqlc.arg(max_rows);

-- name: GetCheck :one
SELECT video_id, comment_id, content_version, external_id, status FROM content_checks WHERE id = $1;

-- name: DecideCheck :exec
UPDATE content_checks SET status = $2, reason = $3, decided_at = now() WHERE id = $1;

-- name: AddAuditEntry :exec
-- The moderator may be deleted between the decision and this entry.
INSERT INTO audit_log (actor_id, action, target_type, target_id, details)
VALUES ((SELECT id FROM users WHERE id = sqlc.narg(actor_id)::uuid), sqlc.arg(action),
        sqlc.arg(target_type), sqlc.arg(target_id), sqlc.arg(details));

-- name: LockSettings :exec
SELECT pg_advisory_xact_lock(hashtext('moderation.settings'));

-- name: CountChecks :one
SELECT count(*) FILTER (WHERE created_at >= sqlc.arg(since) AND status = 'allowed' AND NOT is_escalated) AS allowed,
       count(*) FILTER (WHERE created_at >= sqlc.arg(since) AND status = 'rejected' AND NOT is_escalated) AS rejected,
       count(*) FILTER (WHERE created_at >= sqlc.arg(since) AND is_escalated) AS escalated,
       count(*) FILTER (WHERE decided_at >= sqlc.arg(since) AND status = 'rejected' AND is_escalated) AS confirmed,
       count(*) FILTER (WHERE decided_at >= sqlc.arg(since) AND status = 'allowed' AND is_escalated) AS dismissed
FROM content_checks;

-- name: CountCategories :many
SELECT category::text AS category, count(*) AS checks
FROM content_checks, unnest(categories) AS category
WHERE created_at >= sqlc.arg(since)
GROUP BY category
ORDER BY checks DESC, category;
