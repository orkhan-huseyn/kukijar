// Package auth talks to Supabase Auth over HTTP (PKCE flows) and verifies its JWTs.
package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	baseURL string // SUPABASE_URL
	anonKey string
	http    *http.Client
}

func NewClient(baseURL, anonKey string) *Client {
	return &Client{baseURL: baseURL, anonKey: anonKey, http: &http.Client{Timeout: 10 * time.Second}}
}

// NewPKCE returns a random verifier and its S256 challenge.
func NewPKCE() (verifier, challenge string) {
	b := make([]byte, 32)
	rand.Read(b)
	verifier = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func (c *Client) AuthorizeURL(provider, redirectTo, challenge string) string {
	q := url.Values{
		"provider":              {provider},
		"redirect_to":           {redirectTo},
		"code_challenge":        {challenge},
		"code_challenge_method": {"s256"},
	}
	if provider == "google" {
		q.Set("scopes", "openid email profile") // basic scopes need no Google app verification
	}
	return c.baseURL + "/auth/v1/authorize?" + q.Encode()
}

type Session struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	User         struct {
		ID           string `json:"id"`
		Email        string `json:"email"`
		UserMetadata struct {
			UserName string `json:"user_name"`
			FullName string `json:"full_name"`
			Name     string `json:"name"`
		} `json:"user_metadata"`
	} `json:"user"`
}

// SendMagicLink asks Supabase to email a PKCE magic link that lands on redirectTo.
func (c *Client) SendMagicLink(ctx context.Context, email, redirectTo, challenge string) error {
	body := map[string]any{"email": email, "create_user": true,
		"code_challenge": challenge, "code_challenge_method": "s256"}
	return c.post(ctx, "/auth/v1/otp?redirect_to="+url.QueryEscape(redirectTo), body, nil)
}

func (c *Client) ExchangeCode(ctx context.Context, code, verifier string) (*Session, error) {
	var s Session
	err := c.post(ctx, "/auth/v1/token?grant_type=pkce", map[string]string{"auth_code": code, "code_verifier": verifier}, &s)
	return &s, err
}

func (c *Client) Refresh(ctx context.Context, refreshToken string) (*Session, error) {
	var s Session
	err := c.post(ctx, "/auth/v1/token?grant_type=refresh_token", map[string]string{"refresh_token": refreshToken}, &s)
	return &s, err
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("apikey", c.anonKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct {
			Msg  string `json:"msg"`
			Code string `json:"error_code"`
		}
		json.NewDecoder(res.Body).Decode(&e)
		return fmt.Errorf("supabase %s: %d %s %s", path, res.StatusCode, e.Code, e.Msg)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}
