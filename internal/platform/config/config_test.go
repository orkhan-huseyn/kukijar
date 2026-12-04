package config

import "testing"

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
