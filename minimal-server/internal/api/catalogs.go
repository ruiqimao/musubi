package api

import (
	"context"

	"connectrpc.com/connect"
	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1/musubiv1connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

// Catalogs serves CatalogService.
type Catalogs struct {
	musubiv1connect.UnimplementedCatalogServiceHandler
	svc *core.Service
}

func NewCatalogs(svc *core.Service) *Catalogs {
	return &Catalogs{svc: svc}
}

func (c *Catalogs) GetCatalogFilters(ctx context.Context, req *connect.Request[musubiv1.GetCatalogFiltersRequest]) (*connect.Response[musubiv1.GetCatalogFiltersResponse], error) {
	groups, err := c.svc.GetCatalogFilters(ctx, req.Msg.GetCatalogId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.GetCatalogFiltersResponse{FilterGroups: groups}), nil
}

func (c *Catalogs) Browse(ctx context.Context, req *connect.Request[musubiv1.BrowseRequest]) (*connect.Response[musubiv1.BrowseResponse], error) {
	res, err := c.svc.Browse(ctx, req.Msg)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(res), nil
}
