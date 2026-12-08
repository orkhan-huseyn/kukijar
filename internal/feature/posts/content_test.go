package posts

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

func TestContentMarkdown(t *testing.T) {
	s := &Service{md: markdown.New("/media/")}
	code := "x = 1\n```\nnested fence\n```\n\tindented"
	c := ChunkContent{ID: "c1", Blocks: []Block{
		{Type: "text", MD: "The fix is **two lines**:"},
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
	if len(back.Blocks) != 5 || back.Blocks[0].MD != c.Blocks[0].MD {
		t.Fatalf("round trip: %+v", back)
	}
	if got := back.Blocks[1]; got.Text != code || got.Lang != "python" {
		t.Errorf("code: %q %q", got.Lang, got.Text)
	}
	if got := back.Blocks[2]; !strings.Contains(got.Text, "line two") || got.Source != "[Me](javascript:alert(1))" {
		t.Errorf("quote: %+v", got)
	}
	if got := back.Blocks[3]; got.ImageID != "IMG1" {
		t.Errorf("picture: %+v", got)
	}
	if got := back.Blocks[4]; got.Tex != `\frac{a}{b}` {
		t.Errorf("formula: %+v", got)
	}

	// Marks and link addresses are free; line breaks too.
	if n := s.Length(NewChunk("", "**ab** [cd](https://example.com/long)\n- e", []Block{{Type: "picture", Alt: "free"}, {Type: "quote", Text: "fg", Source: "h"}})); n != 9 {
		t.Errorf("length %d, want 9", n)
	}
}

func TestFromOldMarkdown(t *testing.T) {
	// Written as Markdown before the editor: every piece stays where it was written.
	old := "Intro with `code` and a list:\n\n- one\n- two\n\n```go\nfunc main() {}\n```\n\nText after the code.\n\n![diagram](/media/u/01ABC.jpg)\n\nLast words."
	c := FromMarkdown(old, "c1")
	var got []string
	for _, b := range c.Blocks {
		got = append(got, b.Type+":"+b.MD+b.Text+b.ImageID)
	}
	want := []string{"text:Intro with `code` and a list:\n\n- one\n- two", "code:func main() {}", "text:Text after the code.", "picture:01ABC", "text:Last words."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("blocks:\n%q\nwant\n%q", got, want)
	}
	if md := toMarkdown(c, func(id string) string { return "/media/u/" + id + ".jpg" }); md != old {
		t.Errorf("back to Markdown:\n%s", md)
	}
}

func TestOldShapeReads(t *testing.T) {
	// Saved before blocks: text_md first, then attachments, exactly as the editor showed them.
	var c Content
	if err := json.Unmarshal([]byte(`{"v":1,"chunks":[{"id":"c1","text_md":"Hi **there**","attachments":[{"id":"a1","type":"code","lang":"go","lang_auto":true,"text":"x := 1"},{"id":"a2","type":"picture","image_id":"P","alt":"a cat"}]},{"id":"c2","text_md":"","attachments":[]}]}`), &c); err != nil {
		t.Fatal(err)
	}
	want := []Block{{Type: "text", MD: "Hi **there**"}, {ID: "a1", Type: "code", Lang: "go", LangAuto: true, Text: "x := 1"}, {ID: "a2", Type: "picture", ImageID: "P", Alt: "a cat"}}
	if !reflect.DeepEqual(c.Chunks[0].Blocks, want) || c.Chunks[0].ID != "c1" {
		t.Errorf("chunk 1: %+v", c.Chunks[0])
	}
	if c.Chunks[1].Blocks == nil || len(c.Chunks[1].Blocks) != 0 {
		t.Errorf("chunk 2: %+v", c.Chunks[1])
	}
	// Written back, it's blocks only.
	b, _ := json.Marshal(c)
	if strings.Contains(string(b), "text_md") || !strings.Contains(string(b), `"blocks":[]`) {
		t.Errorf("written: %s", b)
	}
}

func TestTrimEndBreaks(t *testing.T) {
	for in, want := range map[string]string{
		"- a _b_\\\n- c\\\n  - d\\": "- a _b_\n- c\n  - d", // the editor's stray breaks
		"- \\\n- x\\\n\nnext":       "- \n- x\n\nnext",
		"line\\\nnext":              "line\\\nnext",    // a real break
		"typed \\\\\n- x":           "typed \\\\\n- x", // an escaped backslash the writer typed
		"x\\\n2. y":                 "x\\\n2. y",       // "2." can't start a list here, so the break is real
		"Clark \\& Chalmers":        "Clark \\& Chalmers",
	} {
		if got := trimEndBreaks(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
