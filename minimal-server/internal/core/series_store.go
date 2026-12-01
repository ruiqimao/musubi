package core

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// storeSeries saves a series and its chapters under local IDs and tombstones
// chapters the source no longer lists. It reports whether any stored row changed.
func storeSeries(ctx context.Context, tx *db.Tx, sourceID, seriesID string, upstream *musubiv1.Series, upstreamChapters []*musubiv1.Chapter) (*musubiv1.Series, []*musubiv1.Chapter, bool, error) {
	s, seriesChanged, err := upsertSeries(ctx, tx, sourceID, seriesID, upstream)
	if err != nil {
		return nil, nil, false, err
	}
	chapters, chaptersChanged, err := upsertChapters(ctx, tx, sourceID, seriesID, upstreamChapters)
	if err != nil {
		return nil, nil, false, err
	}
	return s, chapters, seriesChanged || chaptersChanged, nil
}

func upsertSeries(ctx context.Context, tx *db.Tx, sourceID, seriesID string, upstream *musubiv1.Series) (*musubiv1.Series, bool, error) {
	s := proto.CloneOf(upstream)
	s.Id = proto.String(seriesID)
	catalogID, err := tx.LocalID(ctx, sourceID, db.KindCatalog, upstream.GetCatalogId())
	if err != nil {
		return nil, false, err
	}
	s.CatalogId = proto.String(catalogID)
	if s.Cover, err = registerImage(ctx, tx, sourceID, s.GetCover()); err != nil {
		return nil, false, err
	}
	data, err := proto.MarshalOptions{Deterministic: true}.Marshal(s)
	if err != nil {
		return nil, false, err
	}
	old, err := tx.GetSeries(ctx, seriesID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	if err == nil && bytes.Equal(old.Data, data) && old.CatalogUpstreamID == upstream.GetCatalogId() {
		return s, false, nil
	}
	seq, err := tx.NextSeq(ctx)
	if err != nil {
		return nil, false, err
	}
	err = tx.UpsertSeries(ctx, dbgen.UpsertSeriesParams{
		ID:                seriesID,
		SourceID:          sourceID,
		CatalogUpstreamID: upstream.GetCatalogId(),
		Data:              data,
		Seq:               seq,
	})
	return s, true, err
}

func upsertChapters(ctx context.Context, tx *db.Tx, sourceID, seriesID string, upstreamChapters []*musubiv1.Chapter) ([]*musubiv1.Chapter, bool, error) {
	existing, err := tx.ListChapters(ctx, seriesID)
	if err != nil {
		return nil, false, err
	}
	stale := make(map[string]dbgen.Chapter, len(existing))
	for _, c := range existing {
		stale[c.ID] = c
	}

	now := time.Now().Unix()
	changed := false
	chapters := make([]*musubiv1.Chapter, len(upstreamChapters))
	for i, uc := range upstreamChapters {
		c := proto.CloneOf(uc)
		id, err := tx.LocalID(ctx, sourceID, db.KindChapter, uc.GetId())
		if err != nil {
			return nil, false, err
		}
		c.Id = proto.String(id)
		c.SeriesId = proto.String(seriesID)
		c.AddedAt = nil
		data, err := proto.MarshalOptions{Deterministic: true}.Marshal(c)
		if err != nil {
			return nil, false, err
		}
		prev, seen := stale[id]
		addedAt := now
		if seen {
			addedAt = prev.AddedAt
		}
		delete(stale, id)
		if !seen || !bytes.Equal(prev.Data, data) {
			seq, err := tx.NextSeq(ctx)
			if err != nil {
				return nil, false, err
			}
			if err := tx.UpsertChapter(ctx, dbgen.UpsertChapterParams{
				ID: id, SeriesID: seriesID, SortKey: c.GetSortKey(), AddedAt: addedAt, Data: data, Seq: seq,
			}); err != nil {
				return nil, false, err
			}
			if err := tx.DeleteTombstone(ctx, id); err != nil {
				return nil, false, err
			}
			changed = true
		}
		c.AddedAt = timestamppb.New(time.Unix(addedAt, 0))
		chapters[i] = c
	}

	for id := range stale {
		seq, err := tx.NextSeq(ctx)
		if err != nil {
			return nil, false, err
		}
		if err := tx.DeleteChapter(ctx, id); err != nil {
			return nil, false, err
		}
		if err := tx.PutTombstone(ctx, db.TombstoneChapter, id, seriesID, seq); err != nil {
			return nil, false, err
		}
		changed = true
	}
	return chapters, changed, nil
}

func loadChapter(row dbgen.Chapter) (*musubiv1.Chapter, error) {
	c := &musubiv1.Chapter{}
	if err := proto.Unmarshal(row.Data, c); err != nil {
		return nil, err
	}
	c.AddedAt = timestamppb.New(time.Unix(row.AddedAt, 0))
	return c, nil
}

func toChapterState(row dbgen.ChapterState) *musubiv1.ChapterState {
	st := &musubiv1.ChapterState{
		ChapterId:     proto.String(row.ChapterID),
		Read:          proto.Bool(row.Read),
		Bookmarked:    proto.Bool(row.Bookmarked),
		LastPageIndex: proto.Uint32(uint32(row.LastPageIndex)),
	}
	if row.LastReadAt != 0 {
		st.LastReadAt = timestamppb.New(time.Unix(row.LastReadAt, 0))
	}
	return st
}
