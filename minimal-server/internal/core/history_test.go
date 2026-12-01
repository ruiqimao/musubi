package core

import (
	"context"
	"errors"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestHistoryPaginationDeleteAndClear(t *testing.T) {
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
				[]*musubiv1.Chapter{
					{Id: proto.String("up-c1"), Title: proto.String("Ch 1"), SortKey: proto.Float64(1)},
					{Id: proto.String("up-c2"), Title: proto.String("Ch 2"), SortKey: proto.Float64(2)},
					{Id: proto.String("up-c3"), Title: proto.String("Ch 3"), SortKey: proto.Float64(3)},
				}, nil
		},
	})
	svc := New(d, reg, Config{})
	det, err := svc.GetSeries(t.Context(), seriesID)
	if err != nil {
		t.Fatal(err)
	}
	c1, c2, c3 := det.GetChapters()[0].GetId(), det.GetChapters()[1].GetId(), det.GetChapters()[2].GetId()

	for i, id := range []string{c1, c2, c3} {
		if err := d.Queries().PutHistory(t.Context(), dbgen.PutHistoryParams{ChapterID: id, ReadAt: int64(100 + i)}); err != nil {
			t.Fatal(err)
		}
	}

	// Paginate 2 then 1, newest first.
	p1, err := svc.ListHistory(t.Context(), 2, "")
	if err != nil || len(p1.GetEntries()) != 2 || p1.GetEntries()[0].GetChapterId() != c3 || p1.GetNextPageToken() == "" {
		t.Fatalf("page 1 = (%+v, %v)", p1, err)
	}
	p2, err := svc.ListHistory(t.Context(), 2, p1.GetNextPageToken())
	if err != nil || len(p2.GetEntries()) != 1 || p2.GetEntries()[0].GetChapterId() != c1 || p2.GetNextPageToken() != "" {
		t.Fatalf("page 2 = (%+v, %v)", p2, err)
	}
	if _, err := svc.ListHistory(t.Context(), 2, "bad-token"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("bad token err = %v, want ErrInvalidArgument", err)
	}

	// Delete one entry, then clear all.
	if err := svc.DeleteHistoryEntries(t.Context(), []string{c2}); err != nil {
		t.Fatal(err)
	}
	afterDel, err := svc.ListHistory(t.Context(), 10, "")
	if err != nil || len(afterDel.GetEntries()) != 2 {
		t.Fatalf("after delete = (%+v, %v)", afterDel, err)
	}
	if err := svc.ClearHistory(t.Context()); err != nil {
		t.Fatal(err)
	}
	afterClear, err := svc.ListHistory(t.Context(), 10, "")
	if err != nil || len(afterClear.GetEntries()) != 0 {
		t.Fatalf("after clear = (%+v, %v)", afterClear, err)
	}
}
