package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

const version = "0.6.1"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run() error {
	host := envOr("PEHLI_HOST", "127.0.0.1")
	port := envOr("PEHLI_PORT", "8787")
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return errors.New("PEHLI_PORT must be an integer from 0 to 65535")
	}
	origin := os.Getenv("PEHLI_ORIGIN")
	access, err := credentials(os.Getenv)
	if err != nil {
		return err
	}
	loopback := strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1"
	if len(access) == 0 && (!loopback || origin != "") {
		return errors.New("configure a bearer token for browser-origin requests or non-loopback binding")
	}
	filename := envOr("PEHLI_DB", "data/ward.sqlite")
	if filename != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			return err
		}
	}
	store, err := sqlite.Open(filename)
	if err != nil {
		return err
	}
	defer store.Close()
	var key string
	if len(access) > 0 {
		key = os.Getenv("SARVAM_API_KEY")
	}
	app := service.New(store, sarvam.New(key), nil)
	handler := httpapi.NewHandler(app, httpapi.Config{
		Access: access,
		Origin: origin,
		Log:    func(err error) { log.Printf("backend error: %T", err) },
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 25 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 64 << 10}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	fmt.Printf("Pehli Saans Go API %s listening on %s (synthetic ward)\n", version, listener.Addr())
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		err := <-done
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func credentials(getenv func(string) string) ([]httpapi.Credential, error) {
	list := []httpapi.Credential{}
	seen := map[string]bool{}
	specs := []struct{ key, id, initials, role string }{
		{"PEHLI_API_TOKEN", "demo-nurse", "DN", "nurse"},
		{"PEHLI_REVIEWER_TOKEN", "demo-reviewer", "DR", "reviewer"},
		{"PEHLI_OBSERVER_TOKEN", "demo-observer", "DO", "observer"},
	}
	for _, spec := range specs {
		token := getenv(spec.key)
		if token == "" {
			continue
		}
		if len(token) < 24 || seen[token] || strings.ContainsAny(token, " \t\r\n") {
			return nil, errors.New("configure distinct bearer tokens of at least 24 characters with no whitespace")
		}
		list = append(list, httpapi.Credential{Token: token,
			Actor: ward.Actor{ID: spec.id, Initials: spec.initials, Role: spec.role}})
		seen[token] = true
	}
	return list, nil
}
