package config

import (
	"os"
	"strconv"
	"time"
)

// DefaultUserAgent is a modern desktop browser User-Agent used for outbound
// requests. Override with JEMOGFIX_USER_AGENT.
const DefaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Config holds runtime configuration for the jem & fix client and server.
type Config struct {
	BaseURL      string
	UserAgent    string
	Language     int
	DefaultStore int
	RateLimit    float64
	Burst        int
	Timeout      time.Duration
	Retries      int

	CategoryTTL time.Duration
	SearchTTL   time.Duration
	ProductTTL  time.Duration
	StockTTL    time.Duration
	StoreTTL    time.Duration
	ScheduleTTL time.Duration
}

// Load builds a Config from environment variables with sensible defaults.
func Load() Config {
	cfg := Config{
		BaseURL:      "https://www.jemogfix.dk",
		UserAgent:    DefaultUserAgent,
		Language:     1,
		DefaultStore: 0,
		RateLimit:    1.0,
		Burst:        2,
		Timeout:      20 * time.Second,
		Retries:      2,
		CategoryTTL:  24 * time.Hour,
		SearchTTL:    10 * time.Minute,
		ProductTTL:   30 * time.Minute,
		StockTTL:     5 * time.Minute,
		StoreTTL:     24 * time.Hour,
		ScheduleTTL:  6 * time.Hour,
	}

	if v := os.Getenv("JEMOGFIX_BASE_URL"); v != "" {
		cfg.BaseURL = v
	}
	if v := os.Getenv("JEMOGFIX_USER_AGENT"); v != "" {
		cfg.UserAgent = v
	}
	if v := os.Getenv("JEMOGFIX_LANGUAGE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Language = n
		}
	}
	if v := os.Getenv("JEMOGFIX_DEFAULT_STORE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.DefaultStore = n
		}
	}
	if v := os.Getenv("JEMOGFIX_RATE_LIMIT"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			cfg.RateLimit = f
		}
	}
	if v := os.Getenv("JEMOGFIX_RATE_BURST"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Burst = n
		}
	}
	if v := os.Getenv("JEMOGFIX_TIMEOUT_MS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Timeout = time.Duration(n) * time.Millisecond
		}
	}
	return cfg
}
