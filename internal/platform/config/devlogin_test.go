package config

import "testing"

func TestDevLoginLocalOnly(t *testing.T) {
	t.Setenv("SESSION_COOKIE_SECRET", "x")
	t.Setenv("DEV_LOGIN", "true")
	for app, ok := range map[string]bool{"http://localhost:8080": true, "http://127.0.0.1:8081": true,
		"https://kukijar.com": false, "http://localhost.evil.com": false, "https://localhost:8080": false} {
		t.Setenv("APP_URL", app)
		if _, err := Load(); (err == nil) != ok {
			t.Errorf("%s: err %v", app, err)
		}
	}
}

func TestOAuthAllOrNothing(t *testing.T) {
	t.Setenv("SESSION_COOKIE_SECRET", "x")
	t.Setenv("APP_URL", "https://kukijar.com")
	t.Setenv("GITHUB_CLIENT_ID", "id")
	if _, err := Load(); err == nil {
		t.Fatal("half-configured OAuth should fail to start")
	}
	t.Setenv("GITHUB_CLIENT_SECRET", "s")
	t.Setenv("GOOGLE_CLIENT_ID", "id")
	t.Setenv("GOOGLE_CLIENT_SECRET", "s")
	if c, err := Load(); err != nil || !c.SignInEnabled() {
		t.Fatalf("all four set: %v", err)
	}
}
