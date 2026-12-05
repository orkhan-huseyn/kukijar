package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/orkhan-huseyn/kukilog/internal/feature/users"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/config"
	"github.com/orkhan-huseyn/kukilog/internal/platform/db/dbtest"
)

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{"/write": "/write", "": "/", "//evil.com": "/", `/\evil.com`: "/", "https://evil.com": "/"} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestOAuthFlow runs login → callback → authenticated request against a fake GitHub and Google.
func TestOAuthFlow(t *testing.T) {
	exchanges := 0
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/github/token", "/google/token":
			exchanges++
			r.ParseForm()
			if r.PostForm.Get("code") != "good" || r.PostForm.Get("code_verifier") == "" || r.PostForm.Get("client_secret") == "" {
				json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"}) // GitHub's 200 error
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"access_token": "tok"})
		case "/github/api/user":
			json.NewEncoder(w).Encode(map[string]any{"id": 42, "login": "orkan", "name": "Orkan H"})
		case "/github/api/user/emails":
			json.NewEncoder(w).Encode([]map[string]any{{"email": "o@x.com", "primary": true, "verified": true}})
		case "/google/api/v1/userinfo":
			json.NewEncoder(w).Encode(map[string]any{"sub": "g-1", "email": "O@x.com", "email_verified": true, "name": "Orkan"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	cfg := config.Config{AppURL: "http://app", SessionSecret: "k"}
	verifier := auth.NewVerifier(cfg.SessionSecret)
	h := NewRouter(Deps{Cfg: cfg, Auth: auth.NewTestClient(fake.URL), Verifier: verifier,
		Users: users.NewService(dbtest.Pool(t))})
	do := func(req *http.Request, cookies []*http.Cookie) *http.Response {
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Result()
	}
	start := func(provider string) (state string, flow []*http.Cookie) {
		res := do(httptest.NewRequest("GET", "/auth/"+provider+"?next=/write", nil), nil)
		loc, _ := url.Parse(res.Header.Get("Location"))
		q := loc.Query()
		if res.StatusCode != 303 || q.Get("state") == "" || q.Get("code_challenge") != q.Get("state") ||
			q.Get("redirect_uri") != "http://app/auth/"+provider+"/callback" || q.Get("client_id") == "" {
			t.Fatalf("authorize redirect: %d %s", res.StatusCode, loc)
		}
		return q.Get("state"), res.Cookies()
	}
	signIn := func(provider string) *auth.Actor {
		state, flow := start(provider)
		res := do(httptest.NewRequest("GET", "/auth/"+provider+"/callback?code=good&state="+state, nil), flow)
		if res.StatusCode != 303 || res.Header.Get("Location") != "/write" {
			t.Fatalf("%s callback: %d %s", provider, res.StatusCode, res.Header.Get("Location"))
		}
		for _, c := range res.Cookies() {
			if c.Name == cookiePKCE && c.MaxAge >= 0 {
				t.Fatalf("verifier cookie kept after sign-in, not deleted: %+v", c)
			}
			if c.Name == cookieAccess && c.Value != "" {
				if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
					t.Fatalf("session cookie flags: %+v", c)
				}
				a, err := verifier.Verify(c.Value)
				if err != nil {
					t.Fatal(err)
				}
				return a
			}
		}
		t.Fatal("no session cookie set")
		return nil
	}

	gh := signIn("github")
	if gh.Provider != "github" || gh.Username != "orkan" || gh.Name != "Orkan H" || gh.Email != "o@x.com" {
		t.Fatalf("github actor: %+v", gh)
	}
	if g := signIn("google"); g.UserID != gh.UserID {
		t.Fatalf("same verified email should be the same person: %s vs %s", g.UserID, gh.UserID)
	}

	state, flow := start("github")
	res := do(httptest.NewRequest("GET", "/auth/github/callback?error=access_denied", nil), flow)
	if res.StatusCode != 303 || res.Header.Get("Location") != "/login?cancelled=1&next=%2Fwrite" {
		t.Fatalf("cancelled sign-in: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	for name, path := range map[string]string{
		"unknown provider": "/auth/twitter",
		"unknown callback": "/auth/twitter/callback?code=good&state=" + state,
	} {
		if res := do(httptest.NewRequest("GET", path, nil), flow); res.StatusCode != 404 {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	before := exchanges
	for name, c := range map[string]struct {
		query   string
		cookies []*http.Cookie
	}{
		"no verifier cookie":    {"code=good&state=" + state, nil},
		"empty verifier cookie": {"code=good&state=" + state, []*http.Cookie{{Name: cookiePKCE, Value: ""}}},
		"wrong state":           {"code=good&state=other", flow},
		"no state":              {"code=good", flow},
	} {
		if res := do(httptest.NewRequest("GET", "/auth/github/callback?"+c.query, nil), c.cookies); res.StatusCode != 400 {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	if exchanges != before {
		t.Fatalf("rejected callbacks still exchanged the code %d times", exchanges-before)
	}
	if res := do(httptest.NewRequest("GET", "/auth/github/callback?code=bad&state="+state, nil), flow); res.StatusCode != 400 {
		t.Fatalf("callback with bad code: %d", res.StatusCode)
	}

	session := []*http.Cookie{{Name: cookieAccess, Value: verifier.Issue(*gh)}}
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

	old := *gh
	old.IssuedAt = time.Now().Add(-48 * time.Hour)
	stale, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": gh.UserID, "iss": "kukijar", "provider": "github",
		"iat": old.IssuedAt.Unix(), "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("session:k"))
	renewed := false
	for _, c := range do(httptest.NewRequest("GET", "/login", nil), []*http.Cookie{{Name: cookieAccess, Value: stale}}).Cookies() {
		renewed = renewed || (c.Name == cookieAccess && c.Value != "" && c.Value != stale)
	}
	if !renewed {
		t.Fatal("a session older than an hour should be renewed")
	}

	// The mobile app: refused until MOBILE_REDIRECT_URL is set, then the callback hands the app a code, not a cookie.
	if res := do(httptest.NewRequest("GET", "/auth/github?app_challenge=x", nil), nil); res.StatusCode != 404 {
		t.Fatalf("app sign-in without a redirect configured: %d", res.StatusCode)
	}
	cfg.MobileRedirect = "kukijar://auth"
	h = NewRouter(Deps{Cfg: cfg, Auth: auth.NewTestClient(fake.URL), Verifier: verifier, Users: users.NewService(dbtest.Pool(t))})
	appVerifier, appChallenge := auth.NewPKCE()
	res = do(httptest.NewRequest("GET", "/auth/github?app_challenge="+appChallenge, nil), nil)
	loc, _ := url.Parse(res.Header.Get("Location"))
	res = do(httptest.NewRequest("GET", "/auth/github/callback?code=good&state="+loc.Query().Get("state"), nil), res.Cookies())
	back, _ := url.Parse(res.Header.Get("Location"))
	if res.StatusCode != 303 || back.Scheme != "kukijar" {
		t.Fatalf("app callback: %d %s", res.StatusCode, back)
	}
	for _, c := range res.Cookies() {
		if c.Name == cookieAccess && c.Value != "" {
			t.Fatal("app sign-in set a browser session")
		}
	}
	if a, err := verifier.RedeemHandoff(back.Query().Get("code"), appVerifier); err != nil || a.Provider != "github" {
		t.Fatalf("handoff: %+v %v", a, err)
	}
	res = do(httptest.NewRequest("GET", "/auth/github/callback?error=access_denied", nil), []*http.Cookie{{Name: cookieApp, Value: appChallenge}})
	if res.Header.Get("Location") != "kukijar://auth?error=cancelled" {
		t.Fatalf("app cancel: %s", res.Header.Get("Location"))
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
