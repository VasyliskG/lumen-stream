-- name: AddEntry :exec
INSERT INTO audit_log (actor_id, action, target_type, target_id, details)
VALUES (sqlc.arg(actor_id)::uuid, sqlc.arg(action), sqlc.arg(target_type), sqlc.arg(target_id), sqlc.arg(details));

-- name: ListEntries :many
-- The identifiers grow, so they give the order and also work as the cursor.
SELECT a.id, a.actor_id, u.display_name AS actor_name, a.action, a.target_type, a.target_id, a.details, a.created_at
FROM audit_log a
LEFT JOIN users u ON u.id = a.actor_id
WHERE sqlc.narg(before_id)::bigint IS NULL OR a.id < sqlc.narg(before_id)::bigint
ORDER BY a.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListTargetNames :many
-- Names are not unique, so users have the email too. A comment is known by its author.
SELECT u.id, (u.display_name || ' (' || u.email || ')')::text AS name
FROM users u WHERE u.id = ANY (sqlc.arg(user_ids)::uuid[])
UNION ALL
SELECT v.id, v.title FROM videos v WHERE v.id = ANY (sqlc.arg(video_ids)::uuid[])
UNION ALL
SELECT c.id, a.display_name
FROM comments c JOIN users a ON a.id = c.author_id
WHERE c.id = ANY (sqlc.arg(comment_ids)::uuid[]);
