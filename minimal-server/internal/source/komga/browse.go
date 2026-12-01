package komga

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

type seriesItemDTO struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	LastModified string `json:"lastModified"`
	Metadata     struct {
		Title string `json:"title"`
	} `json:"metadata"`
}

func (c *Client) Browse(ctx context.Context, req *musubiv1.BrowseRequest) (*musubiv1.BrowseResponse, error) {
	page := 0
	if tok := req.GetPageToken(); tok != "" {
		n, err := strconv.Atoi(tok)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid page token %q: %w", tok, source.ErrInvalidArgument)
		}
		page = n
	}
	size := int(req.GetPageSize())
	if size <= 0 {
		size = defaultPageSize
	}
	if size > maxPageSize {
		size = maxPageSize
	}

	catalogID := req.GetCatalogId()
	q := url.Values{"page": {strconv.Itoa(page)}, "size": {strconv.Itoa(size)}}

	var res pageDTO[seriesItemDTO]
	switch m := req.GetMode().(type) {
	case *musubiv1.BrowseRequest_ListingId:
		colID, ok := strings.CutPrefix(m.ListingId, collectionPrefix)
		if !ok {
			return nil, fmt.Errorf("unknown listing %q: %w", m.ListingId, source.ErrInvalidArgument)
		}
		q.Set("library_id", catalogID)
		q.Set("deleted", "false")
		if err := c.get(ctx, &res, q, "api", "v1", "collections", colID, "series"); err != nil {
			return nil, err
		}
	case *musubiv1.BrowseRequest_Search:
		body, sort := buildSearch(catalogID, m.Search)
		q.Set("sort", sort)
		if err := c.post(ctx, body, &res, q, "api", "v1", "series", "list"); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("browse mode is required: %w", source.ErrInvalidArgument)
	}

	out := &musubiv1.BrowseResponse{}
	for _, s := range res.Content {
		title := s.Metadata.Title
		if title == "" {
			title = s.Name
		}
		out.Entries = append(out.Entries, &musubiv1.CatalogEntry{
			SeriesId: proto.String(s.ID),
			Title:    proto.String(title),
			Cover:    seriesCover(s.ID, s.LastModified),
		})
	}
	if !res.Last && len(res.Content) > 0 {
		out.NextPageToken = proto.String(strconv.Itoa(page + 1))
	}
	return out, nil
}

func seriesCover(seriesID, lastModified string) *musubiv1.ImageRef {
	p := "/api/v1/series/" + url.PathEscape(seriesID) + "/thumbnail"
	if lastModified != "" {
		p += "?v=" + url.QueryEscape(lastModified)
	}
	return &musubiv1.ImageRef{Path: proto.String(p)}
}
