package server

import (
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1/musubiv1connect"
	"github.com/ruiqimao/musubi/minimal-server/internal/auth"
	"github.com/ruiqimao/musubi/minimal-server/internal/config"
	"github.com/ruiqimao/musubi/minimal-server/internal/core"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
)

func TestRoutesAndAuthMiddleware(t *testing.T) {
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "musubi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	hash := auth.HashPassword("secret")
	cfg := &config.Config{
		Server: config.Server{PublicURL: "https://musubi.example.com"},
		Auth: config.Auth{
			UserID:          "u1",
			Username:        "admin",
			PasswordHash:    hash,
			RedirectURIs:    []string{"musubi://auth/callback"},
			RefreshTokenTTL: 24 * time.Hour,
			AccessTokenTTL:  time.Hour,
		},
		Sync: config.Sync{MaxTombstones: 100, WatchHeartbeat: 15 * time.Second},
	}
	authenticator, err := auth.NewAuthenticator(t.Context(), d, cfg.Auth, cfg.Server.PublicURL)
	if err != nil {
		t.Fatal(err)
	}
	svc := core.New(d, source.NewRegistry(), core.Config{
		DownloadsDir:         t.TempDir(),
		DownloadTTL:          time.Hour,
		DownloadBuildTimeout: time.Minute,
		MaxTombstones:        100,
	})
	h := New(cfg, authenticator, svc).Handler()

	// /.well-known/oauth-authorization-server is public.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, auth.MetadataPath, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"authorization_endpoint":"https://musubi.example.com/auth/authorize"`) || !strings.Contains(rec.Body.String(), `"token_endpoint":"https://musubi.example.com/auth/token"`) {
		t.Fatalf("%s: status=%d body=%q", auth.MetadataPath, rec.Code, rec.Body.String())
	}

	// Connect RPCs and /images/* require Bearer auth.
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/musubi.v1.MetadataService/GetServerInfo", strings.NewReader("{}")),
		httptest.NewRequest(http.MethodGet, "/images/abc", nil),
	} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", req.Method, req.URL.Path, rec.Code)
		}
	}

	// /downloads/* is unauthenticated (token in URL); unknown token returns 404, not 401.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/downloads/unknown", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/downloads/unknown: status = %d, want 404", rec.Code)
	}
}

func TestRunShutdownEndsWatchStreams(t *testing.T) {
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "musubi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	cfg := &config.Config{
		Server: config.Server{Host: "127.0.0.1", Port: port, PublicURL: "http://127.0.0.1"},
		Auth:   config.Auth{PasswordHash: auth.HashPassword("secret"), AccessTokenTTL: time.Hour},
		Sync:   config.Sync{WatchHeartbeat: time.Hour},
	}
	authenticator, err := auth.NewAuthenticator(t.Context(), d, cfg.Auth, cfg.Server.PublicURL)
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour).Unix()
	tokenHash := sha256.Sum256([]byte("token"))
	if err := errors.Join(
		d.Queries().CreateSession(t.Context(), dbgen.CreateSessionParams{ID: "s1", ExpiresAt: expires, RefreshHash: []byte("r")}),
		d.Queries().CreateAccessToken(t.Context(), dbgen.CreateAccessTokenParams{Hash: tokenHash[:], SessionID: "s1", ExpiresAt: expires}),
	); err != nil {
		t.Fatal(err)
	}
	svc := core.New(d, source.NewRegistry(), core.Config{DownloadsDir: t.TempDir(), DownloadTTL: time.Hour, MaxTombstones: 100})

	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() { errc <- New(cfg, authenticator, svc).Run(ctx) }()

	client := musubiv1connect.NewSyncServiceClient(http.DefaultClient, "http://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	req := connect.NewRequest(&musubiv1.WatchRequest{})
	req.Header().Set("Authorization", "Bearer token")
	var stream *connect.ServerStreamForClient[musubiv1.WatchResponse]
	for range 50 {
		if stream, err = client.Watch(t.Context(), req); err == nil && stream.Receive() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if stream == nil || stream.Msg() == nil {
		t.Fatalf("Watch did not start: %v", err)
	}
	defer stream.Close()

	cancel()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after shutdown with an open Watch stream")
	}
}
