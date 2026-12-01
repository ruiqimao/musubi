package core

import (
	"context"
	"log/slog"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
)

const maxSyncChanges = 500

func (s *Service) Sync(ctx context.Context, sinceState string, maxChanges uint32) (*musubiv1.SyncResponse, error) {
	limit := int64(maxChanges)
	if limit <= 0 || limit > maxSyncChanges {
		limit = maxSyncChanges
	}
	res := &musubiv1.SyncResponse{}
	err := s.db.Tx(ctx, func(tx *db.Tx) error {
		st, err := tx.GetSyncState(ctx)
		if err != nil {
			return err
		}
		since, ok := parseSyncState(sinceState, st.Epoch, st.MinSeq, st.Seq)
		if !ok {
			res.Result = &musubiv1.SyncResponse_Resync_{Resync: &musubiv1.SyncResponse_Resync{}}
			return nil
		}
		page, err := syncPage(ctx, tx, st, since, limit)
		res.Result = &musubiv1.SyncResponse_Page_{Page: page}
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// SyncState returns the current head state token ("<epoch>:<seq>").
func (s *Service) SyncState(ctx context.Context) (string, error) {
	st, err := s.db.Queries().GetSyncState(ctx)
	if err != nil {
		return "", err
	}
	return formatSyncState(st.Epoch, st.Seq), nil
}

// SubscribeWatch returns a channel signaled whenever synced state changes,
// and a function to unsubscribe.
func (s *Service) SubscribeWatch() (<-chan struct{}, func()) {
	return s.hub.Subscribe()
}

// RunTombstoneTrim trims excess tombstones on startup and hourly until ctx is done.
func (s *Service) RunTombstoneTrim(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := s.trimTombstones(ctx); err != nil && ctx.Err() == nil {
			slog.Error("Failed to trim sync tombstones", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) trimTombstones(ctx context.Context) error {
	return s.db.Tx(ctx, func(tx *db.Tx) error {
		return tx.TrimTombstones(ctx, s.cfg.MaxTombstones)
	})
}
