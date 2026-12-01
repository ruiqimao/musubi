package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func testChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func authorizeQuery() url.Values {
	return url.Values{
		"client_id":             {"musubi"},
		"redirect_uri":          {"musubi://auth/callback"},
		"response_type":         {"code"},
		"code_challenge":        {testChallenge("test-verifier-1234567890")},
		"code_challenge_method": {"S256"},
		"state":                 {"state-12345678"},
	}
}

func TestAuthorizeRendersLoginPage(t *testing.T) {
	a, err := NewAuthenticator(t.Context(), openTestDB(t), testAuthConfig(HashPassword("secret")), "https://musubi.example.com")
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	a.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/authorize?"+authorizeQuery().Encode(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `action="/auth/authorize"`) || !strings.Contains(body, `name="flow"`) {
		t.Fatalf("unexpected login page body: %s", body)
	}
}

func TestAuthorizeValidation(t *testing.T) {
	a, err := NewAuthenticator(t.Context(), openTestDB(t), testAuthConfig(HashPassword("secret")), "https://musubi.example.com")
	if err != nil {
		t.Fatal(err)
	}

	// Untrusted client or redirect_uri must return 400 (no redirect).
	for _, mutate := range []func(url.Values){
		func(q url.Values) { q.Set("client_id", "wrong") },
		func(q url.Values) { q.Set("redirect_uri", "https://evil.example/cb") },
	} {
		q := authorizeQuery()
		mutate(q)
		rec := httptest.NewRecorder()
		a.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/authorize?"+q.Encode(), nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", rec.Code)
		}
	}

	// Known client + redirect_uri errors redirect back with OAuth error code.
	for wantErr, mutate := range map[string]func(url.Values){
		"unsupported_response_type": func(q url.Values) { q.Set("response_type", "token") },
		"invalid_request":           func(q url.Values) { q.Set("code_challenge", "bad") },
	} {
		q := authorizeQuery()
		mutate(q)
		rec := httptest.NewRecorder()
		a.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/authorize?"+q.Encode(), nil))
		if rec.Code != http.StatusFound {
			t.Fatalf("%s: status = %d, want 302", wantErr, rec.Code)
		}
		loc, _ := url.Parse(rec.Header().Get("Location"))
		if got := loc.Query().Get("error"); got != wantErr {
			t.Errorf("error = %q, want %q", got, wantErr)
		}
		if got := loc.Query().Get("state"); got != "state-12345678" {
			t.Errorf("state = %q, want preserved", got)
		}
	}
}
