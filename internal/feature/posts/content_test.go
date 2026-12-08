package posts

import (
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

func TestContentMarkdown(t *testing.T) {
	s := &Service{md: markdown.New("/media/")}
	code := "x = 1\n```\nnested fence\n```\n\tindented"
	c := ChunkContent{ID: "c1", TextMD: "The fix is **two lines**:", Attachments: []Attachment{
		{Type: "code", Lang: "python", Text: code},
		{Type: "quote", Text: "<script>alert(1)</script> *not bold*\nline two", Source: "[Me](javascript:alert(1))"},
		{Type: "picture", ImageID: "IMG1", Alt: "a ](x) photo"},
		{Type: "formula", Tex: `\frac{a}{b}`},
	}}
	md := toMarkdown(c, func(id string) string { return "/media/u/" + id + ".png" })
	h, err := s.md.Render(md)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script", `href="javascript`, "<em>not bold"} {
		if strings.Contains(h, bad) {
			t.Errorf("rendered %q:\n%s", bad, h)
		}
	}
	for _, want := range []string{"<strong>two lines</strong>", `data-lang="python"`, `class="source"`, `src="/media/u/IMG1.png"`, `alt="a ](x) photo"`, `\frac{a}{b}`} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q in:\n%s", want, h)
		}
	}

	// Converting the generated Markdown back keeps every attachment, code exactly as typed.
	back := FromMarkdown(md, "c1")
	if back.TextMD != c.TextMD || len(back.Attachments) != 4 {
		t.Fatalf("round trip: %+v", back)
	}
	if got := back.Attachments[0]; got.Text != code || got.Lang != "python" {
		t.Errorf("code: %q %q", got.Lang, got.Text)
	}
	if got := back.Attachments[1]; !strings.Contains(got.Text, "line two") || got.Source != "[Me](javascript:alert(1))" {
		t.Errorf("quote: %+v", got)
	}
	if got := back.Attachments[2]; got.ImageID != "IMG1" {
		t.Errorf("picture: %+v", got)
	}
	if got := back.Attachments[3]; got.Tex != `\frac{a}{b}` {
		t.Errorf("formula: %+v", got)
	}

	// Marks and link addresses are free; line breaks too.
	if n := s.Length(ChunkContent{TextMD: "**ab** [cd](https://example.com/long)\n- e", Attachments: []Attachment{{Type: "picture", Alt: "free"}, {Type: "quote", Text: "fg", Source: "h"}}}); n != 9 {
		t.Errorf("length %d, want 9", n)
	}
}

func TestFromOldMarkdown(t *testing.T) {
	old := "Intro with `code` and a list:\n\n- one\n- two\n\n```go\nfunc main() {}\n```\n\nText after the code.\n\n![diagram](/media/u/01ABC.jpg)"
	c := FromMarkdown(old, "c1")
	if c.TextMD != "Intro with `code` and a list:\n\n- one\n- two\n\nText after the code." {
		t.Errorf("text: %q", c.TextMD)
	}
	if len(c.Attachments) != 2 || c.Attachments[0].Type != "code" || c.Attachments[1].ImageID != "01ABC" || c.Attachments[1].Alt != "diagram" {
		t.Errorf("attachments: %+v", c.Attachments)
	}
}

func TestAttachmentPlacement(t *testing.T) {
	one, two, far := 1, 0, 9
	c := ChunkContent{TextMD: "First.\n\nSecond.\n\nThird.", Attachments: []Attachment{
		{Type: "formula", Tex: "a", After: &two},
		{Type: "picture", ImageID: "P", After: &one},
		{Type: "formula", Tex: "b"},
		{Type: "formula", Tex: "c", After: &far},
	}}
	got := toMarkdown(c, func(id string) string { return "/m/" + id })
	want := "$$\na\n$$\n\nFirst.\n\n![](/m/P)\n\nSecond.\n\nThird.\n\n$$\nb\n$$\n\n$$\nc\n$$"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
