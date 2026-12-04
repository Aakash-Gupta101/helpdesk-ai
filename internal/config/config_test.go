package config

import (
	"reflect"
	"testing"
	"time"
)

const secret = "a-secret-that-is-at-least-32-characters"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("APP_ENV", "")
	t.Setenv("PORT", "")
	t.Setenv("LLM_BASE_URL", "http://ollama:11434/v1/")
	t.Setenv("LLM_MODEL", "")
	t.Setenv("TRIAGE_WORKERS", "")
	t.Setenv("TRIAGE_TIMEOUT", "")
	t.Setenv("CORS_ORIGINS", "http://a.test, http://b.test")
	t.Setenv("RATE_LIMIT_PER_MIN", "")
	t.Setenv("AUTH_RATE_LIMIT_PER_MIN", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "8080" || cfg.AppEnv != "production" || cfg.LLMModel != "llama3.2" ||
		cfg.TriageWorkers != 1 || cfg.TriageTimeout != 90*time.Second {
		t.Errorf("defaults wrong: %+v", cfg)
	}
	if cfg.LLMBaseURL != "http://ollama:11434/v1" {
		t.Errorf("trailing slash not trimmed: %q", cfg.LLMBaseURL)
	}
	if !reflect.DeepEqual(cfg.CORSAllowedOrigins, []string{"http://a.test", "http://b.test"}) {
		t.Errorf("origins = %v", cfg.CORSAllowedOrigins)
	}
	if cfg.RateLimitPerMin != 100 || cfg.AuthRateLimitPerMin != 5 {
		t.Errorf("rate limits = %d/%d, want 100/5", cfg.RateLimitPerMin, cfg.AuthRateLimitPerMin)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{"missing database url", map[string]string{"DATABASE_URL": "", "JWT_SECRET": secret}},
		{"short jwt secret", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": "short"}},
		{"workers not a number", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": secret, "TRIAGE_WORKERS": "two"}},
		{"zero workers", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": secret, "TRIAGE_WORKERS": "0"}},
		{"no cors origins", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": secret, "CORS_ORIGINS": " , "}},
		{"bad timeout", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": secret, "TRIAGE_TIMEOUT": "soon"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TRIAGE_WORKERS", "")
			t.Setenv("TRIAGE_TIMEOUT", "")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
