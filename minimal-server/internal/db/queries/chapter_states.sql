-- name: GetChapterState :one
SELECT * FROM chapter_states WHERE chapter_id = ?;

-- name: UpsertChapterState :exec
INSERT INTO chapter_states (chapter_id, read, bookmarked, last_page_index, last_read_at, seq) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (chapter_id) DO UPDATE SET read = excluded.read, bookmarked = excluded.bookmarked,
	last_page_index = excluded.last_page_index, last_read_at = excluded.last_read_at, seq = excluded.seq;

-- name: ListSeriesChapterStates :many
SELECT cs.* FROM chapter_states cs JOIN chapters c ON c.id = cs.chapter_id
WHERE c.series_id = ? ORDER BY c.sort_key, c.id;
