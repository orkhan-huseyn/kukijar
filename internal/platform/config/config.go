package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	AppURL          string
	Port            string
	DatabaseURL     string
	SupabaseURL     string // storage only
	SupabaseService string
	StorageBucket   string
	GitHubClientID  string // GitHub and Google OAuth apps; sign-in is off until all four are set
	GitHubSecret    string
	GoogleClientID  string
	GoogleSecret    string
	SessionSecret   string
	CronSecret      string
	OriginSecret    string
	Version         string // commit being served; the deploy workflow sets APP_VERSION
	DevLogin        bool   // DEV_LOGIN=true: /dev/login signs in as any user without OAuth. Local only.
	PostHogKey      string // project key (public); empty turns analytics and error reporting off
	PostHogHost     string
}

func Load() (Config, error) {
	c := Config{
		AppURL:          strings.TrimRight(os.Getenv("APP_URL"), "/"),
		Port:            env("PORT", "8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		SupabaseURL:     strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"),
		SupabaseService: os.Getenv("SUPABASE_SERVICE_ROLE_KEY"),
		StorageBucket:   env("SUPABASE_STORAGE_BUCKET", "media"),
		SessionSecret:   os.Getenv("SESSION_COOKIE_SECRET"),
		GitHubClientID:  os.Getenv("GITHUB_CLIENT_ID"),
		GitHubSecret:    os.Getenv("GITHUB_CLIENT_SECRET"),
		GoogleClientID:  os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleSecret:    os.Getenv("GOOGLE_CLIENT_SECRET"),
		CronSecret:      os.Getenv("CRON_SECRET"),
		OriginSecret:    os.Getenv("ORIGIN_SECRET"),
		Version:         os.Getenv("APP_VERSION"),
		DevLogin:        os.Getenv("DEV_LOGIN") == "true",
		PostHogKey:      os.Getenv("POSTHOG_KEY"),
		PostHogHost:     strings.TrimRight(env("POSTHOG_HOST", "https://eu.i.posthog.com"), "/"),
	}
	if c.AppURL == "" {
		return c, fmt.Errorf("APP_URL is required")
	}
	if u, err := url.Parse(c.AppURL); c.DevLogin && (err != nil || u.Scheme != "http" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1")) {
		return c, fmt.Errorf("DEV_LOGIN only works when APP_URL is http://localhost or http://127.0.0.1")
	}
	if n := c.oauthKeys(); n != 0 && n != 4 {
		return c, fmt.Errorf("set all of GITHUB_CLIENT_ID, GITHUB_CLIENT_SECRET, GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET, or none")
	}
	if c.SessionSecret == "" {
		return c, fmt.Errorf("SESSION_COOKIE_SECRET is required")
	}
	return c, nil
}

// SignInEnabled is true when both GitHub and Google are configured.
func (c Config) SignInEnabled() bool { return c.oauthKeys() == 4 }

func (c Config) oauthKeys() (n int) {
	for _, v := range []string{c.GitHubClientID, c.GitHubSecret, c.GoogleClientID, c.GoogleSecret} {
		if v != "" {
			n++
		}
	}
	return n
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
