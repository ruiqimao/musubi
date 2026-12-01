package config

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server    Server    `yaml:"server"`
	DataDir   string    `yaml:"data_dir"`
	Auth      Auth      `yaml:"auth"`
	Refresh   Refresh   `yaml:"refresh"`
	Sync      Sync      `yaml:"sync"`
	Downloads Downloads `yaml:"downloads"`
	Sources   []Source  `yaml:"sources"`
}

type Server struct {
	Host      string `yaml:"host"`
	Port      int    `yaml:"port"`
	PublicURL string `yaml:"public_url"`
}

type Auth struct {
	UserID          string        `yaml:"user_id"`
	Username        string        `yaml:"username"`
	PasswordHash    string        `yaml:"password_hash"`
	RedirectURIs    []string      `yaml:"redirect_uris"`
	RefreshTokenTTL time.Duration `yaml:"refresh_token_ttl"`
	AccessTokenTTL  time.Duration `yaml:"access_token_ttl"`
}

type Refresh struct {
	// Nil defaults to 24h; explicit 0s disables scheduled refreshes.
	Interval *time.Duration `yaml:"interval"`
}

type Sync struct {
	MaxTombstones  int           `yaml:"max_tombstones"`
	WatchHeartbeat time.Duration `yaml:"watch_heartbeat"`
}

type Downloads struct {
	TTL          time.Duration `yaml:"ttl"`
	BuildTimeout time.Duration `yaml:"build_timeout"`
}

type Source struct {
	ID                    string        `yaml:"id"`
	Kind                  string        `yaml:"kind"`
	BaseURL               string        `yaml:"base_url"`
	APIKey                string        `yaml:"api_key"`
	MaxConcurrency        int           `yaml:"max_concurrency"`
	ResponseHeaderTimeout time.Duration `yaml:"response_header_timeout"`
}

func (c *Config) applyDefaults() {
	if c.Auth.RefreshTokenTTL == 0 {
		c.Auth.RefreshTokenTTL = 30 * 24 * time.Hour
	}
	if c.Auth.AccessTokenTTL == 0 {
		c.Auth.AccessTokenTTL = time.Hour
	}
	if c.Refresh.Interval == nil {
		d := 24 * time.Hour
		c.Refresh.Interval = &d
	}
	if c.Sync.MaxTombstones == 0 {
		c.Sync.MaxTombstones = 10000
	}
	if c.Sync.WatchHeartbeat == 0 {
		c.Sync.WatchHeartbeat = 15 * time.Second
	}
	if c.Downloads.TTL == 0 {
		c.Downloads.TTL = 24 * time.Hour
	}
	if c.Downloads.BuildTimeout == 0 {
		c.Downloads.BuildTimeout = 10 * time.Minute
	}
	for i := range c.Sources {
		if c.Sources[i].MaxConcurrency == 0 {
			c.Sources[i].MaxConcurrency = 8
		}
		if c.Sources[i].ResponseHeaderTimeout == 0 {
			c.Sources[i].ResponseHeaderTimeout = 30 * time.Second
		}
	}
}

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to load config %s: %w", path, err)
	}

	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)

	cfg := &Config{}
	if err := dec.Decode(cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config %s: %w", path, err)
	}
	cfg.applyDefaults()
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, nil
}
