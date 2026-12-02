package users

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/db/dbtest"
)

func TestOnboard(t *testing.T) {
	s := NewService(dbtest.Pool(t))
	ctx := context.Background()
	a := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	b := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000002"}

	if _, err := s.Get(ctx, a.UserID); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
	u, err := s.Onboard(ctx, a, OnboardInput{Handle: "@Orkan", DisplayName: " Orkan "})
	if err != nil || u.Handle != "orkan" || u.DisplayName != "Orkan" || !slices.Contains(Colors, u.Color) {
		t.Fatalf("onboard: %+v %v", u, err)
	}
	if u.CanPost || !u.Probation {
		t.Fatalf("new users must not post yet: %+v", u)
	}
	again, err := s.Onboard(ctx, a, OnboardInput{Handle: "other", DisplayName: "X"})
	if err != nil || again.Handle != "orkan" {
		t.Fatalf("second onboard should return existing: %+v %v", again, err)
	}

	cases := []struct {
		field string
		in    OnboardInput
	}{
		{"handle", OnboardInput{Handle: "ORKAN", DisplayName: "B"}}, // case-insensitive duplicate
		{"handle", OnboardInput{Handle: "a b", DisplayName: "B"}},
		{"handle", OnboardInput{Handle: "admin", DisplayName: "B"}},
		{"display_name", OnboardInput{Handle: "bee", DisplayName: "  "}},
		{"color", OnboardInput{Handle: "bee", DisplayName: "B", Color: "red"}},
	}
	for _, c := range cases {
		var ve *apperr.ValidationError
		if _, err := s.Onboard(ctx, b, c.in); !errors.As(err, &ve) || ve.Field != c.field {
			t.Errorf("%+v: want %s error, got %v", c.in, c.field, err)
		}
	}
	if err := s.CheckHandle(ctx, "ORKAN"); err == nil {
		t.Error("CheckHandle: taken handle reported free")
	}
	if err := s.CheckHandle(ctx, "bee"); err != nil {
		t.Errorf("CheckHandle: free handle: %v", err)
	}
	if u, err := s.Onboard(ctx, b, OnboardInput{Handle: "bee", DisplayName: "B", Color: "green"}); err != nil || u.Color != "green" {
		t.Errorf("picked color: %+v %v", u, err)
	}
	if _, err := s.Onboard(ctx, nil, OnboardInput{}); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("nil actor: %v", err)
	}
}
