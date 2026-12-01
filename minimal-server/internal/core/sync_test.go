package core

import (
	"context"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestSyncIncrementalPaginationAndResync(t *testing.T) {
	d := openTestDB(t)
	seedCatalog(t, d, "s1", "lib-1")
	var seriesID string
	if err := d.Tx(t.Context(), func(tx *db.Tx) error {
		var err error
		seriesID, err = tx.LocalID(t.Context(), "s1", db.KindSeries, "up-s1")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	reg := source.NewRegistry()
	reg.Register("s1", &fakeSource{
		getSeries: func(context.Context, string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
			return &musubiv1.Series{CatalogId: proto.String("lib-1"), Title: proto.String("Berserk")},
				[]*musubiv1.Chapter{{Id: proto.String("up-c1"), Title: proto.String("Ch 1"), SortKey: proto.Float64(1)}}, nil
		},
	})
	svc := New(d, reg, Config{MaxTombstones: 1})

	// Read chapter BEFORE adding series to library; initial sync must exclude non-library series.
	det, err := svc.GetSeries(t.Context(), seriesID)
	if err != nil {
		t.Fatal(err)
	}
	chID := det.GetChapters()[0].GetId()
	if _, err := svc.SetChapterProgress(t.Context(), chID, 4); err != nil {
		t.Fatal(err)
	}

	res, err := svc.Sync(t.Context(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	p0 := res.GetPage()
	if p0 == nil || len(p0.GetCatalogs()) != 1 || len(p0.GetSeries()) != 0 || p0.GetLibraryRefresh() == nil {
		t.Fatalf("initial sync = %+v", res)
	}
	state0 := p0.GetNewState()

	// Add series to library and create a category: incremental sync sends the full series + chapters + pre-existing state.
	if err := svc.SetInLibrary(t.Context(), seriesID, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateCategory(t.Context(), "Reading"); err != nil {
		t.Fatal(err)
	}

	// Paginate with maxChanges=1 to verify HasMore splits across pages.
	res1, err := svc.Sync(t.Context(), state0, 1)
	if err != nil {
		t.Fatal(err)
	}
	p1 := res1.GetPage()
	if p1 == nil || !p1.GetHasMore() || len(p1.GetSeries()) != 1 || len(p1.GetChapters()) != 1 || len(p1.GetChapterStates()) != 1 {
		t.Fatalf("page 1 = %+v", res1)
	}
	res2, err := svc.Sync(t.Context(), p1.GetNewState(), 10)
	if err != nil {
		t.Fatal(err)
	}
	p2 := res2.GetPage()
	if p2 == nil || p2.GetHasMore() || len(p2.GetCategories()) != 1 {
		t.Fatalf("page 2 = %+v", res2)
	}
	catID := p2.GetCategories()[0].GetId()
	stateBeforeDelete := p2.GetNewState()

	// Delete category and remove series from library: incremental sync reports both tombstones.
	if err := svc.DeleteCategory(t.Context(), catID); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetInLibrary(t.Context(), seriesID, false); err != nil {
		t.Fatal(err)
	}
	res3, err := svc.Sync(t.Context(), stateBeforeDelete, 10)
	if err != nil {
		t.Fatal(err)
	}
	p3 := res3.GetPage()
	if len(p3.GetRemovedCategoryIds()) != 1 || len(p3.GetRemovedSeriesIds()) != 1 {
		t.Fatalf("tombstones page = %+v", p3)
	}

	// Wrong epoch and trimmed state both trigger Resync.
	if r, err := svc.Sync(t.Context(), "wrong-epoch:1", 10); err != nil || r.GetResync() == nil {
		t.Fatalf("wrong epoch = (%+v, %v), want Resync", r, err)
	}
	if err := svc.trimTombstones(t.Context()); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Sync(t.Context(), state0, 10); err != nil || r.GetResync() == nil {
		t.Fatalf("trimmed state = (%+v, %v), want Resync", r, err)
	}
}

func TestSyncTouchedEntryStillSendsSeries(t *testing.T) {
	d := openTestDB(t)
	seedCatalog(t, d, "s1", "lib-1")
	var seriesID string
	if err := d.Tx(t.Context(), func(tx *db.Tx) error {
		var err error
		seriesID, err = tx.LocalID(t.Context(), "s1", db.KindSeries, "up-s1")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	reg := source.NewRegistry()
	reg.Register("s1", &fakeSource{
		getSeries: func(context.Context, string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
			return &musubiv1.Series{CatalogId: proto.String("lib-1"), Title: proto.String("Berserk")},
				[]*musubiv1.Chapter{{Id: proto.String("up-c1"), Title: proto.String("Ch 1"), SortKey: proto.Float64(1)}}, nil
		},
	})
	svc := New(d, reg, Config{MaxTombstones: 100})

	initial, err := svc.Sync(t.Context(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	state := initial.GetPage().GetNewState()

	// Add series, create 5 categories, then touch the entry via SetCategoryMembership
	// so le.seq moves past the categories while le.added_seq stays before them.
	if err := svc.SetInLibrary(t.Context(), seriesID, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"C1", "C2", "C3", "C4", "C5"} {
		if err := svc.CreateCategory(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
	cats, _ := d.Queries().ListCategories(t.Context())
	if err := svc.SetCategoryMembership(t.Context(), cats[0].ID, []string{seriesID}, true); err != nil {
		t.Fatal(err)
	}

	seenSeries := map[string]bool{}
	seenChapters := map[string]bool{}
	seenCategories := map[string]bool{}
	var finalEntry *musubiv1.LibraryEntry
	for {
		res, err := svc.Sync(t.Context(), state, 2)
		if err != nil {
			t.Fatal(err)
		}
		p := res.GetPage()
		if p == nil {
			t.Fatalf("unexpected resync: %+v", res)
		}
		for _, c := range p.GetCategories() {
			seenCategories[c.GetId()] = true
		}
		for _, s := range p.GetSeries() {
			seenSeries[s.GetId()] = true
		}
		for _, ch := range p.GetChapters() {
			seenChapters[ch.GetId()] = true
		}
		for _, e := range p.GetLibraryEntries() {
			if !seenSeries[e.GetSeriesId()] {
				t.Fatalf("page sent LibraryEntry %q without its Series", e.GetSeriesId())
			}
			for _, cid := range e.GetCategoryIds() {
				if !seenCategories[cid] {
					t.Fatalf("page sent LibraryEntry referencing unseen category %q", cid)
				}
			}
			finalEntry = e
		}
		state = p.GetNewState()
		if !p.GetHasMore() {
			break
		}
	}
	if !seenSeries[seriesID] || len(seenChapters) != 1 || finalEntry == nil || len(finalEntry.GetCategoryIds()) != 1 {
		t.Fatalf("incomplete final state: series=%v chapters=%d entry=%+v", seenSeries, len(seenChapters), finalEntry)
	}
}
