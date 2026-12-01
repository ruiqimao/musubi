package api

import (
	"context"

	"connectrpc.com/connect"
	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1/musubiv1connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

// Series serves SeriesService.
type Series struct {
	musubiv1connect.UnimplementedSeriesServiceHandler
	svc *core.Service
}

func NewSeries(svc *core.Service) *Series {
	return &Series{svc: svc}
}

func (s *Series) GetSeries(ctx context.Context, req *connect.Request[musubiv1.GetSeriesRequest]) (*connect.Response[musubiv1.GetSeriesResponse], error) {
	details, err := s.svc.GetSeries(ctx, req.Msg.GetSeriesId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.GetSeriesResponse{Details: details}), nil
}

func (s *Series) RefreshSeries(ctx context.Context, req *connect.Request[musubiv1.RefreshSeriesRequest]) (*connect.Response[musubiv1.RefreshSeriesResponse], error) {
	details, err := s.svc.RefreshSeries(ctx, req.Msg.GetSeriesId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.RefreshSeriesResponse{Details: details}), nil
}

func (s *Series) GetChapter(ctx context.Context, req *connect.Request[musubiv1.GetChapterRequest]) (*connect.Response[musubiv1.GetChapterResponse], error) {
	ch, st, err := s.svc.GetChapter(ctx, req.Msg.GetChapterId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.GetChapterResponse{Chapter: ch, ChapterState: st}), nil
}

func (s *Series) ListPages(ctx context.Context, req *connect.Request[musubiv1.ListPagesRequest]) (*connect.Response[musubiv1.ListPagesResponse], error) {
	pages, err := s.svc.ListPages(ctx, req.Msg.GetChapterId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.ListPagesResponse{Pages: pages}), nil
}

func (s *Series) CreateChapterDownloads(ctx context.Context, req *connect.Request[musubiv1.CreateChapterDownloadsRequest]) (*connect.Response[musubiv1.CreateChapterDownloadsResponse], error) {
	downloads, err := s.svc.CreateChapterDownloads(ctx, req.Msg.GetChapterIds())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.CreateChapterDownloadsResponse{Downloads: downloads}), nil
}

func (s *Series) SetChapterProgress(ctx context.Context, req *connect.Request[musubiv1.SetChapterProgressRequest]) (*connect.Response[musubiv1.SetChapterProgressResponse], error) {
	st, err := s.svc.SetChapterProgress(ctx, req.Msg.GetChapterId(), req.Msg.GetPageIndex())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.SetChapterProgressResponse{ChapterState: st}), nil
}

func (s *Series) SetChaptersRead(ctx context.Context, req *connect.Request[musubiv1.SetChaptersReadRequest]) (*connect.Response[musubiv1.SetChaptersReadResponse], error) {
	states, err := s.svc.SetChaptersRead(ctx, req.Msg.GetChapterIds(), req.Msg.GetRead())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.SetChaptersReadResponse{ChapterStates: states}), nil
}

func (s *Series) SetSeriesRead(ctx context.Context, req *connect.Request[musubiv1.SetSeriesReadRequest]) (*connect.Response[musubiv1.SetSeriesReadResponse], error) {
	states, err := s.svc.SetSeriesRead(ctx, req.Msg.GetSeriesId(), req.Msg.GetRead())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.SetSeriesReadResponse{ChapterStates: states}), nil
}

func (s *Series) SetChaptersBookmarked(ctx context.Context, req *connect.Request[musubiv1.SetChaptersBookmarkedRequest]) (*connect.Response[musubiv1.SetChaptersBookmarkedResponse], error) {
	states, err := s.svc.SetChaptersBookmarked(ctx, req.Msg.GetChapterIds(), req.Msg.GetBookmarked())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&musubiv1.SetChaptersBookmarkedResponse{ChapterStates: states}), nil
}
