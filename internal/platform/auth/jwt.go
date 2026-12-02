package auth

import (
	"context"
	"errors"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

// Actor is whoever makes the request; services take it instead of http.Request.
type Actor struct {
	UserID   string
	Email    string
	Name     string // from the identity provider, used to prefill onboarding
	Username string
	Provider string // "github" or "email"
}

type actorKey struct{}

func WithActor(ctx context.Context, a *Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom returns the signed-in actor or nil.
func ActorFrom(ctx context.Context) *Actor {
	a, _ := ctx.Value(actorKey{}).(*Actor)
	return a
}

var ErrExpired = errors.New("token expired")

type Verifier struct {
	keyfunc jwt.Keyfunc
	issuer  string
}

// NewVerifier verifies Supabase access tokens against the project's JWKS (keys are cached and refreshed).
func NewVerifier(ctx context.Context, supabaseURL string) (*Verifier, error) {
	k, err := keyfunc.NewDefaultCtx(ctx, []string{supabaseURL + "/auth/v1/.well-known/jwks.json"})
	if err != nil {
		return nil, err
	}
	return &Verifier{keyfunc: k.Keyfunc, issuer: supabaseURL + "/auth/v1"}, nil
}

type claims struct {
	Email        string `json:"email"`
	UserMetadata struct {
		UserName string `json:"user_name"`
		FullName string `json:"full_name"`
		Name     string `json:"name"`
	} `json:"user_metadata"`
	AppMetadata struct {
		Provider string `json:"provider"`
	} `json:"app_metadata"`
	jwt.RegisteredClaims
}

// Verify returns the actor for a valid token, ErrExpired for an expired one, or another error.
func (v *Verifier) Verify(token string) (*Actor, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, v.keyfunc,
		jwt.WithValidMethods([]string{"ES256", "RS256"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience("authenticated"),
		jwt.WithExpirationRequired(),
	)
	if errors.Is(err, jwt.ErrTokenExpired) {
		return nil, ErrExpired
	}
	if err != nil {
		return nil, err
	}
	if c.Subject == "" {
		return nil, errors.New("token has no subject")
	}
	name := c.UserMetadata.FullName
	if name == "" {
		name = c.UserMetadata.Name
	}
	return &Actor{UserID: c.Subject, Email: c.Email, Name: name,
		Username: c.UserMetadata.UserName, Provider: c.AppMetadata.Provider}, nil
}

// NewStaticVerifier verifies with one known public key; used by tests.
func NewStaticVerifier(supabaseURL string, key any) *Verifier {
	return &Verifier{keyfunc: func(*jwt.Token) (any, error) { return key, nil }, issuer: supabaseURL + "/auth/v1"}
}
