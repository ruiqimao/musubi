-- name: GetSyncState :one
SELECT epoch, seq, min_seq FROM sync_state WHERE id = 1;

-- name: NextSeq :one
UPDATE sync_state SET seq = seq + 1 WHERE id = 1 RETURNING seq;

-- name: RaiseMinSeq :exec
UPDATE sync_state SET min_seq = MAX(min_seq, ?) WHERE id = 1;

-- name: PutTombstone :exec
INSERT INTO tombstones (id, kind, series_id, seq) VALUES (?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, series_id = excluded.series_id, seq = excluded.seq;

-- name: DeleteTombstone :exec
DELETE FROM tombstones WHERE id = ?;

-- name: TombstoneCutoffSeq :one
SELECT seq FROM tombstones ORDER BY seq DESC LIMIT 1 OFFSET sqlc.arg(keep);

-- name: DeleteTombstonesThrough :exec
DELETE FROM tombstones WHERE seq <= ?;

-- name: ListChangeSeqs :many
-- The seqs of changes after a state, in order. Rows of series that entered the
-- library after the state are left out; Sync sends those series whole.
SELECT seq FROM (
	SELECT k.seq FROM catalogs k
	UNION ALL SELECT r.seq FROM library_refresh r
	UNION ALL SELECT g.seq FROM categories g
	UNION ALL SELECT le.seq FROM library_entries le
	UNION ALL SELECT le.added_seq FROM library_entries le WHERE le.added_seq != le.seq
	UNION ALL SELECT t.seq FROM tombstones t
		WHERE t.kind != 'chapter' AND t.seq > sqlc.arg(after) AND sqlc.arg(after) > 0
	UNION ALL SELECT s.seq FROM series s JOIN library_entries e ON e.series_id = s.id
		WHERE e.added_seq <= sqlc.arg(after)
	UNION ALL SELECT c.seq FROM chapters c JOIN library_entries e ON e.series_id = c.series_id
		WHERE e.added_seq <= sqlc.arg(after)
	UNION ALL SELECT t.seq FROM tombstones t JOIN library_entries e ON e.series_id = t.series_id
		WHERE t.kind = 'chapter' AND e.added_seq <= sqlc.arg(after)
	UNION ALL SELECT cs.seq FROM chapter_states cs JOIN chapters c ON c.id = cs.chapter_id
		JOIN library_entries e ON e.series_id = c.series_id
		WHERE e.added_seq <= sqlc.arg(after)
)
WHERE seq > sqlc.arg(after)
ORDER BY seq
LIMIT sqlc.arg(limit);

-- name: SyncCatalogs :many
SELECT * FROM catalogs WHERE seq > sqlc.arg(after) AND seq <= sqlc.arg(through) ORDER BY seq;

-- name: SyncCategories :many
SELECT * FROM categories WHERE seq > sqlc.arg(after) AND seq <= sqlc.arg(through) ORDER BY seq;

-- name: SyncLibraryEntries :many
SELECT * FROM library_entries
WHERE (seq > sqlc.arg(after) AND seq <= sqlc.arg(through))
	OR (added_seq > sqlc.arg(after) AND added_seq <= sqlc.arg(through))
ORDER BY seq;

-- name: SyncSeries :many
SELECT s.* FROM series s JOIN library_entries e ON e.series_id = s.id
WHERE e.added_seq <= sqlc.arg(after) AND s.seq > sqlc.arg(after) AND s.seq <= sqlc.arg(through)
ORDER BY s.seq;

-- name: SyncChapters :many
SELECT c.* FROM chapters c JOIN library_entries e ON e.series_id = c.series_id
WHERE e.added_seq <= sqlc.arg(after) AND c.seq > sqlc.arg(after) AND c.seq <= sqlc.arg(through)
ORDER BY c.seq;

-- name: SyncChapterStates :many
SELECT cs.* FROM chapter_states cs JOIN chapters c ON c.id = cs.chapter_id
JOIN library_entries e ON e.series_id = c.series_id
WHERE e.added_seq <= sqlc.arg(after) AND cs.seq > sqlc.arg(after) AND cs.seq <= sqlc.arg(through)
ORDER BY cs.seq;

-- name: SyncTombstones :many
SELECT t.id, t.kind FROM tombstones t
LEFT JOIN library_entries e ON t.kind = 'chapter' AND e.series_id = t.series_id
WHERE t.seq > sqlc.arg(after) AND t.seq <= sqlc.arg(through)
	AND (t.kind != 'chapter' OR e.added_seq <= sqlc.arg(after))
ORDER BY t.seq;
