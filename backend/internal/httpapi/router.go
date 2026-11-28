// Package httpapi exposes the versioned HTTP API for the Pehli Saans backend.
package httpapi

import (
	"crypto/sha256"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/openapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/stream"
	"pehli-saans/backend/internal/telemetry"
	"pehli-saans/backend/internal/ward"
)

type Credential struct {
	Token string
	Actor ward.Actor
}

type Config struct {
	Access  []Credential
	Origin  string
	Version string
	// Log receives unexpected internal errors (kept for tests and simple wiring).
	Log    func(error)
	Logger *slog.Logger
	// Metrics may be nil; every recording call is then a no-op.
	Metrics *telemetry.Registry
	// StreamLimits overrides the recognition stream limits; zero uses defaults.
	StreamLimits stream.Limits
	// RateLimitPerMinute bounds POST requests per actor; zero disables it.
	RateLimitPerMinute int
	Clock              func() time.Time
	// WebDir serves the built web app (frontend/dist) at /; empty serves
	// the API only.
	WebDir string
	// OpenDemo accepts any host name without a token (public synthetic
	// demo); rate limits then apply per visitor rather than per actor.
	OpenDemo bool
}

type api struct {
	app         *service.Service
	config      Config
	credentials [][32]byte
	limit       *limiter
	spec        []byte
	streams     streams
	// streamLimits bound recognition streams; tests shorten them.
	streamLimits stream.Limits
}

type endpoint func(http.ResponseWriter, *http.Request, ward.Actor) error

// guard authenticates, rate-limits writes, and renders errors.
func (a *api) guard(method string, handler endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := a.authorize(r)
		if err == nil && method == http.MethodPost {
			if ok, wait := a.limit.allow(a.rateKey(r, actor)); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
				err = fault.New(429, "RATE_LIMITED", "Too many requests. Wait briefly and retry.")
			}
		}
		if err == nil {
			err = handler(w, r, actor)
		}
		if err != nil {
			a.respondError(w, err)
		}
	}
}

func (a *api) health(w http.ResponseWriter, _ *http.Request) {
	jsonReply(w, 200, map[string]any{"status": "ok", "api": "v1", "version": a.config.Version, "synthetic": true})
}

func (a *api) ready(w http.ResponseWriter, r *http.Request) {
	ready := a.app.Ready(r.Context())
	status := http.StatusOK
	if !ready.Ready {
		status = http.StatusServiceUnavailable
	}
	jsonReply(w, status, map[string]any{"version": a.config.Version, "readiness": ready})
}

func (a *api) metrics(w http.ResponseWriter, r *http.Request) {
	if _, err := a.authorize(r); err != nil {
		a.respondError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_ = a.config.Metrics.Write(w)
}

func (a *api) openapi(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(a.spec)
}

func NewHandler(app *service.Service, config Config) http.Handler {
	if config.Version == "" {
		config.Version = "dev"
	}
	a := &api{app: app, config: config, limit: newLimiter(config.RateLimitPerMinute, config.Clock)}
	for _, item := range config.Access {
		a.credentials = append(a.credentials, sha256.Sum256([]byte(item.Token)))
	}
	a.streamLimits = config.StreamLimits
	if a.streamLimits == (stream.Limits{}) {
		a.streamLimits = stream.DefaultLimits()
	}
	spec, err := openapi.Marshal(a.document())
	if err != nil {
		panic(err) // built from static Go values; a failure is a programming error
	}
	a.spec = spec
	mux := http.NewServeMux()
	for _, rt := range a.routes() {
		pattern := rt.doc.Method + " " + rt.doc.Path
		if rt.raw != nil {
			mux.HandleFunc(pattern, rt.raw)
			continue
		}
		mux.HandleFunc(pattern, a.guard(rt.doc.Method, rt.handle))
	}
	var web http.HandlerFunc
	if config.WebDir != "" {
		web = webApp(config.WebDir)
	}
	mux.HandleFunc("/", a.fallback(web))
	cors := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		origin := r.Header.Get("Origin")
		if origin != "" && sameOrigin(origin, r.Host) {
			origin = "" // the served web app itself, not a cross-origin caller
		}
		if origin != "" && origin != config.Origin {
			a.respondError(w, fault.New(403, "ORIGIN_NOT_ALLOWED", "This browser origin is not allowed."))
			return
		}
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			if origin == "" {
				a.respondError(w, fault.New(403, "ORIGIN_NOT_ALLOWED", "A configured browser origin is required."))
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Request-ID, X-Device-ID")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
	return a.observe(mux, cors)
}
