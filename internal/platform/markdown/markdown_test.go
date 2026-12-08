package markdown

import (
	"strings"
	"testing"
)

const storage = "/media/"

func render(t *testing.T, src string) string {
	t.Helper()
	out, err := New(storage).Render(src)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRendersFields(t *testing.T) {
	cases := map[string][]string{
		"**bold** and `find()`":                {"<strong>bold</strong>", "<code>find()</code>"},
		"```go\nfunc main() {}\n```":           {`<div class="code" data-lang="go">`, `class="chroma"`},
		"```\nvllm serve x\n```":               {`<div class="code"><pre tabindex="0" class="chroma"><code>vllm serve x`, "</code></pre></div>"},
		"```nosuchlang\na < b\n```":            {`<pre tabindex="0" class="chroma"><code>a &lt; b`, "</code></pre></div>"},
		"Area is $\\pi r^2$ here":              {`class="math inline"`, `\pi r^2`},
		"$$\n\\int_0^1 x_i dx\n$$":             {`class="math display"`, `x_i`},
		"> Kadı sicilleri\n>\n> — Bursa, 1650": {"<blockquote>", `<p class="source">— Bursa, 1650</p>`},
		"[repo](https://github.com/a/b)":       {`href="https://github.com/a/b"`, `rel="nofollow noopener"`, `target="_blank"`},
		"- one\n- two":                         {"<ul>", "<li>one</li>"},
		"![ok](" + storage + "a.png)":          {`<img src="` + storage + `a.png"`},
	}
	for src, wants := range cases {
		out := render(t, src)
		for _, w := range wants {
			if !strings.Contains(out, w) {
				t.Errorf("%q\n got: %s\nwant: %s", src, out, w)
			}
		}
	}
}

func TestSanitizesXSS(t *testing.T) {
	bad := []string{
		"<script>alert(1)</script>",
		`<img src=x onerror=alert(1)>`,
		"[click](javascript:alert(1))",
		`<a href="https://x" onclick="alert(1)">x</a>`,
		"<iframe src=https://evil></iframe>",
		`<div style="background:url(javascript:alert(1))">x</div>`,
		"```\n</div><script>alert(1)</script>\n```",
		"```\"><script>alert(1)</script>\nx\n```",
		"![track](https://evil.com/pixel.png)",
		"![track](//evil.com/pixel.png)",
		`<svg onload=alert(1)>`,
	}
	for _, src := range bad {
		out := render(t, src)
		for _, frag := range []string{"<script", "onerror", "onclick", "onload", "javascript:", "<iframe", "style=", "evil.com"} {
			if strings.Contains(strings.ToLower(out), frag) {
				t.Errorf("%q leaked %q: %s", src, frag, out)
			}
		}
	}
}

func TestExcerpt(t *testing.T) {
	if got := Excerpt("<p>KV cache &amp; <code>paged</code>\n attention</p>", 100); got != "KV cache & paged attention" {
		t.Errorf("got %q", got)
	}
	if got := Excerpt("<p>abcdefghij</p>", 5); got != "abcd…" {
		t.Errorf("got %q", got)
	}
}
