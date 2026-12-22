package config

import "testing"

func TestLoadDefaultsAndOverrides(t *testing.T) {
	t.Setenv("JEMOGFIX_USER_AGENT", "")
	t.Setenv("JEMOGFIX_DEFAULT_STORE", "")
	cfg := Load()
	if cfg.UserAgent != DefaultUserAgent {
		t.Errorf("default UA = %q", cfg.UserAgent)
	}
	if cfg.DefaultStore != 0 || cfg.Language != 1 {
		t.Errorf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("JEMOGFIX_USER_AGENT", "custom-agent/1.0")
	t.Setenv("JEMOGFIX_DEFAULT_STORE", "25")
	t.Setenv("JEMOGFIX_LANGUAGE", "2")
	t.Setenv("JEMOGFIX_RATE_LIMIT", "2.5")
	cfg = Load()
	if cfg.UserAgent != "custom-agent/1.0" {
		t.Errorf("UA override failed: %q", cfg.UserAgent)
	}
	if cfg.DefaultStore != 25 || cfg.Language != 2 || cfg.RateLimit != 2.5 {
		t.Errorf("override failed: %+v", cfg)
	}
}
