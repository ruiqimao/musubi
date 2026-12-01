package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func validConfig() Config {
	return Config{
		Server: Server{
			Host:      "127.0.0.1",
			Port:      8080,
			PublicURL: "https://musubi.example.com",
		},
		DataDir: "/data",
		Auth: Auth{
			UserID:       "user-1",
			Username:     "admin",
			PasswordHash: "$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA",
			RedirectURIs: []string{"musubi://auth/callback"},
		},
		Sources: []Source{
			{
				ID:      "komga",
				Kind:    "komga",
				BaseURL: "http://127.0.0.1:25600",
				APIKey:  "secret",
			},
		},
	}
}

func writeConfig(t *testing.T, cfg Config) string {
	t.Helper()
	data, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t, validConfig()))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Auth.RefreshTokenTTL != 30*24*time.Hour || cfg.Auth.AccessTokenTTL != time.Hour {
		t.Errorf("token TTLs = (%v, %v)", cfg.Auth.RefreshTokenTTL, cfg.Auth.AccessTokenTTL)
	}
	if *cfg.Refresh.Interval != 24*time.Hour {
		t.Errorf("Refresh.Interval = %v, want 24h", *cfg.Refresh.Interval)
	}
	if cfg.Sync.MaxTombstones != 10000 || cfg.Sync.WatchHeartbeat != 15*time.Second {
		t.Errorf("sync = %+v", cfg.Sync)
	}
	if cfg.Downloads.TTL != 24*time.Hour || cfg.Downloads.BuildTimeout != 10*time.Minute {
		t.Errorf("downloads = %+v", cfg.Downloads)
	}
	if cfg.Sources[0].MaxConcurrency != 8 || cfg.Sources[0].ResponseHeaderTimeout != 30*time.Second {
		t.Errorf("source = %+v", cfg.Sources[0])
	}
}

func TestRefreshIntervalZeroDisablesSchedule(t *testing.T) {
	cfg := validConfig()
	zero := time.Duration(0)
	cfg.Refresh.Interval = &zero

	loaded, err := Load(writeConfig(t, cfg))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if *loaded.Refresh.Interval != 0 {
		t.Errorf("Refresh.Interval = %v, want 0", *loaded.Refresh.Interval)
	}
}

func TestValidateErrors(t *testing.T) {
	cases := map[string]func(*Config){
		"bad redirect URI":    func(c *Config) { c.Auth.RedirectURIs = []string{"musubi://cb#frag"} },
		"negative refresh":    func(c *Config) { d := -time.Second; c.Refresh.Interval = &d },
		"neg max tombstones":  func(c *Config) { c.Sync.MaxTombstones = -1 },
		"negative download":   func(c *Config) { c.Downloads.TTL = -time.Second },
		"duplicate source id": func(c *Config) { c.Sources = append(c.Sources, c.Sources[0]) },
		"unknown source kind": func(c *Config) { c.Sources[0].Kind = "unknown" },
		"trailing slash url":  func(c *Config) { c.Sources[0].BaseURL = "http://127.0.0.1:25600/" },
		"neg concurrency":     func(c *Config) { c.Sources[0].MaxConcurrency = -1 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := validConfig()
			mutate(&cfg)
			if _, err := Load(writeConfig(t, cfg)); err == nil {
				t.Error("expected validation error, got nil")
			}
		})
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  bogus: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("unknown field accepted")
	}
}

func TestExampleConfigLoads(t *testing.T) {
	if _, err := Load("../../config.example.yaml"); err != nil {
		t.Fatalf("config.example.yaml failed to load: %v", err)
	}
}
