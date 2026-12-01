package auth

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
)

func (a *Authenticator) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q, err := valuesToMap(r.URL.Query())
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	// Until the client and redirect URI are known to be good, errors cannot be
	// sent back by redirect.
	if q["client_id"] != clientID || !slices.Contains(a.cfg.RedirectURIs, q["redirect_uri"]) {
		http.Error(w, "unknown client or redirect URI", http.StatusBadRequest)
		return
	}

	f := flow{redirectURI: q["redirect_uri"], state: q["state"], codeChallenge: q["code_challenge"]}
	switch {
	case q["response_type"] != "code":
		redirectToClient(w, r, f, url.Values{"error": {"unsupported_response_type"}})
		return
	case q["code_challenge_method"] != "S256" || !isValidChallenge(f.codeChallenge) || f.state == "":
		redirectToClient(w, r, f, url.Values{"error": {"invalid_request"}})
		return
	}

	flowID := rand.Text()
	if !a.flows.put(flowID, f) {
		slog.Warn("Too many sign-ins in progress")
		redirectToClient(w, r, f, url.Values{"error": {"temporarily_unavailable"}})
		return
	}

	a.renderLogin(w, http.StatusOK, flowID, false)
}

func redirectToClient(w http.ResponseWriter, r *http.Request, f flow, params url.Values) {
	target, err := url.Parse(f.redirectURI)
	if err != nil {
		http.Error(w, "invalid redirect URI", http.StatusInternalServerError)
		return
	}
	query := target.Query()
	for k, v := range params {
		query[k] = v
	}
	if f.state != "" {
		query.Set("state", f.state)
	}
	target.RawQuery = query.Encode()

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target.String(), http.StatusFound)
}
