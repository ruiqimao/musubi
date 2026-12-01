package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

// Images streams upstream images for paths returned by core.Service.
type Images struct {
	fetch func(context.Context, string) (*core.Image, error)
}

func NewImages(svc *core.Service) *Images {
	return &Images{fetch: svc.FetchImage}
}

func (i *Images) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	img, err := i.fetch(ctx, r.URL.Path)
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
		slog.Error("Failed to fetch image", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer img.Body.Close()
	h := w.Header()
	h.Set("Content-Type", img.ContentType)
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("X-Content-Type-Options", "nosniff")
	if img.ContentLength >= 0 {
		h.Set("Content-Length", strconv.FormatInt(img.ContentLength, 10))
	}
	io.Copy(w, img.Body)
}
