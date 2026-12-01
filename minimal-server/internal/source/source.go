// Package source defines the interface implemented by upstream content sources.
package source

import (
	"context"
	"errors"
	"io"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
)

// ErrNotFound reports that the upstream has no such catalog, series, chapter, or image.
var ErrNotFound = errors.New("not found upstream")

// ErrInvalidArgument reports a request the source can't interpret, such as an
// unknown listing or page token.
var ErrInvalidArgument = errors.New("invalid argument")

// Source is a connection to an upstream content server. All IDs and image paths
// are upstream values; local ID mapping happens at a higher layer.
type Source interface {
	ListCatalogs(ctx context.Context) ([]*musubiv1.Catalog, error)
	GetCatalogFilters(ctx context.Context, catalogID string) ([]*musubiv1.FilterGroup, error)
	Browse(ctx context.Context, req *musubiv1.BrowseRequest) (*musubiv1.BrowseResponse, error)
	GetSeries(ctx context.Context, seriesID string) (*musubiv1.Series, []*musubiv1.Chapter, error)
	ListPages(ctx context.Context, chapterID string) ([]*musubiv1.Page, error)
	FetchImage(ctx context.Context, ref string) (*Image, error)
}

// Image is a streamed image response from an upstream source. Callers must
// close Body when finished.
type Image struct {
	Body          io.ReadCloser
	ContentType   string
	ContentLength int64
}
