// Package api implements the musubi.v1 Connect services and media routes.
package api

import (
	"context"

	"connectrpc.com/connect"
	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"google.golang.org/protobuf/proto"
)

const (
	implementation = "musubi-minimal-server"
	version        = "0.1.0"
)

// Metadata serves MetadataService.
type Metadata struct{}

func (Metadata) GetServerInfo(context.Context, *connect.Request[musubiv1.GetServerInfoRequest]) (*connect.Response[musubiv1.GetServerInfoResponse], error) {
	return connect.NewResponse(&musubiv1.GetServerInfoResponse{
		Implementation: proto.String(implementation),
		Version:        proto.String(version),
	}), nil
}
