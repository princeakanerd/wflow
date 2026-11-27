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
	"pehli-saans/backend/internal/service"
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
	// RateLimitPerMinute bounds POST requests per actor; zero disables it.
	RateLimitPerMinute int
	Clock              func() time.Time
}

type api struct {
	app         *service.Service
	config      Config
	credentials [][32]byte
	limit       *limiter
}

type endpoint func(http.ResponseWriter, *http.Request, ward.Actor) error

func NewHandler(app *service.Service, config Config) http.Handler {
	if config.Version == "" {
		config.Version = "dev"
	}
	a := &api{app: app, config: config, limit: newLimiter(config.RateLimitPerMinute, config.Clock)}
	for _, item := range config.Access {
		a.credentials = append(a.credentials, sha256.Sum256([]byte(item.Token)))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		jsonReply(w, 200, map[string]any{"status": "ok", "api": "v1", "version": config.Version, "synthetic": true})
	})
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		ready := app.Ready(r.Context())
		status := http.StatusOK
		if !ready.Ready {
			status = http.StatusServiceUnavailable
		}
		jsonReply(w, status, map[string]any{"version": config.Version, "readiness": ready})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		if _, err := a.authorize(r); err != nil {
			a.respondError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_ = config.Metrics.Write(w)
	})
	add := func(method, path string, handler endpoint) {
		mux.HandleFunc(method+" /api/v1"+path, func(w http.ResponseWriter, r *http.Request) {
			actor, err := a.authorize(r)
			if err == nil && method == http.MethodPost {
				if ok, wait := a.limit.allow(actor.ID); !ok {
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
		})
	}
	add("GET", "/capabilities", a.capabilities)
	add("GET", "/ward", query(app.Ward))
	add("GET", "/due", a.due)
	add("GET", "/config", query(app.Config))
	add("GET", "/encounters", a.encounters)
	add("GET", "/handover/speech", a.handoverSpeech)
	add("GET", "/shifts/current", a.currentShift)
	add("GET", "/export/backup", a.exportBackup)
	add("POST", "/import/preview", a.importPreview)
	add("GET", "/audit", a.audit)
	add("GET", "/metrics/pilot", query(app.Pilot))
	add("GET", "/demo/backups", query(app.Backups))
	add("GET", "/notifications", query(app.Notifications))
	add("GET", "/handover", a.handover)
	add("GET", "/encounters/{id}", a.encounterReport(false))
	add("GET", "/encounters/{id}/report", a.encounterReport(false))
	add("GET", "/encounters/{id}/observations.csv", a.encounterReport(true))
	add("GET", "/audio/{id}", a.audio)
	add("POST", "/voice/transcribe", a.transcribe)
	add("POST", "/voice/speak", a.speak)
	add("POST", "/voice/interpret", a.interpretVoice)
	add("POST", "/voice/command", a.voiceCommand)
	add("GET", "/voice/providers", a.voiceProviders)
	add("POST", "/sync", a.sync)
	for path, operation := range map[string]string{
		"/encounters": "admit", "/encounters/{id}/move": "move", "/encounters/{id}/defer": "defer",
		"/proposals": "proposal", "/proposals/{id}/arm": "arm", "/proposals/{id}/cancel": "cancel",
		"/proposals/{id}/revise": "revise", "/proposals/{id}/confirm": "confirm",
		"/alerts/{id}/events": "alert-event", "/demo/advance": "advance",
		"/shifts": "shift-start", "/shifts/{id}/pause": "shift-pause", "/shifts/{id}/resume": "shift-resume",
		"/shifts/{id}/end": "shift-end", "/demo/clock": "clock", "/demo/reset": "reset", "/demo/restore": "restore",
		"/handover/acknowledgements": "handover-ack",
	} {
		add("POST", path, a.mutate(operation))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		a.respondError(w, fault.New(404, "NOT_FOUND", "Route not found."))
	})
	cors := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		origin := r.Header.Get("Origin")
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
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Request-ID")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
	return a.observe(mux, cors)
}
