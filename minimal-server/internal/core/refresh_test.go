package core

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestReconcileCatalogsNonDestructiveAndFaultTolerant(t *testing.T) {
	d := openTestDB(t)
	libs := []*musubiv1.Catalog{
		{Id: proto.String("lib-1"), Title: proto.String("Manga"), Listings: []*musubiv1.Listing{{Id: proto.String("collection:c1"), Title: proto.String("Favs")}}},
		{Id: proto.String("lib-2"), Title: proto.String("Comics")},
	}
	var listErr error
	src := &fakeSource{
		listCatalogs: func(context.Context) ([]*musubiv1.Catalog, error) { return libs, listErr },
		getSeries: func(context.Context, string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
			return &musubiv1.Series{CatalogId: proto.String("lib-1"), Title: proto.String("Berserk")}, nil, nil
		},
	}

	reg := source.NewRegistry()
	reg.Register("s1", src)
	svc := New(d, reg, Config{})

	// First reconcile exposes both libraries.
	svc.reconcileCatalogs(t.Context())
	cats, err := d.Queries().ListAllCatalogs(t.Context())
	if err != nil || len(cats) != 2 {
		t.Fatalf("after first reconcile: cats=%d err=%v", len(cats), err)
	}
	lib1ID := cats[1].ID // "Comics" then "Manga" ordered by title
	if cats[0].UpstreamID == "lib-1" {
		lib1ID = cats[0].ID
	}

	// Second reconcile with unchanged data does not bump sync_state.seq.
	stBefore, _ := d.Queries().GetSyncState(t.Context())
	svc.reconcileCatalogs(t.Context())
	stAfter, _ := d.Queries().GetSyncState(t.Context())
	if stAfter.Seq != stBefore.Seq {
		t.Fatalf("no-op reconcile bumped seq: %d -> %d", stBefore.Seq, stAfter.Seq)
	}

	// Failing source leaves existing catalogs untouched.
	listErr = errors.New("connection refused")
	svc.reconcileCatalogs(t.Context())
	if cats, _ := d.Queries().ListAllCatalogs(t.Context()); len(cats) != 2 {
		t.Fatalf("failing source removed catalogs: len=%d", len(cats))
	}
	listErr = nil

	// Add a series to library, then remove s1 from registry: catalogs are tombstoned,
	// but library_entries and id_map stay intact.
	var seriesID string
	_ = d.Tx(t.Context(), func(tx *db.Tx) error {
		seriesID, err = tx.LocalID(t.Context(), "s1", db.KindSeries, "up-s1")
		return err
	})
	if err := svc.SetInLibrary(t.Context(), seriesID, true); err != nil {
		t.Fatal(err)
	}

	svcRemoved := New(d, source.NewRegistry(), Config{})
	svcRemoved.reconcileCatalogs(t.Context())
	if cats, _ := d.Queries().ListAllCatalogs(t.Context()); len(cats) != 0 {
		t.Fatalf("removed source catalogs still present: %+v", cats)
	}
	if _, err := d.Queries().GetLibraryEntry(t.Context(), seriesID); err != nil {
		t.Fatalf("library entry was lost on source removal: %v", err)
	}

	// Re-adding s1 with only lib-1 restores lib-1 under the exact same local ID.
	libs = libs[:1]
	svc.reconcileCatalogs(t.Context())
	cats, _ = d.Queries().ListAllCatalogs(t.Context())
	if len(cats) != 1 || cats[0].ID != lib1ID {
		t.Fatalf("re-added catalog = %+v, want ID %q", cats, lib1ID)
	}
}

func TestRefreshLibraryManualAndScheduled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "musubi.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()

		var mu sync.Mutex
		var chapters []*musubiv1.Chapter
		reg := source.NewRegistry()
		reg.Register("s1", &fakeSource{
			listCatalogs: func(context.Context) ([]*musubiv1.Catalog, error) {
				return []*musubiv1.Catalog{{Id: proto.String("lib-1"), Title: proto.String("Manga")}}, nil
			},
			getSeries: func(context.Context, string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
				mu.Lock()
				chs := append([]*musubiv1.Chapter(nil), chapters...)
				mu.Unlock()
				return &musubiv1.Series{CatalogId: proto.String("lib-1"), Title: proto.String("Berserk")}, chs, nil
			},
		})

		// RefreshInterval=0 reconciles catalogs on startup and only refreshes on StartRefresh.
		svc := New(d, reg, Config{RefreshInterval: 0})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			svc.RunRefresh(ctx)
		}()
		synctest.Wait()

		if cats, _ := d.Queries().ListAllCatalogs(t.Context()); len(cats) != 1 {
			t.Fatalf("startup catalogs = %d, want 1", len(cats))
		}

		var seriesID string
		_ = d.Tx(t.Context(), func(tx *db.Tx) error {
			seriesID, err = tx.LocalID(t.Context(), "s1", db.KindSeries, "up-s1")
			return err
		})
		if err := svc.SetInLibrary(t.Context(), seriesID, true); err != nil {
			t.Fatal(err)
		}

		mu.Lock()
		chapters = []*musubiv1.Chapter{{Id: proto.String("up-c1"), Title: proto.String("Ch 1"), SortKey: proto.Float64(1)}}
		mu.Unlock()
		svc.StartRefresh()
		synctest.Wait()

		det, err := svc.GetSeries(t.Context(), seriesID)
		if err != nil || len(det.GetChapters()) != 1 {
			t.Fatalf("after manual refresh: chapters=%d err=%v", len(det.GetChapters()), err)
		}
		ref, _ := d.Queries().GetLibraryRefresh(t.Context())
		if ref.Running || ref.Processed != 1 || ref.Total != 1 {
			t.Fatalf("library_refresh = %+v", ref)
		}
		cancel()
		<-done

		// Positive RefreshInterval triggers automatically after the interval elapses.
		svc2 := New(d, reg, Config{RefreshInterval: time.Hour})
		ctx2, cancel2 := context.WithCancel(t.Context())
		done2 := make(chan struct{})
		go func() {
			defer close(done2)
			svc2.RunRefresh(ctx2)
		}()
		synctest.Wait()

		mu.Lock()
		chapters = append(chapters, &musubiv1.Chapter{Id: proto.String("up-c2"), Title: proto.String("Ch 2"), SortKey: proto.Float64(2)})
		mu.Unlock()
		time.Sleep(time.Hour)
		synctest.Wait()

		det, err = svc2.GetSeries(t.Context(), seriesID)
		if err != nil || len(det.GetChapters()) != 2 {
			t.Fatalf("after scheduled refresh: chapters=%d err=%v", len(det.GetChapters()), err)
		}
		cancel2()
		<-done2
	})
}
