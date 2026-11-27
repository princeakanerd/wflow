// Package httpapi exposes the versioned HTTP API for the Pehli Saans backend.
package httpapi

import (
	"crypto/sha256"
	"net/http"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/ward"
)

type Credential struct {
	Token string
	Actor ward.Actor
}

type Config struct {
	Access []Credential
	Origin string
	Log    func(error)
}

type api struct {
	app         *service.Service
	config      Config
	credentials [][32]byte
}

type endpoint func(http.ResponseWriter, *http.Request, ward.Actor) error

func NewHandler(app *service.Service, config Config) http.Handler {
	a := &api{app: app, config: config}
	for _, item := range config.Access {
		a.credentials = append(a.credentials, sha256.Sum256([]byte(item.Token)))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		jsonReply(w, 200, map[string]any{"status": "ok", "api": "v1", "synthetic": true})
	})
	add := func(method, path string, handler endpoint) {
		mux.HandleFunc(method+" /api/v1"+path, func(w http.ResponseWriter, r *http.Request) {
			actor, err := a.authorize(r)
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
	add("GET", "/due", query(app.Due))
	add("GET", "/notifications", query(app.Notifications))
	add("GET", "/handover", a.handover)
	add("GET", "/encounters/{id}", a.encounterReport(false))
	add("GET", "/encounters/{id}/report", a.encounterReport(false))
	add("GET", "/encounters/{id}/observations.csv", a.encounterReport(true))
	add("GET", "/audio/{id}", a.audio)
	add("POST", "/voice/transcribe", a.transcribe)
	add("POST", "/voice/speak", a.speak)
	add("POST", "/voice/interpret", a.interpretVoice)
	add("POST", "/sync", a.sync)
	for path, operation := range map[string]string{
		"/encounters": "admit", "/encounters/{id}/move": "move", "/encounters/{id}/defer": "defer",
		"/proposals": "proposal", "/proposals/{id}/arm": "arm", "/proposals/{id}/cancel": "cancel",
		"/proposals/{id}/revise": "revise", "/proposals/{id}/confirm": "confirm",
		"/alerts/{id}/events": "alert-event", "/demo/advance": "advance",
	} {
		add("POST", path, a.mutate(operation))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		a.respondError(w, fault.New(404, "NOT_FOUND", "Route not found."))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		origin := r.Header.Get("Origin")
		if origin != "" && origin != config.Origin {
			a.respondError(w, fault.New(403, "ORIGIN_NOT_ALLOWED", "This browser origin is not allowed."))
			return
		}
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			if origin == "" {
				a.respondError(w, fault.New(403, "ORIGIN_NOT_ALLOWED", "A configured browser origin is required."))
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
