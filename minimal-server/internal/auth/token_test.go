package auth

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/db"
)

const testVerifier = "test-verifier-1234567890"

func issueAuthCode(t *testing.T, a *Authenticator) string {
	t.Helper()
	flowID := startAuthorizeFlow(t, a)
	rec := postAuthorize(a, url.Values{"flow": {flowID}, "username": {"admin"}, "password": {"secret"}})
	if rec.Code != http.StatusFound {
		t.Fatalf("POST /authorize status = %d, want 302", rec.Code)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return loc.Query().Get("code")
}

func postToken(a *Authenticator, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	a.Router().ServeHTTP(rec, req)
	return rec
}

func decodeToken(t *testing.T, rec *httptest.ResponseRecorder) tokenResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /token status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var tok tokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tok); err != nil {
		t.Fatal(err)
	}
	return tok
}

func callProtected(a *Authenticator, bearer string) int {
	h := a.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api", nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestTokenCodeExchangeAndRequireAuth(t *testing.T) {
	a, err := NewAuthenticator(t.Context(), openTestDB(t), testAuthConfig(HashPassword("secret")), "https://musubi.example.com")
	if err != nil {
		t.Fatal(err)
	}

	// Wrong PKCE verifier fails and consumes the code.
	badCode := issueAuthCode(t, a)
	rec := postToken(a, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"musubi"},
		"code": {badCode}, "redirect_uri": {"musubi://auth/callback"}, "code_verifier": {"wrong"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad verifier status = %d, want 400", rec.Code)
	}

	// Valid exchange returns tokens + user_id and works with RequireAuth.
	code := issueAuthCode(t, a)
	tok := decodeToken(t, postToken(a, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"musubi"},
		"code": {code}, "redirect_uri": {"musubi://auth/callback"}, "code_verifier": {testVerifier},
	}))
	if tok.UserID != "user-1" || tok.AccessToken == "" || tok.RefreshToken == "" {
		t.Fatalf("unexpected token response: %+v", tok)
	}
	if status := callProtected(a, tok.AccessToken); status != http.StatusOK {
		t.Fatalf("RequireAuth(valid) = %d, want 200", status)
	}
	if status := callProtected(a, ""); status != http.StatusUnauthorized {
		t.Fatalf("RequireAuth(empty) = %d, want 401", status)
	}

	// Reusing the code fails.
	rec = postToken(a, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"musubi"},
		"code": {code}, "redirect_uri": {"musubi://auth/callback"}, "code_verifier": {testVerifier},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reused code status = %d, want 400", rec.Code)
	}
}

func TestTokenRefreshGraceAndReplayRevocation(t *testing.T) {
	a, err := NewAuthenticator(t.Context(), openTestDB(t), testAuthConfig(HashPassword("secret")), "https://musubi.example.com")
	if err != nil {
		t.Fatal(err)
	}

	tok1 := decodeToken(t, postToken(a, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"musubi"},
		"code": {issueAuthCode(t, a)}, "redirect_uri": {"musubi://auth/callback"}, "code_verifier": {testVerifier},
	}))

	// First refresh issues tok2 with pending_access_hash = hash(tok2.AccessToken).
	tok2 := decodeToken(t, postToken(a, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {"musubi"}, "refresh_token": {tok1.RefreshToken},
	}))

	// Simulating a dropped response: retrying tok1.RefreshToken before using
	// tok2.AccessToken succeeds and revokes the lost tok2.AccessToken.
	tok3 := decodeToken(t, postToken(a, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {"musubi"}, "refresh_token": {tok1.RefreshToken},
	}))
	if status := callProtected(a, tok2.AccessToken); status != http.StatusUnauthorized {
		t.Fatalf("replaced pending access token status = %d, want 401", status)
	}

	// Using tok3.AccessToken confirms the session and closes the retry window.
	if status := callProtected(a, tok3.AccessToken); status != http.StatusOK {
		t.Fatalf("tok3 access token status = %d, want 200", status)
	}

	// Replaying tok1.RefreshToken now revokes the entire session.
	rec := postToken(a, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {"musubi"}, "refresh_token": {tok1.RefreshToken},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("replayed refresh status = %d, want 400", rec.Code)
	}
	if status := callProtected(a, tok3.AccessToken); status != http.StatusUnauthorized {
		t.Fatalf("revoked session access token status = %d, want 401", status)
	}
}

func TestTokenExpiryAndCleanup(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "musubi.db")
	hash := HashPassword("secret")

	synctest.Test(t, func(t *testing.T) {
		d, err := db.Open(t.Context(), dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()

		a, err := NewAuthenticator(t.Context(), d, testAuthConfig(hash), "https://musubi.example.com")
		if err != nil {
			t.Fatal(err)
		}

		tok := decodeToken(t, postToken(a, url.Values{
			"grant_type": {"authorization_code"}, "client_id": {"musubi"},
			"code": {issueAuthCode(t, a)}, "redirect_uri": {"musubi://auth/callback"}, "code_verifier": {testVerifier},
		}))

		time.Sleep(time.Hour)
		if status := callProtected(a, tok.AccessToken); status != http.StatusUnauthorized {
			t.Fatalf("expired access token status = %d, want 401", status)
		}
		if err := a.deleteExpired(t.Context()); err != nil {
			t.Fatal(err)
		}

		time.Sleep(30 * 24 * time.Hour)
		rec := postToken(a, url.Values{
			"grant_type": {"refresh_token"}, "client_id": {"musubi"}, "refresh_token": {tok.RefreshToken},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expired refresh token status = %d, want 400", rec.Code)
		}
		if err := a.deleteExpired(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
}
