-- name: AddLetter :one
INSERT INTO letters (user_id, kind, device_name)
VALUES (sqlc.narg(user_id), sqlc.arg(kind), sqlc.narg(device_name))
RETURNING id;

-- name: CancelLetters :exec
UPDATE letters SET link_hash = NULL, done_at = coalesce(done_at, now())
WHERE user_id = sqlc.narg(user_id) AND kind = sqlc.arg(kind) AND (done_at IS NULL OR link_hash IS NOT NULL);

-- name: GetLetter :one
SELECT l.kind, l.device_name, l.created_at, l.done_at, l.user_id, u.email, u.is_blocked,
       EXISTS (SELECT 1 FROM letters n
               WHERE n.user_id = l.user_id AND n.kind = l.kind
                 AND (n.created_at, n.id) > (l.created_at, l.id)) AS has_newer
FROM letters l
LEFT JOIN users u ON u.id = l.user_id
WHERE l.id = $1;

-- name: DropOlderLinks :exec
UPDATE letters l SET link_hash = NULL, done_at = coalesce(l.done_at, now())
FROM letters n
WHERE n.id = $1 AND l.user_id = n.user_id AND l.kind = n.kind AND l.id <> n.id
  AND (l.done_at IS NULL OR l.link_hash IS NOT NULL) AND (l.created_at, l.id) < (n.created_at, n.id);

-- name: ClaimLetter :execrows
UPDATE letters SET claimed_at = now(), link_hash = sqlc.narg(link_hash), link_expires_at = sqlc.narg(link_expires_at)
WHERE id = sqlc.arg(id) AND done_at IS NULL
  AND (claimed_at IS NULL OR claimed_at < now() - interval '1 minute');

-- name: ReleaseLetter :exec
UPDATE letters SET claimed_at = NULL WHERE id = $1 AND done_at IS NULL;

-- name: FinishLetter :exec
UPDATE letters SET done_at = coalesce(done_at, now()) WHERE id = $1;

-- name: DropLetter :exec
UPDATE letters SET done_at = coalesce(done_at, now()), link_hash = NULL WHERE id = $1;

-- name: ListWaiting :many
SELECT id FROM letters
WHERE done_at IS NULL AND created_at > sqlc.arg(created_after)
ORDER BY created_at;

-- name: LinkWorks :one
SELECT EXISTS (SELECT 1 FROM letters WHERE link_hash = $1 AND kind = $2 AND link_expires_at > now());

-- name: UseLink :one
UPDATE letters SET link_hash = NULL
WHERE link_hash = $1 AND kind = $2 AND link_expires_at > now()
RETURNING user_id;

-- name: DeleteOldLetters :exec
DELETE FROM letters WHERE created_at < sqlc.arg(created_before);
