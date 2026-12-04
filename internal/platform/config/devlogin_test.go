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
