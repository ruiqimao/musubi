package core

import (
	"context"
	"database/sql"
	"errors"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func (s *Service) GetSeries(ctx context.Context, id string) (*musubiv1.SeriesDetails, error) {
	var details *musubiv1.SeriesDetails
	row, err := s.db.Queries().GetSeries(ctx, id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		details, err = s.fetchSeries(ctx, id)
	case err != nil:
		return nil, err
	default:
		if err := s.checkExposed(ctx, row.SourceID, row.CatalogUpstreamID); err != nil {
			return nil, err
		}
		details, err = s.loadSeries(ctx, row)
	}
	if err != nil {
		return nil, err
	}
	if err := s.addChapterStates(ctx, details); err != nil {
		return nil, err
	}
	return details, nil
}

func (s *Service) RefreshSeries(ctx context.Context, id string) (*musubiv1.SeriesDetails, error) {
	details, err := s.fetchSeries(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.addChapterStates(ctx, details); err != nil {
		return nil, err
	}
	return details, nil
}

// fetchSeries loads a series and its chapters from its source and stores them.
func (s *Service) fetchSeries(ctx context.Context, id string) (*musubiv1.SeriesDetails, error) {
	up, err := s.db.Queries().LookupUpstreamID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && up.Kind != db.KindSeries) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	src, ok := s.registry.Get(up.SourceID)
	if !ok {
		return nil, ErrNotFound
	}
	series, chapters, err := src.GetSeries(ctx, up.UpstreamID)
	if err != nil {
		return nil, mapSourceError(err)
	}
	details := &musubiv1.SeriesDetails{}
	var notify bool
	err = s.db.Tx(ctx, func(tx *db.Tx) error {
		var changed bool
		details.Series, details.Chapters, changed, err = storeSeries(ctx, tx, up.SourceID, id, series, chapters)
		if err != nil || !changed {
			return err
		}
		_, err := tx.GetLibraryEntry(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		notify = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if notify {
		s.hub.Notify()
	}
	if err := s.checkExposed(ctx, up.SourceID, series.GetCatalogId()); err != nil {
		return nil, err
	}
	return details, nil
}

func (s *Service) loadSeries(ctx context.Context, row dbgen.Series) (*musubiv1.SeriesDetails, error) {
	details := &musubiv1.SeriesDetails{Series: &musubiv1.Series{}}
	if err := proto.Unmarshal(row.Data, details.Series); err != nil {
		return nil, err
	}
	rows, err := s.db.Queries().ListChapters(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		c, err := loadChapter(r)
		if err != nil {
			return nil, err
		}
		details.Chapters = append(details.Chapters, c)
	}
	return details, nil
}

func (s *Service) addChapterStates(ctx context.Context, details *musubiv1.SeriesDetails) error {
	rows, err := s.db.Queries().ListSeriesChapterStates(ctx, details.GetSeries().GetId())
	if err != nil {
		return err
	}
	for _, r := range rows {
		details.ChapterStates = append(details.ChapterStates, toChapterState(r))
	}
	return nil
}

func (s *Service) checkExposed(ctx context.Context, sourceID, catalogUpstreamID string) error {
	ok, err := s.db.Queries().IsCatalogExposed(ctx, dbgen.IsCatalogExposedParams{
		SourceID:   sourceID,
		UpstreamID: catalogUpstreamID,
	})
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (s *Service) GetChapter(ctx context.Context, id string) (*musubiv1.Chapter, *musubiv1.ChapterState, error) {
	row, _, err := s.resolveChapter(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	c, err := loadChapter(row)
	if err != nil {
		return nil, nil, err
	}
	st, err := s.db.Queries().GetChapterState(ctx, row.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return c, toChapterState(st), nil
}

func (s *Service) ListPages(ctx context.Context, chapterID string) ([]*musubiv1.Page, error) {
	_, _, pages, err := s.fetchChapterPages(ctx, chapterID)
	return pages, err
}

// fetchChapterPages returns a chapter's source, its upstream pages, and the
// same pages mapped to local /images/<id> paths.
func (s *Service) fetchChapterPages(ctx context.Context, chapterID string) (source.Source, []*musubiv1.Page, []*musubiv1.Page, error) {
	row, series, err := s.resolveChapter(ctx, chapterID)
	if err != nil {
		return nil, nil, nil, err
	}
	up, err := s.db.Queries().LookupUpstreamID(ctx, row.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	src, ok := s.registry.Get(series.SourceID)
	if !ok {
		return nil, nil, nil, ErrNotFound
	}
	upstream, err := src.ListPages(ctx, up.UpstreamID)
	if err != nil {
		return nil, nil, nil, mapSourceError(err)
	}
	local := make([]*musubiv1.Page, len(upstream))
	err = s.db.Tx(ctx, func(tx *db.Tx) error {
		for i, p := range upstream {
			img, err := registerImage(ctx, tx, series.SourceID, p.GetImage())
			if err != nil {
				return err
			}
			local[i] = &musubiv1.Page{Image: img}
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return src, upstream, local, nil
}

func (s *Service) resolveChapter(ctx context.Context, id string) (dbgen.Chapter, dbgen.Series, error) {
	q := s.db.Queries()
	row, err := q.GetChapter(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return row, dbgen.Series{}, ErrNotFound
	}
	if err != nil {
		return row, dbgen.Series{}, err
	}
	series, err := q.GetSeries(ctx, row.SeriesID)
	if err != nil {
		return row, series, err
	}
	if err := s.checkExposed(ctx, series.SourceID, series.CatalogUpstreamID); err != nil {
		return row, series, err
	}
	return row, series, nil
}
