package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

var flowInputRe = regexp.MustCompile(`name="flow" value="([^"]+)"`)

func startAuthorizeFlow(t *testing.T, a *Authenticator) string {
	t.Helper()
	rec := httptest.NewRecorder()
	a.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/authorize?"+authorizeQuery().Encode(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /authorize status = %d", rec.Code)
	}
	m := flowInputRe.FindStringSubmatch(rec.Body.String())
	if len(m) != 2 {
		t.Fatalf("flow input not found in login HTML")
	}
	return m[1]
}

func postAuthorize(a *Authenticator, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	a.Router().ServeHTTP(rec, req)
	return rec
}

func TestAuthorizeSubmitRetryAndSuccess(t *testing.T) {
	a, err := NewAuthenticator(t.Context(), openTestDB(t), testAuthConfig(HashPassword("secret")), "https://musubi.example.com")
	if err != nil {
		t.Fatal(err)
	}
	flowID := startAuthorizeFlow(t, a)

	// Wrong password returns 401 with error banner and preserves flow for retry.
	rec := postAuthorize(a, url.Values{"flow": {flowID}, "username": {"admin"}, "password": {"wrong"}})
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Invalid username or password") {
		t.Fatalf("wrong password: status=%d, body=%s", rec.Code, rec.Body.String())
	}

	// Retrying with case-insensitive username and right password issues a code.
	rec = postAuthorize(a, url.Values{"flow": {flowID}, "username": {"ADMIN"}, "password": {"secret"}})
	if rec.Code != http.StatusFound {
		t.Fatalf("right password: status = %d, want 302", rec.Code)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if loc.Scheme != "musubi" || loc.Query().Get("code") == "" || loc.Query().Get("state") != "state-12345678" {
		t.Fatalf("unexpected redirect: %s", loc)
	}

	// Flow is consumed on success; resubmitting must fail.
	rec = postAuthorize(a, url.Values{"flow": {flowID}, "username": {"admin"}, "password": {"secret"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reused flow status = %d, want 400", rec.Code)
	}
}

func TestAuthorizeSubmitRejectsBadFlowAndCrossOrigin(t *testing.T) {
	a, err := NewAuthenticator(t.Context(), openTestDB(t), testAuthConfig(HashPassword("secret")), "https://musubi.example.com")
	if err != nil {
		t.Fatal(err)
	}

	rec := postAuthorize(a, url.Values{"flow": {"missing"}, "username": {"admin"}, "password": {"secret"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing flow status = %d, want 400", rec.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader("flow=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec = httptest.NewRecorder()
	a.Router().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST status = %d, want 403", rec.Code)
	}
}
