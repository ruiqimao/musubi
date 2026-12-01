// Package httpclient provides an origin-pinned, concurrency-limited HTTP client.
package httpclient

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrOriginMismatch reports a request or redirect targeting a different origin
// than the client's configured base URL.
var ErrOriginMismatch = errors.New("URL origin does not match base URL")

// StatusError reports a non-2xx HTTP response.
type StatusError struct {
	Method     string
	Path       string
	StatusCode int
	Status     string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s %s: %s", e.Method, e.Path, e.Status)
}

type Config struct {
	BaseURL               *url.URL
	AuthHeader            string
	AuthValue             string
	MaxConcurrency        int
	ResponseHeaderTimeout time.Duration
	// Base optionally provides an underlying *http.Client (e.g. in tests).
	Base *http.Client
}

type Client struct {
	baseURL *url.URL
	http    *http.Client
}

func New(cfg Config) *Client {
	var hc http.Client
	if cfg.Base != nil {
		hc = *cfg.Base
	}
	next := hc.Transport
	if next == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.ResponseHeaderTimeout = cfg.ResponseHeaderTimeout
		next = t
	}
	var sem chan struct{}
	if cfg.MaxConcurrency > 0 {
		sem = make(chan struct{}, cfg.MaxConcurrency)
	}
	hc.Transport = &originTransport{
		base:       cfg.BaseURL,
		authHeader: cfg.AuthHeader,
		authValue:  cfg.AuthValue,
		next:       next,
		sem:        sem,
	}
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return checkOrigin(cfg.BaseURL, req.URL)
	}
	return &Client{baseURL: cfg.BaseURL, http: &hc}
}

func (c *Client) Endpoint(query url.Values, elems ...string) string {
	u := c.baseURL.JoinPath(elems...)
	u.RawQuery = query.Encode()
	return u.String()
}

func (c *Client) DoJSON(ctx context.Context, method, rawURL string, reqBody, dst any) error {
	var body io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return statusError(req, resp)
	}
	if dst == nil {
		return nil
	}
	return json.UnmarshalRead(resp.Body, dst)
}

// Get resolves ref against the client's base URL, performs an origin-checked
// GET, and returns the 2xx response. Callers must close resp.Body.
func (c *Client) Get(ctx context.Context, ref string) (*http.Response, error) {
	u, err := url.Parse(ref)
	if err != nil {
		return nil, err
	}
	var target *url.URL
	if u.Scheme == "" && u.Host == "" && u.User == nil {
		target = c.baseURL.JoinPath(u.Path)
		target.RawQuery = u.RawQuery
	} else {
		target = c.baseURL.ResolveReference(u)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, statusError(req, resp)
	}
	return resp, nil
}

func statusError(req *http.Request, resp *http.Response) error {
	return &StatusError{
		Method:     req.Method,
		Path:       req.URL.Path,
		StatusCode: resp.StatusCode,
		Status:     resp.Status,
	}
}

type originTransport struct {
	base       *url.URL
	authHeader string
	authValue  string
	next       http.RoundTripper
	sem        chan struct{}
}

func (t *originTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := checkOrigin(t.base, req.URL); err != nil {
		return nil, err
	}
	if t.sem != nil {
		select {
		case t.sem <- struct{}{}:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		defer func() { <-t.sem }()
	}

	r := req.Clone(req.Context())
	if t.authHeader != "" {
		r.Header.Set(t.authHeader, t.authValue)
	}
	return t.next.RoundTrip(r)
}

func checkOrigin(base, target *url.URL) error {
	if target == nil || target.User != nil ||
		!strings.EqualFold(base.Scheme, target.Scheme) ||
		!strings.EqualFold(base.Hostname(), target.Hostname()) ||
		effectivePort(base) != effectivePort(target) {
		return ErrOriginMismatch
	}
	return nil
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	default:
		return ""
	}
}
