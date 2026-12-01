package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
)

var errInvalidGrant = errors.New("invalid_grant")

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	UserID       string `json:"user_id"`
}

type tokenErrorResponse struct {
	Error string `json:"error"`
}

func (a *Authenticator) handleToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/x-www-form-urlencoded" {
		writeTokenError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		writeTokenError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	form, err := valuesToMap(r.PostForm)
	if err != nil {
		writeTokenError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if form["client_id"] != clientID {
		writeTokenError(w, http.StatusBadRequest, "invalid_client")
		return
	}

	var accessToken, refreshToken string
	switch form["grant_type"] {
	case "authorization_code":
		accessToken, refreshToken, err = a.exchangeCode(r.Context(), form["code"], form["redirect_uri"], form["code_verifier"])
	case "refresh_token":
		accessToken, refreshToken, err = a.refresh(r.Context(), form["refresh_token"])
	default:
		writeTokenError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}

	switch {
	case errors.Is(err, errInvalidGrant):
		writeTokenError(w, http.StatusBadRequest, "invalid_grant")
	case err != nil:
		slog.Error("Token grant failed", "grant_type", form["grant_type"], "error", err)
		writeTokenError(w, http.StatusInternalServerError, "server_error")
	default:
		json.MarshalWrite(w, tokenResponse{
			AccessToken:  accessToken,
			TokenType:    "Bearer",
			ExpiresIn:    int64(a.cfg.AccessTokenTTL / time.Second),
			RefreshToken: refreshToken,
			UserID:       a.cfg.UserID,
		})
	}
}

func (a *Authenticator) exchangeCode(ctx context.Context, code, redirectURI, verifier string) (string, string, error) {
	// Codes are single-use: taking one consumes it even if verification fails.
	entry, ok := a.codes.take(code)
	if !ok || redirectURI != entry.redirectURI || !verifyPKCE(verifier, entry.codeChallenge) {
		return "", "", errInvalidGrant
	}

	now := time.Now()
	sessionID, refreshToken, accessToken := rand.Text(), rand.Text(), rand.Text()
	err := a.db.Tx(ctx, func(tx *db.Tx) error {
		if err := tx.CreateSession(ctx, dbgen.CreateSessionParams{
			ID:          sessionID,
			ExpiresAt:   now.Add(a.cfg.RefreshTokenTTL).Unix(),
			RefreshHash: hashToken(refreshToken),
		}); err != nil {
			return err
		}
		return tx.CreateAccessToken(ctx, dbgen.CreateAccessTokenParams{
			Hash:      hashToken(accessToken),
			SessionID: sessionID,
			ExpiresAt: now.Add(a.cfg.AccessTokenTTL).Unix(),
		})
	})
	if err != nil {
		return "", "", err
	}
	return accessToken, refreshToken, nil
}

func (a *Authenticator) refresh(ctx context.Context, presentedToken string) (string, string, error) {
	if presentedToken == "" {
		return "", "", errInvalidGrant
	}
	now := time.Now()
	presented := hashToken(presentedToken)
	refreshToken, accessToken := rand.Text(), rand.Text()
	accessHash := hashToken(accessToken)

	var sessionID string
	reused := false
	err := a.db.Tx(ctx, func(tx *db.Tx) error {
		s, err := tx.GetSessionByRefreshHash(ctx, presented)
		if err != nil {
			return err
		}
		if now.Unix() >= s.ExpiresAt {
			return sql.ErrNoRows
		}
		sessionID = s.ID

		previous := s.PreviousRefreshHash
		switch {
		case bytes.Equal(presented, s.RefreshHash):
			previous = s.RefreshHash
		case s.PendingAccessHash != nil:
			// The client never received the last refresh response. Replace the
			// access token it never got and keep accepting the previous token.
			if err := tx.DeleteAccessToken(ctx, s.PendingAccessHash); err != nil {
				return err
			}
		default:
			// The previous token came back after the client confirmed the new
			// one. Commit the deletion and report invalid_grant afterward.
			reused = true
			return tx.DeleteSession(ctx, s.ID)
		}

		if err := tx.RotateSession(ctx, dbgen.RotateSessionParams{
			RefreshHash:         hashToken(refreshToken),
			PreviousRefreshHash: previous,
			PendingAccessHash:   accessHash,
			ExpiresAt:           now.Add(a.cfg.RefreshTokenTTL).Unix(),
			ID:                  s.ID,
		}); err != nil {
			return err
		}
		return tx.CreateAccessToken(ctx, dbgen.CreateAccessTokenParams{
			Hash:      accessHash,
			SessionID: s.ID,
			ExpiresAt: now.Add(a.cfg.AccessTokenTTL).Unix(),
		})
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", "", errInvalidGrant
	case err != nil:
		return "", "", err
	case reused:
		slog.Warn("Rotated refresh token presented again; session revoked", "session_id", sessionID)
		return "", "", errInvalidGrant
	default:
		return accessToken, refreshToken, nil
	}
}

func writeTokenError(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	json.MarshalWrite(w, tokenErrorResponse{Error: code})
}
