-- name: GetLibraryEntry :one
SELECT * FROM library_entries WHERE series_id = ?;

-- name: InsertLibraryEntry :exec
INSERT INTO library_entries (series_id, added_at, added_seq, seq) VALUES (?, ?, ?, ?);

-- name: DeleteLibraryEntry :execrows
DELETE FROM library_entries WHERE series_id = ?;

-- name: TouchLibraryEntry :exec
UPDATE library_entries SET seq = ? WHERE series_id = ?;
