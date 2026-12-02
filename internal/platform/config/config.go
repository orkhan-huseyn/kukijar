package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	AppURL           string
	Port             string
	DatabaseURL      string
	SupabaseURL      string
	SupabaseAnonKey  string
	SupabaseService  string
	StorageBucket    string
	SessionSecret    string
	CronSecret       string
	MagicLinkEnabled bool
	OriginSecret     string
	Version          string // commit being served; the deploy workflow sets APP_VERSION
}

func Load() (Config, error) {
	c := Config{
		AppURL:           strings.TrimRight(os.Getenv("APP_URL"), "/"),
		Port:             env("PORT", "8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		SupabaseURL:      strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"),
		SupabaseAnonKey:  os.Getenv("SUPABASE_ANON_KEY"),
		SupabaseService:  os.Getenv("SUPABASE_SERVICE_ROLE_KEY"),
		StorageBucket:    env("SUPABASE_STORAGE_BUCKET", "media"),
		SessionSecret:    os.Getenv("SESSION_COOKIE_SECRET"),
		CronSecret:       os.Getenv("CRON_SECRET"),
		MagicLinkEnabled: os.Getenv("MAGIC_LINK_ENABLED") == "true",
		OriginSecret:     os.Getenv("ORIGIN_SECRET"),
		Version:          os.Getenv("APP_VERSION"),
	}
	if c.AppURL == "" {
		return c, fmt.Errorf("APP_URL is required")
	}
	if c.SessionSecret == "" {
		return c, fmt.Errorf("SESSION_COOKIE_SECRET is required")
	}
	return c, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
