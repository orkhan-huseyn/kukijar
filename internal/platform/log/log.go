package log

import (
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
