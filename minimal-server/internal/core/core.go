// Package core implements the domain logic between the API handlers and the
// database and upstream sources.
package core

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"golang.org/x/sync/singleflight"
)

// Domain sentinel errors returned by Service methods and mapped to transport
// status codes by the API layer.
var (
	ErrNotFound           = errors.New("not found")
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrFailedPrecondition = errors.New("failed precondition")
	ErrUnavailable        = errors.New("source unavailable")
)

// Image is a streamed image fetched from an upstream source.
type Image = source.Image

// Config configures Service behavior beyond the database and source registry.
type Config struct {
	DownloadsDir         string
	DownloadTTL          time.Duration
	DownloadBuildTimeout time.Duration
	MaxTombstones        int
	RefreshInterval      time.Duration
}

// Service owns the database, upstream source registry, and sync notifications.
type Service struct {
	db             *db.Database
	registry       *source.Registry
	cfg            Config
	hub            WatchHub
	downloadBuilds singleflight.Group
	refreshTrigger chan struct{}
}

func New(database *db.Database, registry *source.Registry, cfg Config) *Service {
	return &Service{
		db:             database,
		registry:       registry,
		cfg:            cfg,
		refreshTrigger: make(chan struct{}, 1),
	}
}

func mapSourceError(err error) error {
	switch {
	case errors.Is(err, source.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, source.ErrInvalidArgument):
		return ErrInvalidArgument
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	}
	slog.Warn("Source request failed", "error", err)
	return ErrUnavailable
}
