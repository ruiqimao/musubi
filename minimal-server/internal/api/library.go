package api

import (
	"context"

	"connectrpc.com/connect"
	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1/musubiv1connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

// Library serves LibraryService.
type Library struct {
	musubiv1connect.UnimplementedLibraryServiceHandler
	svc *core.Service
}

func NewLibrary(svc *core.Service) *Library {
	return &Library{svc: svc}
}

func (l *Library) SetInLibrary(ctx context.Context, req *connect.Request[musubiv1.SetInLibraryRequest]) (*connect.Response[musubiv1.SetInLibraryResponse], error) {
	if err := l.svc.SetInLibrary(ctx, req.Msg.GetSeriesId(), req.Msg.GetInLibrary()); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.SetInLibraryResponse{}), nil
}

func (l *Library) CreateCategory(ctx context.Context, req *connect.Request[musubiv1.CreateCategoryRequest]) (*connect.Response[musubiv1.CreateCategoryResponse], error) {
	if err := l.svc.CreateCategory(ctx, req.Msg.GetName()); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.CreateCategoryResponse{}), nil
}

func (l *Library) RenameCategory(ctx context.Context, req *connect.Request[musubiv1.RenameCategoryRequest]) (*connect.Response[musubiv1.RenameCategoryResponse], error) {
	if err := l.svc.RenameCategory(ctx, req.Msg.GetCategoryId(), req.Msg.GetName()); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.RenameCategoryResponse{}), nil
}

func (l *Library) DeleteCategory(ctx context.Context, req *connect.Request[musubiv1.DeleteCategoryRequest]) (*connect.Response[musubiv1.DeleteCategoryResponse], error) {
	if err := l.svc.DeleteCategory(ctx, req.Msg.GetCategoryId()); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.DeleteCategoryResponse{}), nil
}

func (l *Library) ReorderCategories(ctx context.Context, req *connect.Request[musubiv1.ReorderCategoriesRequest]) (*connect.Response[musubiv1.ReorderCategoriesResponse], error) {
	if err := l.svc.ReorderCategories(ctx, req.Msg.GetCategoryIds()); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.ReorderCategoriesResponse{}), nil
}

func (l *Library) SetCategoryMembership(ctx context.Context, req *connect.Request[musubiv1.SetCategoryMembershipRequest]) (*connect.Response[musubiv1.SetCategoryMembershipResponse], error) {
	if err := l.svc.SetCategoryMembership(ctx, req.Msg.GetCategoryId(), req.Msg.GetSeriesIds(), req.Msg.GetInCategory()); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.SetCategoryMembershipResponse{}), nil
}

func (l *Library) RefreshLibrary(context.Context, *connect.Request[musubiv1.RefreshLibraryRequest]) (*connect.Response[musubiv1.RefreshLibraryResponse], error) {
	l.svc.StartRefresh()
	return connect.NewResponse(&musubiv1.RefreshLibraryResponse{}), nil
}
