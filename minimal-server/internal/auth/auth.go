package auth

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruiqimao/musubi/minimal-server/internal/config"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
)

// MetadataPath is the RFC 8414 OAuth 2.0 Authorization Server Metadata path.
const MetadataPath = "/.well-known/oauth-authorization-server"

const (
	clientID   = "musubi"
	flowTTL    = 10 * time.Minute
	codeTTL    = time.Minute
	maxPending = 1000
)

type flow struct {
	redirectURI   string
	state         string
	codeChallenge string
}

type authCode struct {
	redirectURI   string
	codeChallenge string
}

type metadataResponse struct {
	Issuer                        string   `json:"issuer"`
	AuthorizationEndpoint         string   `json:"authorization_endpoint"`
	TokenEndpoint                 string   `json:"token_endpoint"`
	ResponseTypesSupported        []string `json:"response_types_supported"`
	GrantTypesSupported           []string `json:"grant_types_supported"`
	CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
	TokenEndpointAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
}

type Authenticator struct {
	db        *db.Database
	cfg       config.Auth
	publicURL string
	flows     *pendingMap[flow]
	codes     *pendingMap[authCode]
}

func NewAuthenticator(ctx context.Context, database *db.Database, cfg config.Auth, publicURL string) (*Authenticator, error) {
	if err := validatePasswordHash(cfg.PasswordHash); err != nil {
		return nil, fmt.Errorf("invalid auth.password_hash: %w", err)
	}
	if err := syncPasswordDigest(ctx, database, hashToken(cfg.PasswordHash)); err != nil {
		return nil, fmt.Errorf("failed to sync password digest: %w", err)
	}

	return &Authenticator{
		db:        database,
		cfg:       cfg,
		publicURL: publicURL,
		flows:     newPendingMap[flow](maxPending, flowTTL),
		codes:     newPendingMap[authCode](maxPending, codeTTL),
	}, nil
}

// syncPasswordDigest revokes all existing sessions whenever auth.password_hash
// changes between runs.
func syncPasswordDigest(ctx context.Context, database *db.Database, digest []byte) error {
	return database.Tx(ctx, func(tx *db.Tx) error {
		stored, err := tx.GetPasswordHashDigest(ctx)
		if err != nil {
			return err
		}
		if bytes.Equal(stored, digest) {
			return nil
		}
		if err := tx.DeleteAllSessions(ctx); err != nil {
			return err
		}
		return tx.SetPasswordHashDigest(ctx, digest)
	})
}

func (a *Authenticator) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/authorize", a.handleAuthorize)
	r.Method(http.MethodPost, "/authorize", http.NewCrossOriginProtection().Handler(http.HandlerFunc(a.handleAuthorizeSubmit)))
	r.Post("/token", a.handleToken)
	return r
}

// HandleMetadata serves the RFC 8414 OAuth 2.0 Authorization Server Metadata document.
func (a *Authenticator) HandleMetadata(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.MarshalWrite(w, metadataResponse{
		Issuer:                        a.publicURL,
		AuthorizationEndpoint:         a.publicURL + "/auth/authorize",
		TokenEndpoint:                 a.publicURL + "/auth/token",
		ResponseTypesSupported:        []string{"code"},
		GrantTypesSupported:           []string{"authorization_code", "refresh_token"},
		CodeChallengeMethodsSupported: []string{"S256"},
		TokenEndpointAuthMethods:      []string{"none"},
	})
}
