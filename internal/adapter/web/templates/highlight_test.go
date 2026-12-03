package templates

import (
	"fmt"
	"strings"
	"testing"
)

func TestHighlight(t *testing.T) {
	for _, c := range []struct{ s, q, want string }{
		{"Learning Inference, inference", " INFERENCE", "[{Learning  false} {Inference true} {,  false} {inference true}]"},
		{"abc", "", "[{abc false}]"},
		{"abc", "x", "[{abc false}]"},
		{"İstanbul", "i", "[{İstanbul false}]"}, // lowercasing İ changes its length: no highlight, no panic
	} {
		if got := fmt.Sprint(highlight(c.s, c.q)); got != c.want {
			t.Errorf("highlight(%q, %q) = %s", c.s, c.q, got)
		}
	}
}

func TestSnippet(t *testing.T) {
	long := strings.Repeat("word ", 100) + "needle" + strings.Repeat(" tail", 100)
	got := snippet("<p>"+long+"</p>", "NEEDLE")
	if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") || !strings.Contains(got, "needle") {
		t.Errorf("snippet = %q", got)
	}
	if got := snippet("<p>short <b>one</b></p>", "x"); got != "short one" {
		t.Errorf("short snippet = %q", got)
	}
}
