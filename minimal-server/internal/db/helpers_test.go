package db

import (
	"fmt"
	"path/filepath"
	"testing"
)

func openTestDB(t *testing.T) *Database {
	t.Helper()
	d, err := Open(t.Context(), filepath.Join(t.TempDir(), "musubi.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestLocalIDStableAndScoped(t *testing.T) {
	d := openTestDB(t)
	ctx := t.Context()

	var id1, id2, otherSource, otherKind string
	err := d.Tx(ctx, func(tx *Tx) error {
		var err error
		if id1, err = tx.LocalID(ctx, "s1", KindSeries, "up-1"); err != nil {
			return err
		}
		if id2, err = tx.LocalID(ctx, "s1", KindSeries, "up-1"); err != nil {
			return err
		}
		if otherSource, err = tx.LocalID(ctx, "s2", KindSeries, "up-1"); err != nil {
			return err
		}
		otherKind, err = tx.LocalID(ctx, "s1", KindChapter, "up-1")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if id1 == "" || id1 != id2 {
		t.Fatalf("LocalID not stable: %q vs %q", id1, id2)
	}
	if id1 == otherSource || id1 == otherKind {
		t.Fatalf("LocalID collided across source/kind: %q, %q, %q", id1, otherSource, otherKind)
	}
}

func TestTrimTombstonesHysteresisAndMinSeq(t *testing.T) {
	d := openTestDB(t)
	ctx := t.Context()

	// Insert 9 tombstones (seq 1..9) with cap 8 -> trims 25% past cap down to 6 rows (drops seq 1..3).
	err := d.Tx(ctx, func(tx *Tx) error {
		for i := 1; i <= 9; i++ {
			seq, err := tx.NextSeq(ctx)
			if err != nil {
				return err
			}
			if err := tx.PutTombstone(ctx, TombstoneCategory, fmt.Sprintf("cat-%d", i), "", seq); err != nil {
				return err
			}
		}
		return tx.TrimTombstones(ctx, 8)
	})
	if err != nil {
		t.Fatal(err)
	}

	st, err := d.Queries().GetSyncState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.MinSeq != 3 {
		t.Fatalf("min_seq = %d, want 3", st.MinSeq)
	}

	// Trimming again at 6 rows (below cap 8) must be a no-op.
	if err := d.Tx(ctx, func(tx *Tx) error { return tx.TrimTombstones(ctx, 8) }); err != nil {
		t.Fatal(err)
	}
	st, err = d.Queries().GetSyncState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.MinSeq != 3 {
		t.Fatalf("min_seq changed on no-op trim: %d, want 3", st.MinSeq)
	}
}

func TestTombstoneCheckConstraint(t *testing.T) {
	d := openTestDB(t)
	ctx := t.Context()

	// Chapter tombstone without series_id must fail CHECK constraint.
	err := d.Tx(ctx, func(tx *Tx) error {
		return tx.PutTombstone(ctx, TombstoneChapter, "ch-1", "", 1)
	})
	if err == nil {
		t.Fatal("expected CHECK constraint error for chapter tombstone without series_id")
	}

	// Non-chapter tombstone with series_id must fail CHECK constraint.
	err = d.Tx(ctx, func(tx *Tx) error {
		return tx.PutTombstone(ctx, TombstoneCategory, "cat-1", "ser-1", 1)
	})
	if err == nil {
		t.Fatal("expected CHECK constraint error for category tombstone with series_id")
	}
}
