package config

import (
	"os"
	"strings"
)

type Config struct {
	Port         string
	DatabaseURL  string
	StorageDir   string
	BaseURL      string
	SecureCookie bool
}

func Load() Config {
	baseURL := strings.TrimRight(envOr("BASE_URL", "http://localhost:8080"), "/")
	return Config{
		Port:         envOr("PORT", "8080"),
		DatabaseURL:  envOr("DATABASE_URL", "postgres://postgres:rout@localhost:5432/docsign?sslmode=disable"),
		StorageDir:   envOr("STORAGE_DIR", "./data/uploads"),
		BaseURL:      baseURL,
		SecureCookie: os.Getenv("SECURE_COOKIE") == "true" || strings.HasPrefix(baseURL, "https://"),
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
