package web

import (
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
)

func TestInviteSummary(t *testing.T) {
	inv := templates.InvitePage{
		State: "valid", InviterName: "Lena Petrova", Note: "Come write with us", Expires: "17 December",
		InviterTracks: []templates.Link{{Title: "Linear algebra"}, {Title: "Rust"}},
	}
	want := "“Come write with us” — Lena. Lena is learning Linear algebra and Rust. " +
		"Accept to start your own tracks and share what you learn as kukis. Single-use invite, expires on 17 December."
	if got := inviteSummary(inv); got != want {
		t.Errorf("valid:\n got %q\nwant %q", got, want)
	}
	if got, want := inviteSummary(templates.InvitePage{State: "used", InviterName: "Lena"}),
		"This invite can no longer be used, but kukijar is open to read."; got != want {
		t.Errorf("used: got %q", got)
	}
}

func TestInviteCode(t *testing.T) {
	for in, want := range map[string]string{
		"":               "",
		"  ":             "",
		"ABCDEFGH2345":   "ABCDEFGH2345",
		" abcdefgh2345 ": "ABCDEFGH2345",
		"https://kukijar.com/invite/ABCDEFGH2345":  "ABCDEFGH2345",
		"kukijar.com/invite/ABCDEFGH2345/?utm=x#a": "ABCDEFGH2345",
		"kukijar.com/@lena":                        "KUKIJAR.COM/@LENA",
	} {
		if got := inviteCode(in); got != want {
			t.Errorf("inviteCode(%q) = %q, want %q", in, got, want)
		}
	}
}
