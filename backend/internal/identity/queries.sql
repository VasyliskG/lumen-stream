-- name: CreateUser :one
INSERT INTO users (email, password_hash, display_name)
VALUES ($1, $2, $3)
RETURNING id;

-- name: AddRole :exec
INSERT INTO user_roles (user_id, role_code) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteRolesExcept :exec
DELETE FROM user_roles
WHERE user_id = $1 AND role_code <> ALL (sqlc.arg(keep)::text[]);

-- name: GetCredentials :one
SELECT id, password_hash, is_blocked FROM users WHERE lower(email) = lower($1);

-- name: GetUser :one
SELECT u.id, u.email, u.display_name, u.is_blocked, u.created_at, u.email_confirmed_at, c.id AS channel_id,
       ARRAY(SELECT r.role_code FROM user_roles r WHERE r.user_id = u.id ORDER BY r.role_code)::text[] AS roles
FROM users u
LEFT JOIN channels c ON c.owner_id = u.id
WHERE u.id = $1;

-- name: LockCredentials :one
-- A change of the password waits for this transaction, so it also ends the session
-- that is opened here. If the change was first, the new hash is read.
SELECT password_hash, is_blocked, email_confirmed_at FROM users WHERE id = $1 FOR SHARE;

-- name: GetPasswordHash :one
SELECT password_hash FROM users WHERE id = $1;

-- name: ReplacePassword :execrows
UPDATE users SET password_hash = sqlc.arg(new_hash)
WHERE id = sqlc.arg(id) AND password_hash = sqlc.arg(old_hash);

-- name: ResetPassword :exec
-- The link came by mail, so the address is confirmed too.
UPDATE users SET password_hash = $2, email_confirmed_at = coalesce(email_confirmed_at, now()) WHERE id = $1;

-- name: ConfirmEmail :exec
UPDATE users SET email_confirmed_at = coalesce(email_confirmed_at, now()) WHERE id = $1;

-- name: FindResetUser :one
SELECT id FROM users WHERE lower(email) = lower($1) AND NOT is_blocked;

-- name: AddKnownDevice :execrows
INSERT INTO known_devices (user_id, key_hash) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteKnownDevices :exec
DELETE FROM known_devices WHERE user_id = $1;

-- name: ListSessions :many
SELECT id, device_name, created_at, last_active_at, token_hash = sqlc.arg(current_hash)::bytea AS is_current
FROM sessions
WHERE user_id = sqlc.arg(user_id) AND expires_at > now()
ORDER BY is_current DESC, last_active_at DESC, id
LIMIT sqlc.arg(max_rows);

-- name: EndSession :execrows
DELETE FROM sessions WHERE id = $1 AND user_id = $2;

-- name: EndOtherSessions :exec
DELETE FROM sessions WHERE user_id = $1 AND token_hash <> sqlc.arg(current_hash)::bytea;

-- name: TouchSession :exec
UPDATE sessions SET last_active_at = now() WHERE token_hash = $1;

-- name: GetSession :one
SELECT u.id, (s.last_active_at < sqlc.arg(active_before)::timestamptz)::boolean AS is_stale
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = sqlc.arg(token_hash) AND s.expires_at > now() AND NOT u.is_blocked;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at, device_name)
VALUES ($1, $2, $3, sqlc.narg(device_name));

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE user_id = $1 AND expires_at <= now();

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = $1;

-- name: CountCategories :one
SELECT count(*) FROM categories WHERE id = ANY (sqlc.arg(ids)::smallint[]);

-- name: DeleteUserCategories :exec
DELETE FROM user_categories WHERE user_id = $1;

-- name: AddUserCategories :exec
INSERT INTO user_categories (user_id, category_id)
SELECT sqlc.arg(user_id), unnest(sqlc.arg(ids)::smallint[]);

-- name: ListUsers :many
SELECT u.id, u.email, u.display_name, u.is_blocked, u.created_at, u.email_confirmed_at, c.id AS channel_id,
       ARRAY(SELECT r.role_code FROM user_roles r WHERE r.user_id = u.id ORDER BY r.role_code)::text[] AS roles
FROM users u
LEFT JOIN channels c ON c.owner_id = u.id
WHERE (sqlc.arg(pattern)::text = '' OR u.email ILIKE sqlc.arg(pattern) OR u.display_name ILIKE sqlc.arg(pattern))
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (u.created_at, u.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY u.created_at DESC, u.id DESC
LIMIT sqlc.arg(max_rows);

-- name: SetBlocked :exec
UPDATE users SET is_blocked = $2 WHERE id = $1;

-- name: LockAdminChanges :exec
SELECT pg_advisory_xact_lock(hashtext('identity.admins'));

-- name: CountActiveAdmins :one
SELECT count(*)
FROM user_roles r
JOIN users u ON u.id = r.user_id
WHERE r.role_code = 'admin' AND NOT u.is_blocked;

-- name: AddAuditEntry :exec
INSERT INTO audit_log (actor_id, action, target_type, target_id, details)
VALUES (sqlc.narg(actor_id), sqlc.arg(action), sqlc.arg(target_type), sqlc.arg(target_id), sqlc.arg(details));
