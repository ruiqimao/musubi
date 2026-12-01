package db

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
)

// Kinds of removed resources recorded in tombstones.
const (
	TombstoneCatalog  = "catalog"
	TombstoneCategory = "category"
	TombstoneSeries   = "series"
	TombstoneChapter  = "chapter"
)

// PutTombstone records a removal for Sync.
func (tx *Tx) PutTombstone(ctx context.Context, kind, id, seriesID string, seq int64) error {
	return tx.Queries.PutTombstone(ctx, dbgen.PutTombstoneParams{
		ID:       id,
		Kind:     kind,
		SeriesID: seriesID,
		Seq:      seq,
	})
}

// TrimTombstones drops oldest tombstones when count exceeds maxTombstones
// (trimming back to 75% for hysteresis) and raises sync_state.min_seq.
func (tx *Tx) TrimTombstones(ctx context.Context, maxTombstones int) error {
	cutoff, err := tx.TombstoneCutoffSeq(ctx, int64(maxTombstones))
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if keep := maxTombstones - maxTombstones/4; keep < maxTombstones {
		cutoff, err = tx.TombstoneCutoffSeq(ctx, int64(keep))
		if err != nil {
			return err
		}
	}
	if err := tx.DeleteTombstonesThrough(ctx, cutoff); err != nil {
		return err
	}
	return tx.RaiseMinSeq(ctx, cutoff)
}
