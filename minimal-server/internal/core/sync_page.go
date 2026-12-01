package core

import (
	"context"
	"strconv"
	"strings"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// syncPage returns changes after since, cut after limit changes. Series that
// entered the library after since are sent whole, and categories/chapters that
// entries or states in this page refer to are included so every page can be
// applied on its own.
func syncPage(ctx context.Context, tx *db.Tx, st dbgen.GetSyncStateRow, since, limit int64) (*musubiv1.SyncResponse_Page, error) {
	seqs, err := tx.ListChangeSeqs(ctx, dbgen.ListChangeSeqsParams{After: since, Limit: limit + 1})
	if err != nil {
		return nil, err
	}
	cut, more := st.Seq, int64(len(seqs)) > limit
	if more {
		cut = seqs[limit-1]
	}
	b := &pageBuilder{
		ctx:        ctx,
		tx:         tx,
		since:      since,
		page:       &musubiv1.SyncResponse_Page{HasMore: proto.Bool(more), NewState: proto.String(formatSyncState(st.Epoch, cut))},
		categories: map[string]bool{},
		series:     map[string]bool{},
		chapters:   map[string]bool{},
	}
	return b.page, b.build(cut)
}

type pageBuilder struct {
	ctx   context.Context
	tx    *db.Tx
	since int64
	page  *musubiv1.SyncResponse_Page

	categories, series, chapters map[string]bool
}

func (b *pageBuilder) build(cut int64) error {
	ctx, tx, p := b.ctx, b.tx, b.page
	rng := dbgen.SyncCatalogsParams{After: b.since, Through: cut}

	catalogs, err := tx.SyncCatalogs(ctx, rng)
	if err != nil {
		return err
	}
	for _, r := range catalogs {
		c := &musubiv1.Catalog{}
		if err := proto.Unmarshal(r.Data, c); err != nil {
			return err
		}
		p.Catalogs = append(p.Catalogs, c)
	}

	refresh, err := tx.GetLibraryRefresh(ctx)
	if err != nil {
		return err
	}
	if b.since == 0 || (refresh.Seq > b.since && refresh.Seq <= cut) {
		p.LibraryRefresh = toLibraryRefresh(refresh)
	}

	categories, err := tx.SyncCategories(ctx, dbgen.SyncCategoriesParams(rng))
	if err != nil {
		return err
	}
	for _, r := range categories {
		b.addCategory(r)
	}

	series, err := tx.SyncSeries(ctx, dbgen.SyncSeriesParams(rng))
	if err != nil {
		return err
	}
	for _, r := range series {
		if err := b.addSeries(r); err != nil {
			return err
		}
	}

	entries, err := tx.SyncLibraryEntries(ctx, dbgen.SyncLibraryEntriesParams(rng))
	if err != nil {
		return err
	}
	for _, r := range entries {
		if err := b.addEntry(r); err != nil {
			return err
		}
	}

	chapters, err := tx.SyncChapters(ctx, dbgen.SyncChaptersParams(rng))
	if err != nil {
		return err
	}
	for _, r := range chapters {
		if err := b.addChapter(r); err != nil {
			return err
		}
	}

	states, err := tx.SyncChapterStates(ctx, dbgen.SyncChapterStatesParams(rng))
	if err != nil {
		return err
	}
	for _, r := range states {
		ch, err := tx.GetChapter(ctx, r.ChapterID)
		if err != nil {
			return err
		}
		if ch.Seq > b.since {
			if err := b.addChapter(ch); err != nil {
				return err
			}
		}
		p.ChapterStates = append(p.ChapterStates, toChapterState(r))
	}

	if b.since == 0 {
		return nil
	}
	tombstones, err := tx.SyncTombstones(ctx, dbgen.SyncTombstonesParams(rng))
	if err != nil {
		return err
	}
	for _, t := range tombstones {
		switch t.Kind {
		case db.TombstoneCatalog:
			p.RemovedCatalogIds = append(p.RemovedCatalogIds, t.ID)
		case db.TombstoneCategory:
			p.RemovedCategoryIds = append(p.RemovedCategoryIds, t.ID)
		case db.TombstoneSeries:
			p.RemovedSeriesIds = append(p.RemovedSeriesIds, t.ID)
		case db.TombstoneChapter:
			p.RemovedChapterIds = append(p.RemovedChapterIds, t.ID)
		}
	}
	return nil
}

func (b *pageBuilder) addCategory(r dbgen.Category) {
	if b.categories[r.ID] {
		return
	}
	b.categories[r.ID] = true
	b.page.Categories = append(b.page.Categories, &musubiv1.Category{
		Id:        proto.String(r.ID),
		Name:      proto.String(r.Name),
		SortOrder: proto.Int32(int32(r.SortOrder)),
	})
}

func (b *pageBuilder) addSeries(r dbgen.Series) error {
	if b.series[r.ID] {
		return nil
	}
	b.series[r.ID] = true
	s := &musubiv1.Series{}
	if err := proto.Unmarshal(r.Data, s); err != nil {
		return err
	}
	b.page.Series = append(b.page.Series, s)
	return nil
}

func (b *pageBuilder) addChapter(r dbgen.Chapter) error {
	if b.chapters[r.ID] {
		return nil
	}
	b.chapters[r.ID] = true
	c, err := loadChapter(r)
	if err != nil {
		return err
	}
	b.page.Chapters = append(b.page.Chapters, c)
	return nil
}

func (b *pageBuilder) addEntry(r dbgen.LibraryEntry) error {
	ctx, tx := b.ctx, b.tx
	ids, err := tx.ListEntryCategoryIDs(ctx, r.SeriesID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		c, err := tx.GetCategory(ctx, id)
		if err != nil {
			return err
		}
		if c.Seq > b.since {
			b.addCategory(c)
		}
	}
	b.page.LibraryEntries = append(b.page.LibraryEntries, &musubiv1.LibraryEntry{
		SeriesId:    proto.String(r.SeriesID),
		CategoryIds: ids,
		AddedAt:     timestamppb.New(time.Unix(r.AddedAt, 0)),
	})
	if r.AddedSeq <= b.since {
		return nil
	}
	s, err := tx.GetSeries(ctx, r.SeriesID)
	if err != nil {
		return err
	}
	if err := b.addSeries(s); err != nil {
		return err
	}
	chapters, err := tx.ListChapters(ctx, r.SeriesID)
	if err != nil {
		return err
	}
	for _, c := range chapters {
		if err := b.addChapter(c); err != nil {
			return err
		}
	}
	states, err := tx.ListSeriesChapterStates(ctx, r.SeriesID)
	if err != nil {
		return err
	}
	for _, st := range states {
		b.page.ChapterStates = append(b.page.ChapterStates, toChapterState(st))
	}
	return nil
}

func toLibraryRefresh(row dbgen.LibraryRefresh) *musubiv1.LibraryRefresh {
	return &musubiv1.LibraryRefresh{
		Running:   proto.Bool(row.Running),
		Processed: proto.Uint32(uint32(row.Processed)),
		Total:     proto.Uint32(uint32(row.Total)),
	}
}

func formatSyncState(epoch string, seq int64) string {
	return epoch + ":" + strconv.FormatInt(seq, 10)
}

func parseSyncState(token, epoch string, minSeq, head int64) (int64, bool) {
	if token == "" {
		return 0, true
	}
	e, n, ok := strings.Cut(token, ":")
	if !ok || e != epoch {
		return 0, false
	}
	seq, err := strconv.ParseInt(n, 10, 64)
	if err != nil || seq < minSeq || seq > head {
		return 0, false
	}
	return seq, true
}
