package core

import (
	"context"
	"errors"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestLibraryAndCategories(t *testing.T) {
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
			return &musubiv1.Series{CatalogId: proto.String("lib-1"), Title: proto.String("Berserk")}, nil, nil
		},
	})
	svc := New(d, reg, Config{})

	// Adding an unknown series returns ErrNotFound; blank category name returns ErrInvalidArgument.
	if err := svc.SetInLibrary(t.Context(), "missing", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing series err = %v, want ErrNotFound", err)
	}
	if err := svc.CreateCategory(t.Context(), "   "); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("blank category err = %v, want ErrInvalidArgument", err)
	}

	// Create two categories, rename the first, and reorder them.
	if err := svc.CreateCategory(t.Context(), "Reading"); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateCategory(t.Context(), "Completed"); err != nil {
		t.Fatal(err)
	}
	cats, err := d.Queries().ListCategories(t.Context())
	if err != nil || len(cats) != 2 {
		t.Fatalf("ListCategories = (%+v, %v)", cats, err)
	}
	c1, c2 := cats[0].ID, cats[1].ID

	if err := svc.RenameCategory(t.Context(), c1, "Currently Reading"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReorderCategories(t.Context(), []string{"missing"}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("reorder unknown err = %v, want ErrInvalidArgument", err)
	}
	if err := svc.ReorderCategories(t.Context(), []string{c2}); err != nil {
		t.Fatal(err)
	}
	cats, _ = d.Queries().ListCategories(t.Context())
	if cats[0].ID != c2 || cats[1].ID != c1 || cats[1].Name != "Currently Reading" {
		t.Fatalf("reordered cats = %+v", cats)
	}

	// Category membership requires the series to be in the library first.
	if err := svc.SetCategoryMembership(t.Context(), c1, []string{seriesID}, true); !errors.Is(err, ErrFailedPrecondition) {
		t.Fatalf("not in library err = %v, want ErrFailedPrecondition", err)
	}
	if err := svc.SetInLibrary(t.Context(), seriesID, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetCategoryMembership(t.Context(), c1, []string{seriesID}, true); err != nil {
		t.Fatal(err)
	}
	entryBefore, _ := d.Queries().GetLibraryEntry(t.Context(), seriesID)

	// Deleting a category touches its member library entries and clears membership.
	if err := svc.DeleteCategory(t.Context(), c1); err != nil {
		t.Fatal(err)
	}
	entryAfter, _ := d.Queries().GetLibraryEntry(t.Context(), seriesID)
	if entryAfter.Seq <= entryBefore.Seq {
		t.Fatalf("entry seq not touched on category delete: before=%d after=%d", entryBefore.Seq, entryAfter.Seq)
	}
	if err := svc.DeleteCategory(t.Context(), c1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice err = %v, want ErrNotFound", err)
	}

	// Removing from library succeeds and is idempotent.
	if err := svc.SetInLibrary(t.Context(), seriesID, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetInLibrary(t.Context(), seriesID, false); err != nil {
		t.Fatal(err)
	}
}
