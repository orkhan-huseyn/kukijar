package log

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestReportErrorsSendsOnlyErrorsWithoutUserID(t *testing.T) {
	got := make(chan map[string]any, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ev map[string]any
		json.NewDecoder(r.Body).Decode(&ev)
		got <- ev
	}))
	defer srv.Close()

	l := slog.New(&posthogHandler{Handler: slog.NewTextHandler(io.Discard, nil), key: "phc_test",
		url: srv.URL, version: "abc", client: srv.Client()})
	l.Info("request", "path", "/")
	l.With("user_id", "u1").Error("request failed", "err", errors.New("db down"), "path", "/t/x")

	select {
	case ev := <-got:
		props := ev["properties"].(map[string]any)
		exc := props["$exception_list"].([]any)[0].(map[string]any)
		if ev["event"] != "$exception" || ev["api_key"] != "phc_test" || exc["type"] != "request failed" ||
			exc["value"] != "db down" || props["path"] != "/t/x" || props["release"] != "abc" {
			t.Fatalf("unexpected event: %v", ev)
		}
		if _, ok := props["user_id"]; ok {
			t.Fatal("user_id must not be sent")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no event sent")
	}
	select {
	case ev := <-got:
		t.Fatalf("info line was sent: %v", ev)
	case <-time.After(100 * time.Millisecond):
	}
}
