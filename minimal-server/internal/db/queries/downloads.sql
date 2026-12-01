-- name: CreateDownloadToken :exec
INSERT INTO download_tokens (token_hash, chapter_id, expires_at) VALUES (?, ?, ?);

-- name: GetDownloadToken :one
SELECT * FROM download_tokens WHERE token_hash = ? AND expires_at > ?;

-- name: DeleteExpiredDownloadTokens :exec
DELETE FROM download_tokens WHERE expires_at <= ?;

-- name: ListDownloadChapterIDs :many
SELECT DISTINCT chapter_id FROM download_tokens;
