package auth

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/config"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
)

func testAuthConfig(passwordHash string) config.Auth {
	return config.Auth{
		UserID:          "user-1",
		Username:        "admin",
		PasswordHash:    passwordHash,
		RedirectURIs:    []string{"musubi://auth/callback"},
		RefreshTokenTTL: 30 * 24 * time.Hour,
		AccessTokenTTL:  time.Hour,
	}
}

func openTestDB(t *testing.T) *db.Database {
	t.Helper()
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "musubi.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestNewAuthenticatorRejectsBadHash(t *testing.T) {
	d := openTestDB(t)
	if _, err := NewAuthenticator(t.Context(), d, testAuthConfig("not-a-hash"), "https://musubi.example.com"); err == nil {
		t.Fatal("expected error for invalid password hash")
	}
}

func TestNewAuthenticatorRevokesSessionsOnPasswordChange(t *testing.T) {
	ctx := t.Context()
	d := openTestDB(t)
	hash1 := HashPassword("password-one")
	hash2 := HashPassword("password-two")

	if _, err := NewAuthenticator(ctx, d, testAuthConfig(hash1), "https://musubi.example.com"); err != nil {
		t.Fatal(err)
	}

	// Seed a session and verify restarting with the same hash preserves it.
	refreshHash := hashToken("refresh-1")
	if err := d.Queries().CreateSession(ctx, dbgen.CreateSessionParams{
		ID: "s1", ExpiresAt: time.Now().Add(time.Hour).Unix(), RefreshHash: refreshHash,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAuthenticator(ctx, d, testAuthConfig(hash1), "https://musubi.example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Queries().GetSessionByRefreshHash(ctx, refreshHash); err != nil {
		t.Fatalf("session unexpectedly deleted when password unchanged: %v", err)
	}

	// Restarting with a new password hash revokes the session.
	if _, err := NewAuthenticator(ctx, d, testAuthConfig(hash2), "https://musubi.example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Queries().GetSessionByRefreshHash(ctx, refreshHash); err == nil {
		t.Fatal("session still exists after password hash changed")
	}
}

func TestMetadata(t *testing.T) {
	d := openTestDB(t)
	cfg := testAuthConfig(HashPassword("secret"))

	a, err := NewAuthenticator(t.Context(), d, cfg, "https://musubi.example.com")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	a.HandleMetadata(rec, httptest.NewRequest(http.MethodGet, MetadataPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	want := `{"issuer":"https://musubi.example.com","authorization_endpoint":"https://musubi.example.com/auth/authorize","token_endpoint":"https://musubi.example.com/auth/token","response_types_supported":["code"],"grant_types_supported":["authorization_code","refresh_token"],"code_challenge_methods_supported":["S256"],"token_endpoint_auth_methods_supported":["none"]}`
	if got := rec.Body.String(); got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}
