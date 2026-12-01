package core

import (
	"context"
	"database/sql"
	"errors"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
)

func (s *Service) SetChapterProgress(ctx context.Context, chapterID string, pageIndex uint32) (*musubiv1.ChapterState, error) {
	now := time.Now().Unix()
	states, err := s.updateChapterStates(ctx, []string{chapterID}, func(st *dbgen.ChapterState) {
		st.LastPageIndex = int64(pageIndex)
		st.LastReadAt = now
	})
	if err != nil {
		return nil, err
	}
	if err := s.db.Queries().PutHistory(ctx, dbgen.PutHistoryParams{
		ChapterID: chapterID,
		ReadAt:    now,
	}); err != nil {
		return nil, err
	}
	return states[0], nil
}

func (s *Service) SetChaptersRead(ctx context.Context, chapterIDs []string, read bool) ([]*musubiv1.ChapterState, error) {
	return s.updateChapterStates(ctx, chapterIDs, markRead(read))
}

func (s *Service) SetSeriesRead(ctx context.Context, seriesID string, read bool) ([]*musubiv1.ChapterState, error) {
	details, err := s.GetSeries(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(details.GetChapters()))
	for i, c := range details.GetChapters() {
		ids[i] = c.GetId()
	}
	return s.updateChapterStates(ctx, ids, markRead(read))
}

func (s *Service) SetChaptersBookmarked(ctx context.Context, chapterIDs []string, bookmarked bool) ([]*musubiv1.ChapterState, error) {
	return s.updateChapterStates(ctx, chapterIDs, func(st *dbgen.ChapterState) {
		st.Bookmarked = bookmarked
	})
}

func markRead(read bool) func(*dbgen.ChapterState) {
	return func(st *dbgen.ChapterState) {
		st.Read = read
		if !read {
			st.LastPageIndex = 0
		}
	}
}

func (s *Service) updateChapterStates(ctx context.Context, chapterIDs []string, fn func(*dbgen.ChapterState)) ([]*musubiv1.ChapterState, error) {
	for _, id := range chapterIDs {
		if _, _, err := s.resolveChapter(ctx, id); err != nil {
			return nil, err
		}
	}
	states := make([]*musubiv1.ChapterState, len(chapterIDs))
	var changed bool
	err := s.db.Tx(ctx, func(tx *db.Tx) error {
		for i, id := range chapterIDs {
			old, err := tx.GetChapterState(ctx, id)
			if errors.Is(err, sql.ErrNoRows) {
				old = dbgen.ChapterState{ChapterID: id}
			} else if err != nil {
				return err
			}
			st := old
			fn(&st)
			if st != old {
				if st.Seq, err = tx.NextSeq(ctx); err != nil {
					return err
				}
				if err := tx.UpsertChapterState(ctx, dbgen.UpsertChapterStateParams(st)); err != nil {
					return err
				}
				changed = true
			}
			states[i] = toChapterState(st)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if changed {
		s.hub.Notify()
	}
	return states, nil
}
