package web

import (
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
)

// The form without JavaScript sends each block in order; empty text boxes between blocks are dropped.
func TestComposerFormKeepsOrder(t *testing.T) {
	f := url.Values{"chunk": {""}}
	add := func(typ, md, text string) {
		for k, v := range map[string]string{"att_chunk": "0", "att_id": "", "att_type": typ, "att_image": "", "att_md": md,
			"att_lang": "", "att_auto": "", "att_text": text, "att_source": "", "att_alt": "", "att_tex": ""} {
			f[k] = append(f[k], v)
		}
	}
	add("text", "Before", "")
	add("code", "", "x := 1")
	add("text", "  ", "")
	add("quote", "", "Q")
	add("text", "After", "")
	r := httptest.NewRequest("POST", "/write", strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	got := composerForm(r).Content.Chunks[0].Blocks
	want := []posts.Block{{Type: "text", MD: "Before"}, {Type: "code", Text: "x := 1"}, {Type: "quote", Text: "Q"}, {Type: "text", MD: "After"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}

	c := posts.Content{Chunks: []posts.ChunkContent{{ID: "c1", Blocks: got}}}
	editContent(&c, "rm-0-1") // the quote: its neighbours are code and text, so nothing joins
	editContent(&c, "rm-0-0") // the code: the text on either side becomes one block
	want = []posts.Block{{Type: "text", MD: "Before\n\nAfter"}}
	if !reflect.DeepEqual(c.Chunks[0].Blocks, want) {
		t.Fatalf("after remove: %+v", c.Chunks[0].Blocks)
	}
	editContent(&c, "rm-0-x") // a bad index removes nothing
	if len(c.Chunks[0].Blocks) != 1 {
		t.Fatalf("bad index removed a block: %+v", c.Chunks[0].Blocks)
	}
}
