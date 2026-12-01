package httpclient

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOriginPinningAndAuthHeader(t *testing.T) {
	base, _ := url.Parse("https://komga.example.com")
	var gotKey string
	c := New(Config{
		BaseURL:    base,
		AuthHeader: "X-API-Key",
		AuthValue:  "secret-key",
		Base: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotKey = r.Header.Get("X-API-Key")
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: r}, nil
		})},
	})

	resp, err := c.Get(t.Context(), "https://KOMGA.EXAMPLE.COM:443/api/v1/libraries")
	if err != nil {
		t.Fatalf("same-origin request failed: %v", err)
	}
	resp.Body.Close()
	if gotKey != "secret-key" {
		t.Fatalf("X-API-Key = %q, want secret-key", gotKey)
	}

	for _, raw := range []string{
		"http://komga.example.com/api",
		"https://komga.example.com:8443/api",
		"https://evil.example.com/api",
		"https://user@komga.example.com/api",
	} {
		if _, err := c.Get(t.Context(), raw); !errors.Is(err, ErrOriginMismatch) {
			t.Errorf("%s: err = %v, want ErrOriginMismatch", raw, err)
		}
	}
}

func TestRejectsCrossOriginRedirect(t *testing.T) {
	base, _ := url.Parse("https://komga.example.com")
	c := New(Config{
		BaseURL: base,
		Base: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": {"https://evil.example.com/steal"}},
				Body:       http.NoBody,
				Request:    r,
			}, nil
		})},
	})
	if _, err := c.Get(t.Context(), "/start"); !errors.Is(err, ErrOriginMismatch) {
		t.Fatalf("err = %v, want ErrOriginMismatch", err)
	}
}

func TestDoJSONAndStatusError(t *testing.T) {
	base, _ := url.Parse("https://komga.example.com")
	c := New(Config{
		BaseURL: base,
		Base: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/ok" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"name":"demo"}`)),
					Request:    r,
				}, nil
			}
			return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Body: http.NoBody, Request: r}, nil
		})},
	})

	var out struct {
		Name string `json:"name"`
	}
	if err := c.DoJSON(t.Context(), http.MethodGet, c.Endpoint(nil, "ok"), nil, &out); err != nil || out.Name != "demo" {
		t.Fatalf("DoJSON(/ok) = (%+v, %v)", out, err)
	}
	var se *StatusError
	if err := c.DoJSON(t.Context(), http.MethodGet, c.Endpoint(nil, "missing"), nil, &out); !errors.As(err, &se) || se.StatusCode != http.StatusNotFound {
		t.Fatalf("DoJSON(/missing) err = %v, want 404 StatusError", err)
	}
}
