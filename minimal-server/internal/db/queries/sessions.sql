-- name: GetPasswordHashDigest :one
SELECT password_hash_digest FROM auth_state WHERE id = 1;

-- name: SetPasswordHashDigest :exec
UPDATE auth_state SET password_hash_digest = ? WHERE id = 1;

-- name: CreateSession :exec
INSERT INTO sessions (id, expires_at, refresh_hash) VALUES (?, ?, ?);

-- name: CreateAccessToken :exec
INSERT INTO access_tokens (hash, session_id, expires_at) VALUES (?, ?, ?);

-- name: GetSessionByRefreshHash :one
SELECT * FROM sessions WHERE refresh_hash = sqlc.arg(hash) OR previous_refresh_hash = sqlc.arg(hash);

-- name: RotateSession :exec
UPDATE sessions
SET refresh_hash = ?, previous_refresh_hash = ?, pending_access_hash = ?, expires_at = ?
WHERE id = ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = ?;

-- name: DeleteAllSessions :exec
DELETE FROM sessions;

-- name: DeleteAccessToken :exec
DELETE FROM access_tokens WHERE hash = ?;

-- name: GetAccessTokenSession :one
SELECT s.id, s.pending_access_hash
FROM access_tokens a
JOIN sessions s ON s.id = a.session_id
WHERE a.hash = sqlc.arg(hash) AND a.expires_at > sqlc.arg(now) AND s.expires_at > sqlc.arg(now);

-- name: ConfirmSession :exec
UPDATE sessions SET pending_access_hash = NULL WHERE id = ? AND pending_access_hash = ?;

-- name: DeleteExpiredAccessTokens :exec
DELETE FROM access_tokens WHERE expires_at <= ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= ?;
