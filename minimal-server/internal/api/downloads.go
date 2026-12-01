package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

// Downloads serves chapter ZIP archives at paths created by CreateChapterDownloads.
type Downloads struct {
	open func(context.Context, string) (*os.File, time.Time, error)
}

func NewDownloads(svc *core.Service) *Downloads {
	return &Downloads{open: svc.OpenDownload}
}

func (d *Downloads) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	f, modTime, err := d.open(ctx, r.URL.Path)
	switch {
	case errors.Is(err, core.ErrNotFound):
		http.NotFound(w, r)
		return
	case ctx.Err() != nil:
		return
	case errors.Is(err, core.ErrUnavailable):
		http.Error(w, "source unavailable", http.StatusBadGateway)
		return
	case err != nil:
		slog.Error("Failed to open download archive", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/zip")
	http.ServeContent(w, r, "", modTime, f)
}
