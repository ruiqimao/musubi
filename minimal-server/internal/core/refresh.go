package core

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

const refreshProgressEvery = time.Second

// StartRefresh requests a library refresh. It is a no-op if one is already pending or running.
func (s *Service) StartRefresh() {
	select {
	case s.refreshTrigger <- struct{}{}:
	default:
	}
}

// RunRefresh reconciles catalogs on startup and refreshes the library when
// StartRefresh is called or on RefreshInterval (when positive), until ctx is done.
func (s *Service) RunRefresh(ctx context.Context) {
	if err := s.setRefreshProgress(ctx, false, -1, -1); err != nil {
		slog.Error("Failed to reset library refresh", "error", err)
	}
	s.reconcileCatalogs(ctx)
	for {
		var due <-chan time.Time
		var timer *time.Timer
		if wait, ok := s.nextRefreshWait(ctx); ok {
			timer = time.NewTimer(wait)
			due = timer.C
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-s.refreshTrigger:
		case <-due:
		}
		if timer != nil {
			timer.Stop()
		}
		s.refreshLibrary(ctx)
	}
}

func (s *Service) nextRefreshWait(ctx context.Context) (time.Duration, bool) {
	if s.cfg.RefreshInterval <= 0 {
		return 0, false
	}
	row, err := s.db.Queries().GetLibraryRefresh(ctx)
	if err != nil {
		slog.Error("Failed to read refresh schedule", "error", err)
		return 0, false
	}
	if row.Started == 0 {
		return 0, true
	}
	next := time.Unix(row.Started, 0).Add(s.cfg.RefreshInterval)
	return max(0, time.Until(next)), true
}

func (s *Service) refreshLibrary(ctx context.Context) {
	slog.Info("Library refresh started")
	if err := s.db.Queries().SetRefreshStarted(ctx, time.Now().Unix()); err != nil {
		slog.Error("Failed to record refresh start", "error", err)
	}
	if err := s.setRefreshProgress(ctx, true, 0, 0); err != nil {
		slog.Error("Failed to record library refresh", "error", err)
	}
	s.reconcileCatalogs(ctx)

	ids, err := s.db.Queries().ListLibrarySeriesIDs(ctx)
	if err != nil {
		slog.Error("Failed to list library series", "error", err)
	}
	total := int64(len(ids))
	last := time.Now()
	for i, id := range ids {
		if ctx.Err() != nil {
			return
		}
		if _, err := s.fetchSeries(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
			slog.Warn("Failed to refresh series", "series_id", id, "error", err)
		}
		if time.Since(last) >= refreshProgressEvery {
			last = time.Now()
			if err := s.setRefreshProgress(ctx, true, int64(i+1), total); err != nil {
				slog.Error("Failed to record library refresh", "error", err)
			}
		}
	}
	if err := s.setRefreshProgress(ctx, false, total, total); err != nil {
		slog.Error("Failed to record library refresh", "error", err)
	}
	slog.Info("Library refresh finished", "series", total)
}

func (s *Service) setRefreshProgress(ctx context.Context, running bool, processed, total int64) error {
	var changed bool
	err := s.db.Tx(ctx, func(tx *db.Tx) error {
		cur, err := tx.GetLibraryRefresh(ctx)
		if err != nil {
			return err
		}
		if processed < 0 {
			processed, total = cur.Processed, cur.Total
		}
		if cur.Running == running && cur.Processed == processed && cur.Total == total {
			return nil
		}
		seq, err := tx.NextSeq(ctx)
		if err != nil {
			return err
		}
		changed = true
		return tx.SetLibraryRefresh(ctx, dbgen.SetLibraryRefreshParams{
			Running: running, Processed: processed, Total: total, Seq: seq,
		})
	})
	if err == nil && changed {
		s.hub.Notify()
	}
	return err
}

// reconcileCatalogs aligns exposed catalogs with the configured sources.
// Catalogs of sources removed from config are tombstoned non-destructively;
// sources that fail to respond have their existing catalogs left alone.
func (s *Service) reconcileCatalogs(ctx context.Context) {
	var changed bool
	if err := s.db.Tx(ctx, func(tx *db.Tx) error {
		rows, err := tx.ListAllCatalogs(ctx)
		if err != nil {
			return err
		}
		for _, c := range rows {
			if _, ok := s.registry.Get(c.SourceID); !ok {
				if err := removeCatalog(ctx, tx, c.ID); err != nil {
					return err
				}
				changed = true
			}
		}
		return nil
	}); err != nil {
		slog.Error("Failed to prune removed source catalogs", "error", err)
	}

	for _, sourceID := range s.registry.IDs() {
		if ctx.Err() != nil {
			return
		}
		src, ok := s.registry.Get(sourceID)
		if !ok {
			continue
		}
		c, err := s.reconcileSource(ctx, sourceID, src)
		if err != nil {
			slog.Warn("Failed to refresh source catalogs", "source_id", sourceID, "error", err)
			continue
		}
		changed = changed || c
	}
	if changed {
		s.hub.Notify()
	}
}

func (s *Service) reconcileSource(ctx context.Context, sourceID string, src source.Source) (bool, error) {
	catalogs, err := src.ListCatalogs(ctx)
	if err != nil {
		return false, err
	}
	upstream := make(map[string]*musubiv1.Catalog, len(catalogs))
	for _, c := range catalogs {
		upstream[c.GetId()] = c
	}
	var changed bool
	err = s.db.Tx(ctx, func(tx *db.Tx) error {
		for _, up := range catalogs {
			c, err := putCatalog(ctx, tx, sourceID, up)
			if err != nil {
				return err
			}
			changed = changed || c
		}
		existing, err := tx.ListSourceCatalogs(ctx, sourceID)
		if err != nil {
			return err
		}
		for _, c := range existing {
			if _, ok := upstream[c.UpstreamID]; !ok {
				if err := removeCatalog(ctx, tx, c.ID); err != nil {
					return err
				}
				changed = true
			}
		}
		return nil
	})
	return changed, err
}

func putCatalog(ctx context.Context, tx *db.Tx, sourceID string, upstream *musubiv1.Catalog) (bool, error) {
	localID, err := tx.LocalID(ctx, sourceID, db.KindCatalog, upstream.GetId())
	if err != nil {
		return false, err
	}
	c := proto.CloneOf(upstream)
	c.Id = proto.String(localID)
	for _, l := range c.GetListings() {
		id, err := tx.LocalID(ctx, sourceID, db.KindListing, l.GetId())
		if err != nil {
			return false, err
		}
		l.Id = proto.String(id)
	}
	data, err := proto.MarshalOptions{Deterministic: true}.Marshal(c)
	if err != nil {
		return false, err
	}
	existing, err := tx.GetCatalog(ctx, localID)
	if err == nil && bytes.Equal(existing.Data, data) {
		return false, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	seq, err := tx.NextSeq(ctx)
	if err != nil {
		return false, err
	}
	if err := tx.UpsertCatalog(ctx, dbgen.UpsertCatalogParams{
		ID: localID, SourceID: sourceID, UpstreamID: upstream.GetId(), Title: c.GetTitle(), Data: data, Seq: seq,
	}); err != nil {
		return false, err
	}
	if err := tx.DeleteTombstone(ctx, localID); err != nil {
		return false, err
	}
	return true, nil
}

func removeCatalog(ctx context.Context, tx *db.Tx, id string) error {
	seq, err := tx.NextSeq(ctx)
	if err != nil {
		return err
	}
	if err := tx.DeleteCatalog(ctx, id); err != nil {
		return err
	}
	return tx.PutTombstone(ctx, db.TombstoneCatalog, id, "", seq)
}
