package komga

import (
	"context"
	"net/url"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"google.golang.org/protobuf/proto"
)

const collectionPrefix = "collection:"

type libraryDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type collectionDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c *Client) ListCatalogs(ctx context.Context) ([]*musubiv1.Catalog, error) {
	var libs []libraryDTO
	if err := c.get(ctx, &libs, nil, "api", "v1", "libraries"); err != nil {
		return nil, err
	}
	out := make([]*musubiv1.Catalog, 0, len(libs))
	for _, lib := range libs {
		q := url.Values{"library_id": {lib.ID}, "unpaged": {"true"}}
		var cols pageDTO[collectionDTO]
		if err := c.get(ctx, &cols, q, "api", "v1", "collections"); err != nil {
			return nil, err
		}
		listings := make([]*musubiv1.Listing, len(cols.Content))
		for i, col := range cols.Content {
			listings[i] = &musubiv1.Listing{
				Id:    proto.String(collectionPrefix + col.ID),
				Title: proto.String(col.Name),
			}
		}
		out = append(out, &musubiv1.Catalog{
			Id:         proto.String(lib.ID),
			Title:      proto.String(lib.Name),
			Listings:   listings,
			Searchable: proto.Bool(true),
			HasFilters: proto.Bool(true),
		})
	}
	return out, nil
}
