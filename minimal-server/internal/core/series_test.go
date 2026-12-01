package core

import (
	"context"
	"errors"
	"strings"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestSeriesChaptersAndPages(t *testing.T) {
	d := openTestDB(t)
	catID, _ := seedCatalog(t, d, "s1", "lib-1")

	var seriesID string
	if err := d.Tx(t.Context(), func(tx *db.Tx) error {
		var err error
		seriesID, err = tx.LocalID(t.Context(), "s1", db.KindSeries, "up-s1")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	var fetches int
	upstreamChapters := []*musubiv1.Chapter{
		{Id: proto.String("up-c1"), Title: proto.String("Ch 1"), SortKey: proto.Float64(1)},
		{Id: proto.String("up-c2"), Title: proto.String("Ch 2"), SortKey: proto.Float64(2)},
	}
	reg := source.NewRegistry()
	reg.Register("s1", &fakeSource{
		getSeries: func(_ context.Context, id string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
			fetches++
			return &musubiv1.Series{
				CatalogId: proto.String("lib-1"),
				Title:     proto.String("Berserk"),
				Cover:     &musubiv1.ImageRef{Path: proto.String("/cover")},
			}, upstreamChapters, nil
		},
		listPages: func(_ context.Context, id string) ([]*musubiv1.Page, error) {
			return []*musubiv1.Page{{Image: &musubiv1.ImageRef{Path: proto.String("/p1")}}}, nil
		},
	})

	svc := New(d, reg, Config{})

	// First GetSeries fetches from source; second serves from DB.
	det, err := svc.GetSeries(t.Context(), seriesID)
	if err != nil {
		t.Fatal(err)
	}
	if det.GetSeries().GetCatalogId() != catID || !strings.HasPrefix(det.GetSeries().GetCover().GetPath(), "/images/") {
		t.Fatalf("series not mapped: %+v", det.GetSeries())
	}
	if len(det.GetChapters()) != 2 || fetches != 1 {
		t.Fatalf("chapters=%d fetches=%d", len(det.GetChapters()), fetches)
	}
	if _, err := svc.GetSeries(t.Context(), seriesID); err != nil || fetches != 1 {
		t.Fatalf("second GetSeries: err=%v fetches=%d, want 1", err, fetches)
	}

	ch1ID := det.GetChapters()[0].GetId()
	ch2ID := det.GetChapters()[1].GetId()

	// GetChapter and ListPages work for stored chapters.
	ch, st, err := svc.GetChapter(t.Context(), ch1ID)
	if err != nil || ch.GetTitle() != "Ch 1" || st != nil {
		t.Fatalf("GetChapter = (%+v, %+v, %v)", ch, st, err)
	}
	pages, err := svc.ListPages(t.Context(), ch1ID)
	if err != nil || len(pages) != 1 || !strings.HasPrefix(pages[0].GetImage().GetPath(), "/images/") {
		t.Fatalf("ListPages = (%+v, %v)", pages, err)
	}

	// Add series to library, subscribe to WatchHub, and refresh with ch2 removed.
	if err := d.Tx(t.Context(), func(tx *db.Tx) error {
		seq, err := tx.NextSeq(t.Context())
		if err != nil {
			return err
		}
		return tx.InsertLibraryEntry(t.Context(), dbgen.InsertLibraryEntryParams{
			SeriesID: seriesID, AddedAt: 1, AddedSeq: seq, Seq: seq,
		})
	}); err != nil {
		t.Fatal(err)
	}
	wch, stop := svc.hub.Subscribe()
	defer stop()

	upstreamChapters = upstreamChapters[:1]
	det, err = svc.RefreshSeries(t.Context(), seriesID)
	if err != nil || len(det.GetChapters()) != 1 {
		t.Fatalf("RefreshSeries = (%+v, %v)", det, err)
	}
	select {
	case <-wch:
	default:
		t.Fatal("RefreshSeries did not notify WatchHub for library series change")
	}
	if _, _, err := svc.GetChapter(t.Context(), ch2ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed chapter err = %v, want ErrNotFound", err)
	}

	// Unexposing the catalog hides series and chapters.
	if err := d.Tx(t.Context(), func(tx *db.Tx) error { return tx.DeleteCatalog(t.Context(), catID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetSeries(t.Context(), seriesID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unexposed series err = %v, want ErrNotFound", err)
	}
	if _, _, err := svc.GetChapter(t.Context(), ch1ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unexposed chapter err = %v, want ErrNotFound", err)
	}
}
