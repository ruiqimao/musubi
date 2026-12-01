package auth

import (
	"bytes"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
)

// RequireAuth rejects requests without a valid Bearer access token.
func (a *Authenticator) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			rejectUnauthorized(w)
			return
		}

		hash := hashToken(token)
		s, err := a.db.Queries().GetAccessTokenSession(r.Context(), dbgen.GetAccessTokenSessionParams{
			Hash: hash,
			Now:  time.Now().Unix(),
		})
		if errors.Is(err, sql.ErrNoRows) {
			rejectUnauthorized(w)
			return
		}
		if err != nil {
			slog.Error("Failed to authenticate request", "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		// Using the access token from the last refresh confirms the client
		// received it, closing the retry window for the previous refresh token.
		if bytes.Equal(s.PendingAccessHash, hash) {
			err := a.db.Queries().ConfirmSession(r.Context(), dbgen.ConfirmSessionParams{
				ID:                s.ID,
				PendingAccessHash: hash,
			})
			if err != nil {
				slog.Error("Failed to confirm session", "error", err)
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "bearer") || token == "" || strings.Contains(token, " ") {
		return "", false
	}
	return token, true
}

func rejectUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}
