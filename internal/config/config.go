package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv      string
	Port        string
	DatabaseURL string
	JWTSecret   string

	LLMBaseURL    string
	LLMAPIKey     string
	LLMModel      string
	TriageWorkers int
	TriageTimeout time.Duration // per ticket; course default 90s

	CORSAllowedOrigins  []string
	RateLimitPerMin     int
	AuthRateLimitPerMin int
}

func Load() (Config, error) {
	_ = godotenv.Load()

	cfg := Config{
		AppEnv:      getenv("APP_ENV", "production"),
		Port:        getenv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),

		LLMBaseURL: strings.TrimRight(getenv("LLM_BASE_URL", "http://localhost:11434/v1"), "/"),
		LLMAPIKey:  os.Getenv("LLM_API_KEY"),
		LLMModel:   getenv("LLM_MODEL", "llama3.2"),

		CORSAllowedOrigins: splitList(getenv("CORS_ORIGINS", "http://localhost:3000")),
	}

	var err error
	if cfg.TriageWorkers, err = intEnv("TRIAGE_WORKERS", 1); err != nil {
		return Config{}, err
	}
	if cfg.TriageTimeout, err = durationEnv("TRIAGE_TIMEOUT", 90*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitPerMin, err = intEnv("RATE_LIMIT_PER_MIN", 100); err != nil {
		return Config{}, err
	}
	if cfg.AuthRateLimitPerMin, err = intEnv("AUTH_RATE_LIMIT_PER_MIN", 5); err != nil {
		return Config{}, err
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET is required and must be at least 32 characters")
	}
	if len(cfg.CORSAllowedOrigins) == 0 {
		return Config{}, errors.New("CORS_ORIGINS must list at least one origin")
	}
	if cfg.TriageWorkers < 1 {
		return Config{}, errors.New("TRIAGE_WORKERS must be at least 1")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func intEnv(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number, got %q", key, v)
	}
	return n, nil
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a duration like 90s or 3m, got %q", key, v)
	}
	return d, nil
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
