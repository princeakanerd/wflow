package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"net"
	"net/http"
	"regexp"
	"strings"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/ward"
)

var bearer = regexp.MustCompile(`(?i)^bearer ([^\s]+)$`)

// authorize identifies the clinician from the bearer token and the device
// from the optional X-Device-ID header [USR-002].
func (a *api) authorize(r *http.Request) (ward.Actor, error) {
	actor, err := a.clinician(r)
	if err != nil {
		return actor, err
	}
	if device := r.Header.Get("X-Device-ID"); device != "" {
		if !input.ID(device) {
			return ward.Actor{}, fault.Invalid("INVALID_DEVICE_ID", "X-Device-ID must be letters, digits, '.', '_', ':' or '-', at most 100 characters.")
		}
		actor.DeviceID = device
	}
	return actor, nil
}

// rateKey limits each actor; in the open demo everyone is the same demo
// nurse, so each visitor (client address) gets their own allowance.
func (a *api) rateKey(r *http.Request, actor ward.Actor) string {
	if !a.config.OpenDemo {
		return actor.ID
	}
	client := r.RemoteAddr
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		// Behind the hosting platform's proxy: its first entry is the visitor.
		client, _, _ = strings.Cut(fwd, ",")
	} else if h, _, err := net.SplitHostPort(client); err == nil {
		client = h
	}
	return actor.ID + "|" + strings.TrimSpace(client)
}

func (a *api) clinician(r *http.Request) (ward.Actor, error) {
	if len(a.credentials) == 0 && a.config.OpenDemo {
		return ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}, nil
	}
	if len(a.credentials) == 0 {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && !strings.EqualFold(host, "localhost") && host != "::1" && host != "[::1]" {
			return ward.Actor{}, fault.New(403, "HOST_NOT_ALLOWED", "This demo accepts local hostnames only.")
		}
		return ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}, nil
	}
	match := bearer.FindStringSubmatch(r.Header.Get("Authorization"))
	if match != nil {
		hash := sha256.Sum256([]byte(match[1]))
		for i, compare := range a.credentials {
			if subtle.ConstantTimeCompare(hash[:], compare[:]) == 1 {
				return a.config.Access[i].Actor, nil
			}
		}
	}
	return ward.Actor{}, fault.New(401, "UNAUTHORIZED", "Supply a valid bearer token.")
}
