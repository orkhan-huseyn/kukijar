package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestVerify(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	v := &Verifier{issuer: "https://x.supabase.co/auth/v1",
		keyfunc: func(*jwt.Token) (any, error) { return &key.PublicKey, nil }}

	sign := func(k *ecdsa.PrivateKey, mod func(jwt.MapClaims)) string {
		c := jwt.MapClaims{"sub": "u1", "email": "a@b.c", "aud": "authenticated",
			"iss": "https://x.supabase.co/auth/v1", "exp": time.Now().Add(time.Hour).Unix(),
			"user_metadata": map[string]string{"user_name": "orkan", "full_name": "Orkan H"},
			"app_metadata":  map[string]string{"provider": "github"}}
		mod(c)
		s, _ := jwt.NewWithClaims(jwt.SigningMethodES256, c).SignedString(k)
		return s
	}
	keep := func(jwt.MapClaims) {}

	if a, err := v.Verify(sign(key, keep)); err != nil || a.UserID != "u1" || a.Email != "a@b.c" || a.Name != "Orkan H" || a.Username != "orkan" || a.Provider != "github" {
		t.Fatalf("valid token: %+v %v", a, err)
	}
	if _, err := v.Verify(sign(key, func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Minute).Unix() })); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired: %v", err)
	}
	bad := map[string]string{
		"other key":    sign(other, keep),
		"wrong issuer": sign(key, func(c jwt.MapClaims) { c["iss"] = "https://evil/auth/v1" }),
		"wrong aud":    sign(key, func(c jwt.MapClaims) { c["aud"] = "anon" }),
		"no exp":       sign(key, func(c jwt.MapClaims) { delete(c, "exp") }),
		"none alg":     "eyJhbGciOiJub25lIn0.eyJzdWIiOiJ1MSJ9.",
	}
	for name, tok := range bad {
		if _, err := v.Verify(tok); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
