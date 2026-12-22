package platform

import (
	"os"
	"strconv"
)

// Config holds runtime configuration loaded from VIBE_* environment variables.
type Config struct {
	Addr              string
	DatabaseURL       string
	PublicBaseURL     string
	SessionSecret     string
	StorageDir        string
	DefaultListedDays int
	BootstrapUser     string
	BootstrapPassword string
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func LoadConfig() Config {
	days := 90
	if v := os.Getenv("VIBE_DEFAULT_LISTED_DAYS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			days = n
		}
	}
	return Config{
		Addr:              env("VIBE_ADDR", ":8080"),
		DatabaseURL:       env("VIBE_DATABASE_URL", "postgres://postgres@127.0.0.1:55432/vibeatrium?sslmode=disable"),
		PublicBaseURL:     env("VIBE_PUBLIC_BASE_URL", "http://localhost:8080"),
		SessionSecret:     env("VIBE_SESSION_SECRET", "dev-only-change-me"),
		StorageDir:        env("VIBE_STORAGE_DIR", "./.data/storage"),
		DefaultListedDays: days,
		BootstrapUser:     env("VIBE_BOOTSTRAP_USER", "admin"),
		BootstrapPassword: env("VIBE_BOOTSTRAP_PASSWORD", "Admin@12345"),
	}
}
