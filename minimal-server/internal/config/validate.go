package config

import (
	"fmt"
	"net/url"
	"strings"
)

func (c *Config) validate() error {
	if c.Server.Host == "" {
		return fmt.Errorf("server.host is required")
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535, got %d", c.Server.Port)
	}
	if err := validateBaseURL(c.Server.PublicURL); err != nil {
		return fmt.Errorf("server.public_url: %w", err)
	}
	if c.DataDir == "" {
		return fmt.Errorf("data_dir is required")
	}
	if err := c.validateAuth(); err != nil {
		return err
	}
	if c.Refresh.Interval != nil && *c.Refresh.Interval < 0 {
		return fmt.Errorf("refresh.interval must be non-negative")
	}
	if c.Sync.MaxTombstones <= 0 {
		return fmt.Errorf("sync.max_tombstones must be positive")
	}
	if c.Sync.WatchHeartbeat <= 0 {
		return fmt.Errorf("sync.watch_heartbeat must be positive")
	}
	if c.Downloads.TTL <= 0 {
		return fmt.Errorf("downloads.ttl must be positive")
	}
	if c.Downloads.BuildTimeout <= 0 {
		return fmt.Errorf("downloads.build_timeout must be positive")
	}
	return c.validateSources()
}

func (c *Config) validateAuth() error {
	if c.Auth.UserID == "" {
		return fmt.Errorf("auth.user_id is required")
	}
	if c.Auth.Username == "" {
		return fmt.Errorf("auth.username is required")
	}
	if c.Auth.PasswordHash == "" {
		return fmt.Errorf("auth.password_hash is required")
	}
	if len(c.Auth.RedirectURIs) == 0 {
		return fmt.Errorf("auth.redirect_uris needs at least one URI")
	}
	for _, uri := range c.Auth.RedirectURIs {
		u, err := url.Parse(uri)
		if err != nil || u.Scheme == "" || u.Fragment != "" {
			return fmt.Errorf("auth.redirect_uris: invalid URI %q", uri)
		}
	}
	if c.Auth.RefreshTokenTTL <= 0 {
		return fmt.Errorf("auth.refresh_token_ttl must be positive")
	}
	if c.Auth.AccessTokenTTL <= 0 {
		return fmt.Errorf("auth.access_token_ttl must be positive")
	}
	return nil
}

func (c *Config) validateSources() error {
	seen := make(map[string]struct{}, len(c.Sources))
	for i, s := range c.Sources {
		if s.ID == "" {
			return fmt.Errorf("sources[%d].id is required", i)
		}
		if _, dup := seen[s.ID]; dup {
			return fmt.Errorf("sources[%d].id: duplicate source id %q", i, s.ID)
		}
		seen[s.ID] = struct{}{}
		if s.Kind != "komga" {
			return fmt.Errorf("sources[%d].kind: unsupported kind %q", i, s.Kind)
		}
		if err := validateBaseURL(s.BaseURL); err != nil {
			return fmt.Errorf("sources[%d].base_url: %w", i, err)
		}
		if s.APIKey == "" {
			return fmt.Errorf("sources[%d].api_key is required", i)
		}
		if s.MaxConcurrency <= 0 {
			return fmt.Errorf("sources[%d].max_concurrency must be positive", i)
		}
		if s.ResponseHeaderTimeout <= 0 {
			return fmt.Errorf("sources[%d].response_header_timeout must be positive", i)
		}
	}
	return nil
}

func validateBaseURL(raw string) error {
	if raw == "" {
		return fmt.Errorf("is required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return fmt.Errorf("must be an http or https URL")
	}
	if u.Host == "" || u.RawQuery != "" || u.Fragment != "" || strings.HasSuffix(u.Path, "/") {
		return fmt.Errorf("must be a base URL without a trailing slash, query or fragment")
	}
	return nil
}
