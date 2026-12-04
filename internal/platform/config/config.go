package config

import (
	"fmt"
	"net/url"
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
	DevLogin         bool   // DEV_LOGIN=true: /dev/login signs in as any user without OAuth. Local only.
	PostHogKey       string // project key (public); empty turns analytics and error reporting off
	PostHogHost      string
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
		DevLogin:         os.Getenv("DEV_LOGIN") == "true",
		PostHogKey:       os.Getenv("POSTHOG_KEY"),
		PostHogHost:      strings.TrimRight(env("POSTHOG_HOST", "https://eu.i.posthog.com"), "/"),
	}
	if c.AppURL == "" {
		return c, fmt.Errorf("APP_URL is required")
	}
	if u, err := url.Parse(c.AppURL); c.DevLogin && (err != nil || u.Scheme != "http" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1")) {
		return c, fmt.Errorf("DEV_LOGIN only works when APP_URL is http://localhost or http://127.0.0.1")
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
