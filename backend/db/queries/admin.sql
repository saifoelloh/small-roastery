-- name: CreateAdminUser :one
INSERT INTO admin_users (email, password_hash) VALUES ($1, $2)
RETURNING id, email, password_hash, created_at, password_changed_at;

-- name: GetAdminByEmail :one
SELECT id, email, password_hash, created_at, password_changed_at FROM admin_users WHERE email = $1;

-- name: UpdateAdminPassword :execrows
UPDATE admin_users SET password_hash = $2, password_changed_at = $3 WHERE id = $1;

-- name: CreateSession :one
INSERT INTO admin_sessions (admin_id, token_hash, csrf_token, created_at, expires_at, last_seen_at)
VALUES ($1, $2, $3, $4, $5, $4)
RETURNING id;

-- name: GetSessionByTokenHash :one
SELECT s.id AS session_id, s.csrf_token, s.expires_at, a.id AS admin_id, a.email
FROM admin_sessions s
JOIN admin_users a ON a.id = s.admin_id
WHERE s.token_hash = $1;

-- name: DeleteSessionByTokenHash :exec
DELETE FROM admin_sessions WHERE token_hash = $1;

-- name: DeleteSessionsByAdmin :exec
DELETE FROM admin_sessions WHERE admin_id = $1;

-- name: DeleteExpiredSessions :execrows
DELETE FROM admin_sessions WHERE expires_at <= $1;
