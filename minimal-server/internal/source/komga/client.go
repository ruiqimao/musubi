// Package komga implements source.Source against a Komga server's REST API.
package komga

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/ruiqimao/musubi/minimal-server/internal/httpclient"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
)

// Config holds the connection settings for a Komga source.
type Config struct {
	BaseURL               string
	APIKey                string
	MaxConcurrency        int
	ResponseHeaderTimeout time.Duration
	HTTPClient            *http.Client
}

// Client talks to a single Komga server.
type Client struct {
	http *httpclient.Client
}

type pageDTO[T any] struct {
	Content []T  `json:"content"`
	Last    bool `json:"last"`
}

// New returns a Komga client pinned to cfg.BaseURL's origin.
func New(cfg Config) (*Client, error) {
	base, err := url.Parse(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	return &Client{
		http: httpclient.New(httpclient.Config{
			BaseURL:               base,
			AuthHeader:            "X-API-Key",
			AuthValue:             cfg.APIKey,
			MaxConcurrency:        cfg.MaxConcurrency,
			ResponseHeaderTimeout: cfg.ResponseHeaderTimeout,
			Base:                  cfg.HTTPClient,
		}),
	}, nil
}

func (c *Client) get(ctx context.Context, dst any, q url.Values, elems ...string) error {
	return mapError(c.http.DoJSON(ctx, http.MethodGet, c.http.Endpoint(q, elems...), nil, dst))
}

func (c *Client) post(ctx context.Context, body, dst any, q url.Values, elems ...string) error {
	return mapError(c.http.DoJSON(ctx, http.MethodPost, c.http.Endpoint(q, elems...), body, dst))
}

func mapError(err error) error {
	var se *httpclient.StatusError
	if errors.As(err, &se) && se.StatusCode == http.StatusNotFound {
		return fmt.Errorf("komga %s %s: %w", se.Method, se.Path, source.ErrNotFound)
	}
	return err
}
