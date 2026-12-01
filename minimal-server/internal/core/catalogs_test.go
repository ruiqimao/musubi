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

func seedCatalog(t *testing.T, d *db.Database, sourceID, upstreamID string) (string, string) {
	t.Helper()
	var catID, listingID string
	err := d.Tx(t.Context(), func(tx *db.Tx) error {
		var err error
		if catID, err = tx.LocalID(t.Context(), sourceID, db.KindCatalog, upstreamID); err != nil {
			return err
		}
		if listingID, err = tx.LocalID(t.Context(), sourceID, db.KindListing, "collection:c1"); err != nil {
			return err
		}
		seq, err := tx.NextSeq(t.Context())
		if err != nil {
			return err
		}
		data, _ := proto.Marshal(&musubiv1.Catalog{Id: proto.String(catID), Title: proto.String("Manga")})
		return tx.UpsertCatalog(t.Context(), dbgen.UpsertCatalogParams{
			ID: catID, SourceID: sourceID, UpstreamID: upstreamID, Title: "Manga", Data: data, Seq: seq,
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	return catID, listingID
}

func TestCatalogBrowseAndFilters(t *testing.T) {
	d := openTestDB(t)
	catID, listingID := seedCatalog(t, d, "s1", "lib-1")

	var gotCatalog, gotListing string
	reg := source.NewRegistry()
	reg.Register("s1", &fakeSource{
		getCatalogFilters: func(_ context.Context, id string) ([]*musubiv1.FilterGroup, error) {
			gotCatalog = id
			return []*musubiv1.FilterGroup{{Title: proto.String("Filters")}}, nil
		},
		browse: func(_ context.Context, req *musubiv1.BrowseRequest) (*musubiv1.BrowseResponse, error) {
			gotCatalog = req.GetCatalogId()
			gotListing = req.GetListingId()
			return &musubiv1.BrowseResponse{
				Entries: []*musubiv1.CatalogEntry{{
					SeriesId: proto.String("up-series-1"),
					Title:    proto.String("Berserk"),
					Cover:    &musubiv1.ImageRef{Path: proto.String("/thumb")},
				}},
			}, nil
		},
	})

	svc := New(d, reg, Config{})

	groups, err := svc.GetCatalogFilters(t.Context(), catID)
	if err != nil || gotCatalog != "lib-1" || len(groups) != 1 {
		t.Fatalf("GetCatalogFilters = (%+v, %v), gotCatalog=%q", groups, err, gotCatalog)
	}

	bRes, err := svc.Browse(t.Context(), &musubiv1.BrowseRequest{
		CatalogId: proto.String(catID),
		Mode:      &musubiv1.BrowseRequest_ListingId{ListingId: listingID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotCatalog != "lib-1" || gotListing != "collection:c1" {
		t.Fatalf("upstream browse got (%q, %q)", gotCatalog, gotListing)
	}
	entry := bRes.GetEntries()[0]
	if entry.GetSeriesId() == "up-series-1" || !strings.HasPrefix(entry.GetCover().GetPath(), "/images/") {
		t.Fatalf("entry not mapped to local IDs: %+v", entry)
	}

	if _, err := svc.Browse(t.Context(), &musubiv1.BrowseRequest{
		CatalogId: proto.String(catID),
		Mode:      &musubiv1.BrowseRequest_ListingId{ListingId: "bogus"},
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("bad listing err = %v, want ErrInvalidArgument", err)
	}
	if _, err := svc.GetCatalogFilters(t.Context(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing catalog err = %v, want ErrNotFound", err)
	}
}
