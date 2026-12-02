package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestPKCEChallengeMatchesVerifier(t *testing.T) {
	v, c := NewPKCE()
	sum := sha256.Sum256([]byte(v))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != c || len(v) < 43 {
		t.Fatalf("bad pkce pair %q %q", v, c)
	}
}

func TestAuthorizeURL(t *testing.T) {
	u, _ := url.Parse(NewClient("https://x.supabase.co", "k").AuthorizeURL("github", "http://app/auth/callback", "ch"))
	q := u.Query()
	if u.Path != "/auth/v1/authorize" || q.Get("provider") != "github" || q.Get("code_challenge") != "ch" ||
		q.Get("code_challenge_method") != "s256" || q.Get("redirect_to") != "http://app/auth/callback" {
		t.Fatalf("bad url %s", u)
	}
	if q.Get("scopes") != "" {
		t.Fatal("github must not request extra scopes")
	}
	g, _ := url.Parse(NewClient("https://x.supabase.co", "k").AuthorizeURL("google", "http://app/auth/callback", "ch"))
	if g.Query().Get("provider") != "google" || g.Query().Get("scopes") != "openid email profile" {
		t.Fatalf("bad google url %s", g)
	}
}

func TestExchangeCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Query().Get("grant_type") != "pkce" || body["auth_code"] != "c1" || body["code_verifier"] != "v1" || r.Header.Get("apikey") != "k" {
			http.Error(w, `{"msg":"bad"}`, 400)
			return
		}
		w.Write([]byte(`{"access_token":"a","refresh_token":"r","expires_in":3600,"user":{"id":"u1"}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "k")
	s, err := c.ExchangeCode(context.Background(), "c1", "v1")
	if err != nil || s.AccessToken != "a" || s.User.ID != "u1" {
		t.Fatalf("got %+v, %v", s, err)
	}
	if _, err := c.ExchangeCode(context.Background(), "wrong", "v1"); err == nil {
		t.Fatal("want error for bad code")
	}
}
