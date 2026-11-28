package httpapi

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"pehli-saans/backend/internal/fault"
)

const requestIDHeader = "X-Request-ID"

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,100}$`)

func newRequestID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// statusWriter remembers the response status for logging and metrics.
type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if !w.wrote {
		w.status, w.wrote = status, true
	}
	w.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach deadline and flush methods.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Hijack supports the WebSocket upgrade and records it as status 101.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("connection cannot be hijacked")
	}
	if !w.wrote {
		w.status, w.wrote = http.StatusSwitchingProtocols, true
	}
	return h.Hijack()
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

type ctxKey int

const requestIDKey ctxKey = 1

// RequestID returns the request ID carried by ctx, if any.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// observe wraps the router with request IDs, panic recovery, structured
// access logs and request metrics. Logs and labels use the matched route
// pattern, never the raw path, so encounter or proposal IDs and any clinical
// content stay out of telemetry.
func (a *api) observe(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get(requestIDHeader)
		if !validRequestID.MatchString(id) {
			id = newRequestID()
		}
		w.Header().Set(requestIDHeader, id)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey, id))
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		_, pattern := mux.Handler(r)
		if pattern == "" || pattern == "/" {
			pattern = "unmatched"
		}
		defer func() {
			if recovered := recover(); recovered != nil {
				a.logger().Error("panic", "request_id", id, "route", pattern)
				if !sw.wrote {
					a.respondError(sw, fault.New(500, "INTERNAL_ERROR", "The request could not be completed."))
				}
			}
			elapsed := time.Since(start)
			status := strconv.Itoa(sw.status)
			a.config.Metrics.Inc("pehli_http_requests_total", "HTTP requests by route and status.",
				"route", pattern, "status", status)
			a.config.Metrics.Observe("pehli_http_request_duration_seconds", "HTTP request latency.",
				elapsed.Seconds(), "route", pattern)
			level := slog.LevelInfo
			if sw.status >= 500 {
				level = slog.LevelError
			}
			a.logger().Log(r.Context(), level, "request", "request_id", id, "method", r.Method,
				"route", pattern, "status", sw.status, "duration_ms", elapsed.Milliseconds())
		}()
		next.ServeHTTP(sw, r)
	})
}

func (a *api) logger() *slog.Logger {
	if a.config.Logger != nil {
		return a.config.Logger
	}
	return slog.New(slog.DiscardHandler)
}
