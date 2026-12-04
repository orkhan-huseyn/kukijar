package web

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/config"
)

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{"/write": "/write", "": "/", "//evil.com": "/", `/\evil.com`: "/", "https://evil.com": "/"} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestGitHubPKCEFlow runs login → callback → authenticated request against a fake Supabase.
func TestGitHubPKCEFlow(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	var supa *httptest.Server
	exchanges := 0
	supa = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		exchanges++
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["auth_code"] != "good" || body["code_verifier"] == "" {
			http.Error(w, "{}", 400)
			return
		}
		tok, _ := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"sub": "u1", "aud": "authenticated",
			"iss": supa.URL + "/auth/v1", "exp": time.Now().Add(time.Hour).Unix()}).SignedString(key)
		json.NewEncoder(w).Encode(map[string]any{"access_token": tok, "refresh_token": "r", "user": map[string]string{"id": "u1"}})
	}))
	defer supa.Close()

	h := NewRouter(Deps{
		Cfg:      config.Config{AppURL: "http://app", SessionSecret: "k"},
		Auth:     auth.NewClient(supa.URL, "anon"),
		Verifier: auth.NewStaticVerifier(supa.URL, &key.PublicKey),
	})
	do := func(req *http.Request, cookies []*http.Cookie) *http.Response {
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Result()
	}

	res := do(httptest.NewRequest("GET", "/auth/github?next=/write", nil), nil)
	loc, _ := url.Parse(res.Header.Get("Location"))
	if res.StatusCode != 303 || loc.Query().Get("code_challenge") == "" || loc.Query().Get("redirect_to") != "http://app/auth/callback" {
		t.Fatalf("authorize redirect: %d %s", res.StatusCode, loc)
	}
	flow := res.Cookies()
	if res := do(httptest.NewRequest("GET", "/auth/google", nil), nil); res.StatusCode != 303 {
		t.Fatalf("google: %d", res.StatusCode)
	}
	res = do(httptest.NewRequest("GET", "/auth/callback?error=access_denied", nil), flow)
	if res.StatusCode != 303 || res.Header.Get("Location") != "/login?cancelled=1&next=%2Fwrite" {
		t.Fatalf("cancelled sign-in: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res := do(httptest.NewRequest("GET", "/auth/twitter", nil), nil); res.StatusCode != 404 {
		t.Fatalf("unknown provider: %d", res.StatusCode)
	}

	if res := do(httptest.NewRequest("GET", "/auth/callback?code=good", nil), nil); res.StatusCode != 400 {
		t.Fatalf("callback without verifier cookie: %d", res.StatusCode)
	}
	if res := do(httptest.NewRequest("GET", "/auth/callback?code=bad", nil), flow); res.StatusCode != 400 {
		t.Fatalf("callback with bad code: %d", res.StatusCode)
	}
	res = do(httptest.NewRequest("GET", "/auth/callback?code=good", nil), flow)
	if res.StatusCode != 303 || res.Header.Get("Location") != "/write" {
		t.Fatalf("callback: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	for _, c := range res.Cookies() {
		if c.Name == cookiePKCE && c.MaxAge >= 0 {
			t.Fatalf("verifier cookie kept after sign-in, not deleted: %+v", c)
		}
	}
	before := exchanges
	empty := []*http.Cookie{{Name: cookiePKCE, Value: ""}}
	if res := do(httptest.NewRequest("GET", "/auth/callback?code=good", nil), empty); res.StatusCode != 400 || exchanges != before {
		t.Fatalf("callback with empty verifier: %d, exchanged %d times", res.StatusCode, exchanges-before)
	}
	var session []*http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == cookieAccess && c.Value != "" {
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
				t.Fatalf("session cookie flags: %+v", c)
			}
			session = append(session, c)
		}
	}
	if len(session) != 1 {
		t.Fatal("no access cookie set")
	}
	if res := do(httptest.NewRequest("GET", "/login", nil), session); res.StatusCode != 303 {
		t.Fatalf("signed-in /login should redirect, got %d", res.StatusCode)
	}

	bearer := httptest.NewRequest("GET", "/login", nil)
	bearer.Header.Set("Authorization", "Bearer "+session[0].Value)
	if res := do(bearer, nil); res.StatusCode != 303 {
		t.Fatalf("bearer token not accepted: %d", res.StatusCode)
	}
	bad := httptest.NewRequest("GET", "/", nil)
	bad.Header.Set("Authorization", "Bearer "+strings.Repeat("x", 20))
	if res := do(bad, nil); res.StatusCode != 401 {
		t.Fatalf("bad bearer: %d", res.StatusCode)
	}
}

func TestSuggestHandle(t *testing.T) {
	cases := map[auth.Actor]string{
		{Username: "Orkan-H"}:                        "orkanh",
		{Email: "Amira.Haddad+kuki@gmail.com"}:       "amirahaddadkuki",
		{Email: "a.very.long.local.part.name@x.com"}: "averylonglocalpartna",
	}
	for a, want := range cases {
		if got := suggestHandle(&a); got != want {
			t.Errorf("suggestHandle(%+v) = %q, want %q", a, got, want)
		}
	}
}
