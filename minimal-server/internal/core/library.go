package core

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
)

func (s *Service) SetInLibrary(ctx context.Context, seriesID string, inLibrary bool) error {
	if inLibrary {
		if _, err := s.GetSeries(ctx, seriesID); err != nil {
			return err
		}
	}
	var changed bool
	err := s.db.Tx(ctx, func(tx *db.Tx) error {
		var err error
		if inLibrary {
			changed, err = addToLibrary(ctx, tx, seriesID)
			return err
		}
		changed, err = removeFromLibrary(ctx, tx, seriesID)
		return err
	})
	if err != nil {
		return err
	}
	if changed {
		s.hub.Notify()
	}
	return nil
}

func addToLibrary(ctx context.Context, tx *db.Tx, seriesID string) (bool, error) {
	_, err := tx.GetLibraryEntry(ctx, seriesID)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	seq, err := tx.NextSeq(ctx)
	if err != nil {
		return false, err
	}
	if err := tx.InsertLibraryEntry(ctx, dbgen.InsertLibraryEntryParams{
		SeriesID: seriesID,
		AddedAt:  time.Now().Unix(),
		AddedSeq: seq,
		Seq:      seq,
	}); err != nil {
		return false, err
	}
	if err := tx.DeleteTombstone(ctx, seriesID); err != nil {
		return false, err
	}
	return true, nil
}

func removeFromLibrary(ctx context.Context, tx *db.Tx, seriesID string) (bool, error) {
	n, err := tx.DeleteLibraryEntry(ctx, seriesID)
	if err != nil || n == 0 {
		return false, err
	}
	seq, err := tx.NextSeq(ctx)
	if err != nil {
		return false, err
	}
	if err := tx.PutTombstone(ctx, db.TombstoneSeries, seriesID, "", seq); err != nil {
		return false, err
	}
	return true, nil
}

func touchLibraryEntry(ctx context.Context, tx *db.Tx, seriesID string) error {
	seq, err := tx.NextSeq(ctx)
	if err != nil {
		return err
	}
	return tx.TouchLibraryEntry(ctx, dbgen.TouchLibraryEntryParams{
		Seq:      seq,
		SeriesID: seriesID,
	})
}
