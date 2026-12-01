package api

import (
	"context"

	"connectrpc.com/connect"
	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1/musubiv1connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

// History serves HistoryService.
type History struct {
	musubiv1connect.UnimplementedHistoryServiceHandler
	svc *core.Service
}

func NewHistory(svc *core.Service) *History {
	return &History{svc: svc}
}

func (h *History) ListHistory(ctx context.Context, req *connect.Request[musubiv1.ListHistoryRequest]) (*connect.Response[musubiv1.ListHistoryResponse], error) {
	res, err := h.svc.ListHistory(ctx, req.Msg.GetPageSize(), req.Msg.GetPageToken())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(res), nil
}

func (h *History) DeleteHistoryEntries(ctx context.Context, req *connect.Request[musubiv1.DeleteHistoryEntriesRequest]) (*connect.Response[musubiv1.DeleteHistoryEntriesResponse], error) {
	if err := h.svc.DeleteHistoryEntries(ctx, req.Msg.GetChapterIds()); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.DeleteHistoryEntriesResponse{}), nil
}

func (h *History) ClearHistory(ctx context.Context, _ *connect.Request[musubiv1.ClearHistoryRequest]) (*connect.Response[musubiv1.ClearHistoryResponse], error) {
	if err := h.svc.ClearHistory(ctx); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.ClearHistoryResponse{}), nil
}
