package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPut(t *testing.T) {
	var gotPath, gotAuth, gotType, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotPath, gotAuth, gotType, gotBody = r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(b)
		if strings.Contains(r.URL.Path, "fail") {
			http.Error(w, `{"error":"nope"}`, 400)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "svc", "media")

	url, err := c.Put(context.Background(), "u1/a.png", "image/png", strings.NewReader("png"))
	if err != nil || url != srv.URL+"/storage/v1/object/public/media/u1/a.png" {
		t.Fatalf("put: %s %v", url, err)
	}
	if gotPath != "/storage/v1/object/media/u1/a.png" || gotAuth != "Bearer svc" || gotType != "image/png" || gotBody != "png" {
		t.Fatalf("request: %s %s %s %s", gotPath, gotAuth, gotType, gotBody)
	}
	if _, err := c.Put(context.Background(), "fail.png", "image/png", strings.NewReader("x")); err == nil {
		t.Fatal("want error on 400")
	}
}
