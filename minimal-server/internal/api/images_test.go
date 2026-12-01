package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

func TestImagesHandler(t *testing.T) {
	h := &Images{
		fetch: func(_ context.Context, path string) (*core.Image, error) {
			switch path {
			case "/images/ok":
				return &core.Image{Body: io.NopCloser(strings.NewReader("jpeg-data")), ContentType: "image/jpeg", ContentLength: 9}, nil
			case "/images/missing":
				return nil, core.ErrNotFound
			case "/images/down":
				return nil, core.ErrUnavailable
			default:
				return nil, errors.New("db failed")
			}
		},
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/images/ok", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "jpeg-data" {
		t.Fatalf("ok: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "image/jpeg" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers = %v", rec.Header())
	}

	for path, want := range map[string]int{
		"/images/missing": http.StatusNotFound,
		"/images/down":    http.StatusBadGateway,
		"/images/err":     http.StatusInternalServerError,
	} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: status = %d, want %d", path, rec.Code, want)
		}
	}
}
