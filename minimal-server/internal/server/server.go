package server

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1/musubiv1connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/api"
	"github.com/ruiqimao/musubi/minimal-server/internal/auth"
	"github.com/ruiqimao/musubi/minimal-server/internal/config"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
)

const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	shutdownTimeout   = 5 * time.Second
)

type Server struct {
	cfg         *config.Config
	auth        *auth.Authenticator
	svc         *core.Service
	router      chi.Router
	stopWatches context.CancelFunc
}

func New(cfg *config.Config, authenticator *auth.Authenticator, svc *core.Service) *Server {
	watches, stopWatches := context.WithCancel(context.Background())
	r := chi.NewRouter()
	r.Get(auth.MetadataPath, authenticator.HandleMetadata)
	r.Mount("/auth", authenticator.Router())

	mount := func(path string, handler http.Handler) {
		r.Handle(path+"*", authenticator.RequireAuth(handler))
	}
	mount(musubiv1connect.NewMetadataServiceHandler(&api.Metadata{}))
	mount(musubiv1connect.NewCatalogServiceHandler(api.NewCatalogs(svc)))
	mount(musubiv1connect.NewSeriesServiceHandler(api.NewSeries(svc)))
	mount(musubiv1connect.NewLibraryServiceHandler(api.NewLibrary(svc)))
	mount(musubiv1connect.NewHistoryServiceHandler(api.NewHistory(svc)))
	mount(musubiv1connect.NewSyncServiceHandler(api.NewSync(svc, cfg.Sync.WatchHeartbeat, watches.Done())))

	r.Method(http.MethodGet, "/images/*", authenticator.RequireAuth(api.NewImages(svc)))
	downloads := api.NewDownloads(svc)
	r.Method(http.MethodGet, "/downloads/*", downloads)
	r.Method(http.MethodHead, "/downloads/*", downloads)

	return &Server{cfg: cfg, auth: authenticator, svc: svc, router: r, stopWatches: stopWatches}
}

func (s *Server) Handler() http.Handler { return s.router }

func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", net.JoinHostPort(s.cfg.Server.Host, strconv.Itoa(s.cfg.Server.Port)))
	if err != nil {
		return err
	}

	runCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()

	wg.Go(func() { s.auth.RunCleanup(runCtx) })
	wg.Go(func() { s.svc.RunDownloadCleanup(runCtx) })
	wg.Go(func() { s.svc.RunRefresh(runCtx) })
	wg.Go(func() { s.svc.RunTombstoneTrim(runCtx) })

	srv := &http.Server{
		Handler:           s.router,
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
	// Shutdown waits for handlers to return, and Watch streams never do on their own.
	srv.RegisterOnShutdown(s.stopWatches)

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	slog.Info("Server listening", "addr", ln.Addr().String())

	select {
	case err := <-errc:
		return err
	case <-runCtx.Done():
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	return srv.Shutdown(shutdownCtx)
}
