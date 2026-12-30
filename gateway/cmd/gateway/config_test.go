package main

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

// fakeEnv returns a getenv backed by vars, so tests never touch the real environment.
func fakeEnv(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// TestLoadConfigDefaults checks that the gateway starts with only the API key
// set. An invalid default would make every deploy without that variable fail.
func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(fakeEnv(map[string]string{envAPIKey: "test-key"}))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if got, want := cfg.RAGAPIURL.String(), "http://localhost:8000"; got != want {
		t.Errorf("RAGAPIURL: got %q, want %q", got, want)
	}

	cfg.RAGAPIURL = nil // a pointer: already compared by value above
	want := config{
		Addr:            ":8080",
		APIKey:          "test-key",
		LogLevel:        slog.LevelInfo,
		ShutdownTimeout: 10 * time.Second,
		UpstreamTimeout: 30 * time.Second,
		RateLimitRPS:    5,
		RateLimitBurst:  10,
		MaxInFlight:     100,
	}
	if cfg != want {
		t.Errorf("config:\n got %+v\nwant %+v", cfg, want)
	}
}

// TestLoadConfigInvalid checks that bad values are refused and that the error
// names every wrong variable, not only the first one.
func TestLoadConfigInvalid(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want []string // variable names the error must mention
	}{
		{
			name: "missing API key",
			vars: map[string]string{},
			want: []string{envAPIKey},
		},
		{
			name: "rate limit is not a number",
			vars: map[string]string{envAPIKey: "test-key", envRateLimitRPS: "5s"},
			want: []string{envRateLimitRPS},
		},
		{
			name: "all problems are reported together",
			vars: map[string]string{envRateLimitBurst: "0", envMaxInFlight: "-1"},
			want: []string{envAPIKey, envRateLimitBurst, envMaxInFlight},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadConfig(fakeEnv(tc.vars))
			if err == nil {
				t.Fatal("error: got nil, want one")
			}
			for _, name := range tc.want {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error: got %q, want it to mention %s", err, name)
				}
			}
		})
	}
}
