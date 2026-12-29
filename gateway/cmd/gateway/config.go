package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"
)

// Environment variable names read by the gateway.
// Names live in constants so a typo is a compile error, not a silent empty value.
const (
	envAddr            = "GATEWAY_ADDR"
	envAPIKey          = "GATEWAY_API_KEY"
	envLogLevel        = "GATEWAY_LOG_LEVEL"
	envShutdownTimeout = "GATEWAY_SHUTDOWN_TIMEOUT"
	envRAGAPIURL       = "GATEWAY_RAG_API_URL"
	envUpstreamTimeout = "GATEWAY_UPSTREAM_TIMEOUT"
	envRateLimitRPS    = "GATEWAY_RATE_LIMIT_RPS"
	envRateLimitBurst  = "GATEWAY_RATE_LIMIT_BURST"
	envMaxInFlight     = "GATEWAY_MAX_IN_FLIGHT"
)

// Defaults used when an optional variable is empty.
// There is no default for the API key: a secret must never have a fallback.
const (
	defaultAddr            = ":8080"
	defaultLogLevel        = "info"
	defaultShutdownTimeout = "10s"
	defaultRAGAPIURL       = "http://localhost:8000"
	defaultUpstreamTimeout = "30s"
	defaultRateLimitRPS    = "5"
	defaultRateLimitBurst  = "10"
	defaultMaxInFlight     = "100"
)

// config holds every setting the gateway reads from the environment.
type config struct {
	Addr            string
	APIKey          string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration
	RAGAPIURL       *url.URL
	UpstreamTimeout time.Duration
	RateLimitRPS    float64
	RateLimitBurst  int
	MaxInFlight     int
}

// loadConfig reads the settings through getenv, applies defaults and validates them.
// It collects every problem and returns them together with errors.Join, so a
// misconfigured deploy shows all mistakes at once instead of one per restart.
// getenv is os.Getenv in production and a map lookup in tests.
func loadConfig(getenv func(string) string) (config, error) {
	var errs []error

	cfg := config{
		Addr:   valueOr(getenv(envAddr), defaultAddr),
		APIKey: getenv(envAPIKey),
	}

	if cfg.APIKey == "" {
		errs = append(errs, fmt.Errorf("%s is required", envAPIKey))
	}

	level := valueOr(getenv(envLogLevel), defaultLogLevel)
	if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", envLogLevel, err))
	}

	ragURL, err := url.Parse(valueOr(getenv(envRAGAPIURL), defaultRAGAPIURL))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("%s: %w", envRAGAPIURL, err))
	case ragURL.Scheme != "http" && ragURL.Scheme != "https":
		errs = append(errs, fmt.Errorf("%s must use http or https, got %q", envRAGAPIURL, ragURL.Scheme))
	case ragURL.Host == "":
		errs = append(errs, fmt.Errorf("%s must include a host", envRAGAPIURL))
	default:
		cfg.RAGAPIURL = ragURL
	}

	upstreamTimeout, err := time.ParseDuration(valueOr(getenv(envUpstreamTimeout), defaultUpstreamTimeout))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("%s: %w", envUpstreamTimeout, err))
	case upstreamTimeout <= 0:
		errs = append(errs, fmt.Errorf("%s must be positive, got %s", envUpstreamTimeout, upstreamTimeout))
	default:
		cfg.UpstreamTimeout = upstreamTimeout
	}

	timeout, err := time.ParseDuration(valueOr(getenv(envShutdownTimeout), defaultShutdownTimeout))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("%s: %w", envShutdownTimeout, err))
	case timeout <= 0:
		errs = append(errs, fmt.Errorf("%s must be positive, got %s", envShutdownTimeout, timeout))
	default:
		cfg.ShutdownTimeout = timeout
	}

	rateLimitRPS, err := strconv.ParseFloat(valueOr(getenv(envRateLimitRPS), defaultRateLimitRPS), 64)
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("%s: %w", envRateLimitRPS, err))
	case !(rateLimitRPS > 0): // also rejects "NaN", which ParseFloat accepts
		errs = append(errs, fmt.Errorf("%s must be positive, got %v", envRateLimitRPS, rateLimitRPS))
	default:
		cfg.RateLimitRPS = rateLimitRPS
	}

	rateLimitBurst, err := strconv.Atoi(valueOr(getenv(envRateLimitBurst), defaultRateLimitBurst))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("%s: %w", envRateLimitBurst, err))
	case rateLimitBurst <= 0:
		errs = append(errs, fmt.Errorf("%s must be positive, got %d", envRateLimitBurst, rateLimitBurst))
	default:
		cfg.RateLimitBurst = rateLimitBurst
	}

	maxInFlight, err := strconv.Atoi(valueOr(getenv(envMaxInFlight), defaultMaxInFlight))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("%s: %w", envMaxInFlight, err))
	case maxInFlight <= 0:
		errs = append(errs, fmt.Errorf("%s must be positive, got %d", envMaxInFlight, maxInFlight))
	default:
		cfg.MaxInFlight = maxInFlight
	}

	// Join only after every setting was checked.
	if err := errors.Join(errs...); err != nil {
		return config{}, err
	}
	return cfg, nil
}

// valueOr returns value, or fallback when value is empty.
func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
