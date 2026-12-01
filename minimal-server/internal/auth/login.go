package auth

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

const maxFormBytes = 64 << 10

//go:embed login.html
var loginHTML string

var loginTemplate = template.Must(template.New("login").Parse(loginHTML))

// Checked on username mismatch so a failed sign-in takes as long either way.
var dummyHash = HashPassword("")

type loginPageData struct {
	Flow               string
	InvalidCredentials bool
}

func (a *Authenticator) renderLogin(w http.ResponseWriter, status int, flowID string, invalidCredentials bool) {
	var buf bytes.Buffer
	err := loginTemplate.Execute(&buf, loginPageData{
		Flow:               flowID,
		InvalidCredentials: invalidCredentials,
	})
	if err != nil {
		slog.Error("Failed to render login page", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

func (a *Authenticator) handleAuthorizeSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	form, err := valuesToMap(r.PostForm)
	if err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	flowID := form["flow"]
	if _, ok := a.flows.peek(flowID); flowID == "" || !ok {
		http.Error(w, "sign-in expired, start again from the app", http.StatusBadRequest)
		return
	}

	ok, err := a.checkPassword(form["username"], form["password"])
	if err != nil {
		slog.Error("Failed to check password", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !ok {
		a.renderLogin(w, http.StatusUnauthorized, flowID, true)
		return
	}

	f, ok := a.flows.take(flowID)
	if !ok {
		http.Error(w, "sign-in expired, start again from the app", http.StatusBadRequest)
		return
	}
	code := rand.Text()
	if !a.codes.put(code, authCode{redirectURI: f.redirectURI, codeChallenge: f.codeChallenge}) {
		slog.Warn("Too many authorization codes outstanding")
		redirectToClient(w, r, f, url.Values{"error": {"temporarily_unavailable"}})
		return
	}
	redirectToClient(w, r, f, url.Values{"code": {code}})
}

func (a *Authenticator) checkPassword(username, password string) (bool, error) {
	if !strings.EqualFold(username, a.cfg.Username) {
		verifyPassword(password, dummyHash)
		return false, nil
	}
	return verifyPassword(password, a.cfg.PasswordHash)
}
