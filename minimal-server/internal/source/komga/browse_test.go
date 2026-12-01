package komga

import (
	"errors"
	"net/http"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestBrowseSearchAndCollection(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/series/list":
			if r.URL.Query().Get("page") != "1" || r.URL.Query().Get("size") != "20" {
				t.Errorf("unexpected query: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"content":[{"id":"s1","name":"Fallback","lastModified":"2026-01-01","metadata":{"title":"Berserk"}}],"last":false}`))
		case "/api/v1/collections/col-1/series":
			if r.URL.Query().Get("library_id") != "lib-1" || r.URL.Query().Get("deleted") != "false" {
				t.Errorf("unexpected collection query: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"content":[{"id":"s2","name":"Vagabond","metadata":{}}],"last":true}`))
		default:
			http.NotFound(w, r)
		}
	})

	res, err := c.Browse(t.Context(), &musubiv1.BrowseRequest{
		CatalogId: proto.String("lib-1"),
		PageToken: proto.String("1"),
		Mode:      &musubiv1.BrowseRequest_Search{Search: &musubiv1.Search{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GetEntries()) != 1 || res.GetEntries()[0].GetTitle() != "Berserk" || res.GetNextPageToken() != "2" {
		t.Fatalf("search res = %+v", res)
	}
	if got := res.GetEntries()[0].GetCover().GetPath(); got != "/api/v1/series/s1/thumbnail?v=2026-01-01" {
		t.Fatalf("cover = %q", got)
	}

	colRes, err := c.Browse(t.Context(), &musubiv1.BrowseRequest{
		CatalogId: proto.String("lib-1"),
		Mode:      &musubiv1.BrowseRequest_ListingId{ListingId: "collection:col-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(colRes.GetEntries()) != 1 || colRes.GetEntries()[0].GetTitle() != "Vagabond" || colRes.GetNextPageToken() != "" {
		t.Fatalf("collection res = %+v", colRes)
	}
}

func TestBrowseInvalidArgs(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request to %s", r.URL.Path)
	})
	for _, req := range []*musubiv1.BrowseRequest{
		{CatalogId: proto.String("lib-1"), PageToken: proto.String("abc"), Mode: &musubiv1.BrowseRequest_Search{Search: &musubiv1.Search{}}},
		{CatalogId: proto.String("lib-1"), Mode: &musubiv1.BrowseRequest_ListingId{ListingId: "bogus"}},
		{CatalogId: proto.String("lib-1")},
	} {
		if _, err := c.Browse(t.Context(), req); !errors.Is(err, source.ErrInvalidArgument) {
			t.Errorf("req %+v: err = %v, want ErrInvalidArgument", req, err)
		}
	}
}
