package auth

import (
	"context"
	"log/slog"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/db"
)

const cleanupInterval = time.Hour

// RunCleanup deletes expired access tokens and sessions until ctx is done.
func (a *Authenticator) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()

	for {
		if err := a.deleteExpired(ctx); err != nil && ctx.Err() == nil {
			slog.Error("Failed to delete expired sessions", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *Authenticator) deleteExpired(ctx context.Context) error {
	now := time.Now().Unix()
	return a.db.Tx(ctx, func(tx *db.Tx) error {
		if err := tx.DeleteExpiredAccessTokens(ctx, now); err != nil {
			return err
		}
		return tx.DeleteExpiredSessions(ctx, now)
	})
}
