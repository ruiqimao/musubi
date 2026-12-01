package core

import (
	"context"
	"path/filepath"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
)

type fakeSource struct {
	listCatalogs      func(context.Context) ([]*musubiv1.Catalog, error)
	getCatalogFilters func(context.Context, string) ([]*musubiv1.FilterGroup, error)
	browse            func(context.Context, *musubiv1.BrowseRequest) (*musubiv1.BrowseResponse, error)
	getSeries         func(context.Context, string) (*musubiv1.Series, []*musubiv1.Chapter, error)
	listPages         func(context.Context, string) ([]*musubiv1.Page, error)
	fetchImage        func(context.Context, string) (*source.Image, error)
}

func (f *fakeSource) ListCatalogs(ctx context.Context) ([]*musubiv1.Catalog, error) {
	return f.listCatalogs(ctx)
}
func (f *fakeSource) GetCatalogFilters(ctx context.Context, id string) ([]*musubiv1.FilterGroup, error) {
	return f.getCatalogFilters(ctx, id)
}
func (f *fakeSource) Browse(ctx context.Context, req *musubiv1.BrowseRequest) (*musubiv1.BrowseResponse, error) {
	return f.browse(ctx, req)
}
func (f *fakeSource) GetSeries(ctx context.Context, id string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
	return f.getSeries(ctx, id)
}
func (f *fakeSource) ListPages(ctx context.Context, id string) ([]*musubiv1.Page, error) {
	return f.listPages(ctx, id)
}
func (f *fakeSource) FetchImage(ctx context.Context, ref string) (*source.Image, error) {
	return f.fetchImage(ctx, ref)
}

func openTestDB(t *testing.T) *db.Database {
	t.Helper()
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "musubi.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}
