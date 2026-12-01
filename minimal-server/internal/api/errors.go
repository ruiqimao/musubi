package api

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

// toConnectError maps domain and context errors to Connect status codes
// without exposing internal or upstream details.
func toConnectError(err error) error {
	switch {
	case errors.Is(err, core.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, errors.New("not found"))
	case errors.Is(err, core.ErrInvalidArgument):
		return connect.NewError(connect.CodeInvalidArgument, errors.New("invalid request"))
	case errors.Is(err, core.ErrFailedPrecondition):
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("failed precondition"))
	case errors.Is(err, core.ErrUnavailable):
		return connect.NewError(connect.CodeUnavailable, errors.New("source unavailable"))
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, context.DeadlineExceeded)
	}
	slog.Error("Request failed", "error", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}
