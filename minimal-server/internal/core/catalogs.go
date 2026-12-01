package core

import (
	"context"
	"database/sql"
	"errors"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func (s *Service) GetCatalogFilters(ctx context.Context, catalogID string) ([]*musubiv1.FilterGroup, error) {
	cat, src, err := s.resolveCatalog(ctx, catalogID)
	if err != nil {
		return nil, err
	}
	groups, err := src.GetCatalogFilters(ctx, cat.UpstreamID)
	if err != nil {
		return nil, mapSourceError(err)
	}
	return groups, nil
}

func (s *Service) Browse(ctx context.Context, req *musubiv1.BrowseRequest) (*musubiv1.BrowseResponse, error) {
	cat, src, err := s.resolveCatalog(ctx, req.GetCatalogId())
	if err != nil {
		return nil, err
	}
	upstream := proto.CloneOf(req)
	upstream.CatalogId = proto.String(cat.UpstreamID)
	if m, ok := upstream.Mode.(*musubiv1.BrowseRequest_ListingId); ok {
		up, err := s.db.Queries().LookupUpstreamID(ctx, m.ListingId)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (up.Kind != db.KindListing || up.SourceID != cat.SourceID)) {
			return nil, ErrInvalidArgument
		}
		if err != nil {
			return nil, err
		}
		m.ListingId = up.UpstreamID
	}
	res, err := src.Browse(ctx, upstream)
	if err != nil {
		return nil, mapSourceError(err)
	}
	err = s.db.Tx(ctx, func(tx *db.Tx) error {
		for _, e := range res.GetEntries() {
			id, err := tx.LocalID(ctx, cat.SourceID, db.KindSeries, e.GetSeriesId())
			if err != nil {
				return err
			}
			e.SeriesId = proto.String(id)
			if e.Cover, err = registerImage(ctx, tx, cat.SourceID, e.GetCover()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// resolveCatalog returns an exposed catalog and its configured source.
func (s *Service) resolveCatalog(ctx context.Context, id string) (dbgen.Catalog, source.Source, error) {
	cat, err := s.db.Queries().GetCatalog(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return cat, nil, ErrNotFound
	}
	if err != nil {
		return cat, nil, err
	}
	src, ok := s.registry.Get(cat.SourceID)
	if !ok {
		return cat, nil, ErrNotFound
	}
	return cat, src, nil
}
