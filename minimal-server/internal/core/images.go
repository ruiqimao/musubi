package core

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"google.golang.org/protobuf/proto"
)

const imagesPrefix = "/images/"

// registerImage maps an upstream image reference into id_map and returns the
// local /images/<id> path that serves it.
func registerImage(ctx context.Context, tx *db.Tx, sourceID string, ref *musubiv1.ImageRef) (*musubiv1.ImageRef, error) {
	if ref == nil {
		return nil, nil
	}
	id, err := tx.LocalID(ctx, sourceID, db.KindImage, ref.GetPath())
	if err != nil {
		return nil, err
	}
	return &musubiv1.ImageRef{Path: proto.String(imagesPrefix + id)}, nil
}

// FetchImage resolves an /images/<id> path and streams the image
// from its configured source.
func (s *Service) FetchImage(ctx context.Context, path string) (*Image, error) {
	id, ok := strings.CutPrefix(path, imagesPrefix)
	if !ok || id == "" {
		return nil, ErrNotFound
	}
	up, err := s.db.Queries().LookupUpstreamID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && up.Kind != db.KindImage) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	src, ok := s.registry.Get(up.SourceID)
	if !ok {
		return nil, ErrNotFound
	}
	img, err := src.FetchImage(ctx, up.UpstreamID)
	if err != nil {
		return nil, mapSourceError(err)
	}
	if !strings.HasPrefix(img.ContentType, "image/") {
		img.Body.Close()
		slog.Warn("Source returned a non-image", "content_type", img.ContentType)
		return nil, ErrUnavailable
	}
	return img, nil
}
