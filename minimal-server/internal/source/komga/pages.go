package komga

import (
	"context"
	"net/url"
	"strconv"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

type pageItemDTO struct {
	Number int `json:"number"`
}

func (c *Client) ListPages(ctx context.Context, chapterID string) ([]*musubiv1.Page, error) {
	var pages []pageItemDTO
	if err := c.get(ctx, &pages, nil, "api", "v1", "books", chapterID, "pages"); err != nil {
		return nil, err
	}
	base := "/api/v1/books/" + url.PathEscape(chapterID) + "/pages/"
	out := make([]*musubiv1.Page, len(pages))
	for i, p := range pages {
		out[i] = &musubiv1.Page{
			Image: &musubiv1.ImageRef{Path: proto.String(base + strconv.Itoa(p.Number))},
		}
	}
	return out, nil
}

func (c *Client) FetchImage(ctx context.Context, ref string) (*source.Image, error) {
	resp, err := c.http.Get(ctx, ref)
	if err != nil {
		return nil, mapError(err)
	}
	return &source.Image{
		Body:          resp.Body,
		ContentType:   resp.Header.Get("Content-Type"),
		ContentLength: resp.ContentLength,
	}, nil
}
