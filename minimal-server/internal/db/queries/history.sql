-- name: PutHistory :exec
INSERT INTO history (chapter_id, read_at) VALUES (?, ?)
ON CONFLICT (chapter_id) DO UPDATE SET read_at = excluded.read_at;

-- name: ListHistory :many
SELECT h.chapter_id, h.read_at, c.data AS chapter_data, s.data AS series_data
FROM history h
JOIN chapters c ON c.id = h.chapter_id
JOIN series s ON s.id = c.series_id
WHERE h.read_at < sqlc.arg(before_read_at)
	OR (h.read_at = sqlc.arg(before_read_at) AND h.chapter_id < sqlc.arg(before_chapter_id))
ORDER BY h.read_at DESC, h.chapter_id DESC
LIMIT sqlc.arg(limit);

-- name: DeleteHistoryEntry :exec
DELETE FROM history WHERE chapter_id = ?;

-- name: ClearHistory :exec
DELETE FROM history;
