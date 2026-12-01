package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

func TestDownloadsHandler(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "ch.zip")
	if err := os.WriteFile(archive, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	modTime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	h := &Downloads{
		open: func(_ context.Context, path string) (*os.File, time.Time, error) {
			switch path {
			case "/downloads/ok":
				f, err := os.Open(archive)
				return f, modTime, err
			case "/downloads/missing":
				return nil, time.Time{}, core.ErrNotFound
			case "/downloads/down":
				return nil, time.Time{}, core.ErrUnavailable
			default:
				return nil, time.Time{}, errors.New("io failure")
			}
		},
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/downloads/ok", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "0123456789" {
		t.Fatalf("ok: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/zip" || rec.Header().Get("Content-Length") != "10" {
		t.Fatalf("headers = %v", rec.Header())
	}

	// Range resume returns 206 Partial Content.
	req := httptest.NewRequest(http.MethodGet, "/downloads/ok", nil)
	req.Header.Set("Range", "bytes=4-7")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "4567" {
		t.Fatalf("range: status=%d body=%q", rec.Code, rec.Body.String())
	}

	for path, want := range map[string]int{
		"/downloads/missing": http.StatusNotFound,
		"/downloads/down":    http.StatusBadGateway,
		"/downloads/err":     http.StatusInternalServerError,
	} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: status = %d, want %d", path, rec.Code, want)
		}
	}
}
