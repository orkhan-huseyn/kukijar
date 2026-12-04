package log

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"time"
)

func Setup() *slog.Logger {
	l := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(l)
	return l
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Requests logs one line per request and turns panics into the given 500 handler.
func Requests(next http.Handler, onPanic http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if p := recover(); p != nil {
				slog.Error("panic", "err", p, "path", r.URL.Path, "stack", string(debug.Stack()))
				sw.status = http.StatusInternalServerError
				onPanic(sw, r)
			}
			attrs := []any{"method", r.Method, "path", r.URL.Path, "status", sw.status,
				"duration_ms", time.Since(start).Milliseconds()}
			if uid, ok := r.Context().Value(UserIDKey{}).(string); ok && uid != "" {
				attrs = append(attrs, "user_id", uid)
			}
			slog.Info("request", attrs...)
		}()
		next.ServeHTTP(sw, r)
	})
}

// UserIDKey is set in the request context by auth middleware so request logs include it.
type UserIDKey struct{}

// ReportErrors also sends every error-level log line to PostHog error tracking. An empty key does nothing.
func ReportErrors(key, host, version string) {
	if key == "" {
		return
	}
	slog.SetDefault(slog.New(&posthogHandler{Handler: slog.Default().Handler(), key: key,
		url: host + "/i/v0/e/", version: version, client: &http.Client{Timeout: 5 * time.Second}}))
}

type posthogHandler struct {
	slog.Handler
	key, url, version string
	client            *http.Client
	attrs             []slog.Attr
}

func (h *posthogHandler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.Handler = h.Handler.WithAttrs(as)
	c.attrs = append(append([]slog.Attr{}, h.attrs...), as...)
	return &c
}

// shortcut: groups are not flattened into the PostHog properties; nothing here uses slog groups yet.
func (h *posthogHandler) WithGroup(name string) slog.Handler {
	c := *h
	c.Handler = h.Handler.WithGroup(name)
	return &c
}

func (h *posthogHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		props := map[string]any{"$process_person_profile": false, "release": h.version}
		value := r.Message
		add := func(a slog.Attr) bool {
			switch a.Key {
			case "user_id": // events stay anonymous
			case "err":
				value = a.Value.String()
			default:
				props[a.Key] = a.Value.String()
			}
			return true
		}
		for _, a := range h.attrs {
			add(a)
		}
		r.Attrs(add)
		props["$exception_list"] = []map[string]any{{"type": r.Message, "value": value,
			"mechanism": map[string]any{"handled": r.Message != "panic", "synthetic": false}}}
		body, _ := json.Marshal(map[string]any{"api_key": h.key, "event": "$exception",
			"distinct_id": "kukijar-server", "timestamp": r.Time, "properties": props})
		go h.send(body)
	}
	return h.Handler.Handle(ctx, r)
}

func (h *posthogHandler) send(body []byte) {
	resp, err := h.client.Post(h.url, "application/json", bytes.NewReader(body))
	if err != nil {
		slog.Warn("posthog: send failed", "err", err) // warn, not error: an error would loop back here
		return
	}
	resp.Body.Close()
}
