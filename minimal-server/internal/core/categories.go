package core

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"

	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
)

func (s *Service) CreateCategory(ctx context.Context, rawName string) error {
	name, err := parseCategoryName(rawName)
	if err != nil {
		return err
	}
	err = s.db.Tx(ctx, func(tx *db.Tx) error {
		order, err := tx.NextCategorySortOrder(ctx)
		if err != nil {
			return err
		}
		seq, err := tx.NextSeq(ctx)
		if err != nil {
			return err
		}
		return tx.InsertCategory(ctx, dbgen.InsertCategoryParams{
			ID:        rand.Text(),
			Name:      name,
			SortOrder: order,
			Seq:       seq,
		})
	})
	if err != nil {
		return err
	}
	s.hub.Notify()
	return nil
}

func (s *Service) RenameCategory(ctx context.Context, id, rawName string) error {
	name, err := parseCategoryName(rawName)
	if err != nil {
		return err
	}
	err = s.db.Tx(ctx, func(tx *db.Tx) error {
		if err := requireCategory(ctx, tx, id); err != nil {
			return err
		}
		seq, err := tx.NextSeq(ctx)
		if err != nil {
			return err
		}
		return tx.RenameCategory(ctx, dbgen.RenameCategoryParams{
			Name: name,
			Seq:  seq,
			ID:   id,
		})
	})
	if err != nil {
		return err
	}
	s.hub.Notify()
	return nil
}

func (s *Service) DeleteCategory(ctx context.Context, id string) error {
	err := s.db.Tx(ctx, func(tx *db.Tx) error {
		if err := requireCategory(ctx, tx, id); err != nil {
			return err
		}
		seriesIDs, err := tx.ListCategorySeries(ctx, id)
		if err != nil {
			return err
		}
		for _, seriesID := range seriesIDs {
			if err := touchLibraryEntry(ctx, tx, seriesID); err != nil {
				return err
			}
		}
		seq, err := tx.NextSeq(ctx)
		if err != nil {
			return err
		}
		if err := tx.DeleteCategory(ctx, id); err != nil {
			return err
		}
		return tx.PutTombstone(ctx, db.TombstoneCategory, id, "", seq)
	})
	if err != nil {
		return err
	}
	s.hub.Notify()
	return nil
}

func requireCategory(ctx context.Context, tx *db.Tx, id string) error {
	_, err := tx.GetCategory(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func parseCategoryName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", ErrInvalidArgument
	}
	return name, nil
}

func (s *Service) ReorderCategories(ctx context.Context, categoryIDs []string) error {
	var changed bool
	err := s.db.Tx(ctx, func(tx *db.Tx) error {
		cats, err := tx.ListCategories(ctx)
		if err != nil {
			return err
		}
		byID := make(map[string]dbgen.Category, len(cats))
		for _, c := range cats {
			byID[c.ID] = c
		}
		order := make([]dbgen.Category, 0, len(cats))
		listed := make(map[string]bool, len(categoryIDs))
		for _, id := range categoryIDs {
			c, ok := byID[id]
			if !ok {
				return ErrInvalidArgument
			}
			if !listed[id] {
				listed[id] = true
				order = append(order, c)
			}
		}
		for _, c := range cats {
			if !listed[c.ID] {
				order = append(order, c)
			}
		}
		for i, c := range order {
			if c.SortOrder == int64(i) {
				continue
			}
			seq, err := tx.NextSeq(ctx)
			if err != nil {
				return err
			}
			if err := tx.SetCategorySortOrder(ctx, dbgen.SetCategorySortOrderParams{
				SortOrder: int64(i),
				Seq:       seq,
				ID:        c.ID,
			}); err != nil {
				return err
			}
			changed = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	if changed {
		s.hub.Notify()
	}
	return nil
}

func (s *Service) SetCategoryMembership(ctx context.Context, categoryID string, seriesIDs []string, inCategory bool) error {
	var changed bool
	err := s.db.Tx(ctx, func(tx *db.Tx) error {
		if err := requireCategory(ctx, tx, categoryID); err != nil {
			return err
		}
		for _, seriesID := range seriesIDs {
			_, err := tx.GetLibraryEntry(ctx, seriesID)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrFailedPrecondition
			}
			if err != nil {
				return err
			}
		}
		for _, seriesID := range seriesIDs {
			var n int64
			var err error
			if inCategory {
				n, err = tx.AddEntryCategory(ctx, dbgen.AddEntryCategoryParams{SeriesID: seriesID, CategoryID: categoryID})
			} else {
				n, err = tx.RemoveEntryCategory(ctx, dbgen.RemoveEntryCategoryParams{SeriesID: seriesID, CategoryID: categoryID})
			}
			if err != nil {
				return err
			}
			if n > 0 {
				if err := touchLibraryEntry(ctx, tx, seriesID); err != nil {
					return err
				}
				changed = true
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if changed {
		s.hub.Notify()
	}
	return nil
}
