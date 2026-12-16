package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

// envFrom builds a LookupFunc backed by a map.
func envFrom(m map[string]string) LookupFunc {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DevTools || cfg.IsDev() || cfg.AppMode != "prod" || cfg.AppVersion != "dev" {
		t.Fatalf("dev tools/mode/version must default to prod/dev: %+v", cfg)
	}
	if cfg.Port != 8080 || cfg.LogLevel != slog.LevelInfo || cfg.LogFormat != "json" || cfg.ShutdownTimeout != 15*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoad_Overrides(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{
		"DATABASE_URL":       "postgres://x",
		"PORT":               "9000",
		"LOG_LEVEL":          "debug",
		"LOG_FORMAT":         "TEXT",
		"SHUTDOWN_TIMEOUT":   "3s",
		"LLM_PROVIDER":       "Fake",
		"OPENAI_BASE_URL":    "http://ollama:11434/v1/",
		"OPENAI_MODEL":       "llama3",
		"GENERATION_WORKERS": "4",
		"APP_MODE":           "DEV",
		"APP_VERSION":        "v1.2.3",
		"DEV_AUTH_DISABLED":  "true",
		"APP_URL":            "https://api.example.com",
		"WEB_ORIGIN":         "https://app.example.com/",
		"VAULTDECK_DEV_TOOLS": "true",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.DevTools || !cfg.IsDev() || !cfg.AuthDisabled() || cfg.AppMode != "dev" || cfg.AppVersion != "v1.2.3" {
		t.Fatalf("APP_MODE=dev / APP_VERSION=v1.2.3 / DEV_AUTH_DISABLED=true / VAULTDECK_DEV_TOOLS=true not applied: %+v", cfg)
	}
	if cfg.WebOrigin != "https://app.example.com" {
		t.Fatalf("WEB_ORIGIN not normalized: %q", cfg.WebOrigin)
	}
	if cfg.LLMProvider != "fake" || cfg.OpenAIBaseURL != "http://ollama:11434/v1" || cfg.OpenAIModel != "llama3" || cfg.GenerationWorkers != 4 {
		t.Fatalf("llm overrides not applied: %+v", cfg)
	}
	if cfg.Port != 9000 || cfg.LogLevel != slog.LevelDebug || cfg.LogFormat != "text" || cfg.ShutdownTimeout != 3*time.Second {
		t.Fatalf("overrides not applied: %+v", cfg)
	}
}

func TestLoad_InvalidValuesAreAllReported(t *testing.T) {
	_, err := Load(envFrom(map[string]string{
		"PORT":               "70000",
		"LOG_LEVEL":          "loud",
		"LOG_FORMAT":         "xml",
		"SHUTDOWN_TIMEOUT":   "-1s",
		"LLM_PROVIDER":       "gemini",
		"GENERATION_WORKERS": "0",
		"APP_MODE":           "staging",
		"WEB_ORIGIN":         "https://app.example.com/path",
		"VAULTDECK_DEV_TOOLS": "maybe",
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"PORT", "DATABASE_URL", "LOG_LEVEL", "LOG_FORMAT", "SHUTDOWN_TIMEOUT", "LLM_PROVIDER", "GENERATION_WORKERS", "APP_MODE", "WEB_ORIGIN", "VAULTDECK_DEV_TOOLS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestLoad_DevAuthDisabledRejectedInProd(t *testing.T) {
	_, err := Load(envFrom(map[string]string{
		"DATABASE_URL":      "postgres://x",
		"APP_MODE":          "prod",
		"DEV_AUTH_DISABLED": "true",
	}))
	if err == nil || !strings.Contains(err.Error(), "DEV_AUTH_DISABLED") {
		t.Fatalf("expected DEV_AUTH_DISABLED rejection in prod, got %v", err)
	}
}

// TestGoogleConfiguration validates canonical origins and fail-closed private admission.
func TestGoogleConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, origin, id, secret, emails string
		wantError                        bool
	}{
		{"local", "http://localhost:8090", "client", "secret", "owner@example.com", false},
		{"https", "https://cards.example", "client", "secret", "owner@example.com, other@example.com", false},
		{"lan http", "http://192.168.1.10:8090", "client", "secret", "owner@example.com", true},
		{"missing secret", "https://cards.example", "client", "", "owner@example.com", true},
		{"no allowlist", "https://cards.example", "client", "secret", "", true},
		{"origin path", "https://cards.example/path", "client", "secret", "owner@example.com", true},
		{"origin userinfo", "https://user@cards.example", "client", "secret", "owner@example.com", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(envFrom(map[string]string{"DATABASE_URL": "postgres://test", "APP_URL": tc.origin, "GOOGLE_CLIENT_ID": tc.id, "GOOGLE_CLIENT_SECRET": tc.secret, "AUTH_ALLOWED_EMAILS": tc.emails}))
			if (err != nil) != tc.wantError {
				t.Fatalf("unexpected validation result: %v", err)
			}
		})
	}
}
