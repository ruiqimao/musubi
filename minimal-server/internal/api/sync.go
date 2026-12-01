package api

import (
	"context"
	"time"

	"connectrpc.com/connect"
	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1/musubiv1connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
	"google.golang.org/protobuf/proto"
)

// Sync serves SyncService.
type Sync struct {
	musubiv1connect.UnimplementedSyncServiceHandler

	svc       *core.Service
	heartbeat time.Duration
	done      <-chan struct{}
}

func NewSync(svc *core.Service, watchHeartbeat time.Duration, done <-chan struct{}) *Sync {
	return &Sync{svc: svc, heartbeat: watchHeartbeat, done: done}
}

func (s *Sync) Sync(ctx context.Context, req *connect.Request[musubiv1.SyncRequest]) (*connect.Response[musubiv1.SyncResponse], error) {
	res, err := s.svc.Sync(ctx, req.Msg.GetSinceState(), req.Msg.GetMaxChanges())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(res), nil
}

func (s *Sync) Watch(ctx context.Context, _ *connect.Request[musubiv1.WatchRequest], stream *connect.ServerStream[musubiv1.WatchResponse]) error {
	wake, stop := s.svc.SubscribeWatch()
	defer stop()
	heartbeat := time.NewTicker(s.heartbeat)
	defer heartbeat.Stop()
	for {
		state, err := s.svc.SyncState(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return toConnectError(err)
		}
		if err := stream.Send(&musubiv1.WatchResponse{State: proto.String(state)}); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-s.done:
			return nil
		case <-wake:
		case <-heartbeat.C:
		}
	}
}
