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
-- Names are not unique, so users have the email too. A comment and a playlist are
-- known by their authors, a channel and a post by the address of the channel: the name
-- could be rejected.
SELECT u.id, (u.display_name || ' (' || u.email || ')')::text AS name
FROM users u WHERE u.id = ANY (sqlc.arg(user_ids)::uuid[])
UNION ALL
SELECT v.id, v.title FROM videos v WHERE v.id = ANY (sqlc.arg(video_ids)::uuid[])
UNION ALL
SELECT c.id, a.display_name
FROM comments c JOIN users a ON a.id = c.author_id
WHERE c.id = ANY (sqlc.arg(comment_ids)::uuid[])
UNION ALL
SELECT h.id, '@' || h.handle FROM channels h WHERE h.id = ANY (sqlc.arg(channel_ids)::uuid[])
UNION ALL
SELECT p.id, o.display_name
FROM playlists p JOIN users o ON o.id = p.owner_id
WHERE p.id = ANY (sqlc.arg(playlist_ids)::uuid[])
UNION ALL
SELECT b.id, '@' || h.handle
FROM posts b JOIN channels h ON h.id = b.channel_id
WHERE b.id = ANY (sqlc.arg(post_ids)::uuid[]);
