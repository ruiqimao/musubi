package api

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

func TestToConnectError(t *testing.T) {
	cases := []struct {
		err  error
		want connect.Code
	}{
		{fmt.Errorf("missing: %w", core.ErrNotFound), connect.CodeNotFound},
		{fmt.Errorf("bad token: %w", core.ErrInvalidArgument), connect.CodeInvalidArgument},
		{fmt.Errorf("not in library: %w", core.ErrFailedPrecondition), connect.CodeFailedPrecondition},
		{core.ErrUnavailable, connect.CodeUnavailable},
		{context.Canceled, connect.CodeCanceled},
		{context.DeadlineExceeded, connect.CodeDeadlineExceeded},
		{errors.New("sqlite: disk I/O error"), connect.CodeInternal},
	}
	for _, tc := range cases {
		if got := connect.CodeOf(toConnectError(tc.err)); got != tc.want {
			t.Errorf("CodeOf(toConnectError(%v)) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
