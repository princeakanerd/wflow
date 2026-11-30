// Command pehli-saans serves the synthetic labour-ward API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"pehli-saans/backend/internal/abdm"
	"pehli-saans/backend/internal/config"
	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/messaging"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/lang"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/telemetry"
	"pehli-saans/backend/internal/translate"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "2.7.0"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--healthcheck" {
		// Container images have no shell or curl; the binary probes itself.
		if err := healthcheck(os.Getenv); err != nil {
			fmt.Fprintln(os.Stderr, "unhealthy:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pehli-saans:", err)
		os.Exit(1)
	}
}

// followUpConfig builds the follow-up messaging channel from configuration.
func followUpConfig(c config.FollowUp) service.FollowUpConfig {
	out := service.FollowUpConfig{Channel: messaging.Simulator{}, Facility: c.Facility, EmergencyNumber: c.EmergencyNumber}
	if c.Channel == "whatsapp" {
		w := c.WhatsApp
		out.Channel = &messaging.WhatsApp{API: w.API, PhoneNumberID: w.PhoneNumberID, Token: w.Token, Template: w.Template,
			ASHAUrgentTemplate: w.ASHAUrgentTemplate, ASHARoutineTemplate: w.ASHARoutineTemplate}
		out.WebhookSecret, out.VerifyToken = w.AppSecret, w.VerifyToken
	}
	if c.Channel == "twilio-whatsapp" {
		t := c.Twilio
		out.Channel = &messaging.TwilioWhatsApp{API: t.API, AccountSID: t.AccountSID, AuthToken: t.AuthToken,
			From: c.WhatsAppFrom, PublicURL: t.PublicURL}
		out.TwilioToken, out.TwilioPublicURL = t.AuthToken, t.PublicURL
	}
	switch c.Calls {
	case "simulator":
		out.Voice = messaging.VoiceSimulator{}
	case "twilio":
		t := c.Twilio
		out.Voice = &messaging.Twilio{API: t.API, AccountSID: t.AccountSID, AuthToken: t.AuthToken, From: t.From, PublicURL: t.PublicURL}
	}
	return out
}

// healthcheck asks the local server's /health endpoint.
func healthcheck(getenv func(string) string) error {
	port := getenv("PEHLI_PORT")
	if port == "" {
		port = "8787"
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + "/health")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	if cfg.DB != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(cfg.DB), 0o700); err != nil {
			return err
		}
	}
	store, err := sqlite.Open(cfg.DB)
	if err != nil {
		return err
	}
	defer store.Close()
	metrics := telemetry.New()
	app := service.New(store, buildVoice(cfg.Voice, metrics, defaultLookPath), nil).WithMetrics(metrics).
		WithReceiptRetention(cfg.ReceiptRetention)
	if cfg.Voice.TranslateURL != "" {
		app = app.WithTranslator(translate.NewHTTP(cfg.Voice.TranslateURL, cfg.Voice.Timeout))
	}
	app = app.WithFollowUps(followUpConfig(cfg.FollowUp)).WithFacilityRegistryID(cfg.HFRID).WithWisprURL(cfg.WisprURL).WithLLMReasoning(cfg.LLMReasoning)
	if app, err = app.WithSettings(cfg.SettingsFile, service.Settings{WisprKey: cfg.WisprKey,
		LLMURL: cfg.LLMURL, LLMKey: cfg.LLMKey, LLMModel: cfg.LLMModel}); err != nil {
		return err
	}
	if a := cfg.ABDM; a.ClientID != "" {
		app = app.WithABDM(&abdm.Gateway{Base: a.Gateway, ClientID: a.ClientID, ClientSecret: a.ClientSecret,
			CMID: a.CMID, HIPID: cfg.HFRID, JWKSURL: a.JWKSURL})
	}
	access := make([]httpapi.Credential, len(cfg.Credentials))
	for i, c := range cfg.Credentials {
		access[i] = httpapi.Credential{Token: c.Token, Actor: c.Actor}
	}
	handler := httpapi.NewHandler(app, httpapi.Config{Access: access, Origin: cfg.Origin, Version: version,
		Logger: logger, Metrics: metrics, RateLimitPerMinute: cfg.RateLimitPerMinute, WebDir: cfg.WebDir, OpenDemo: cfg.OpenDemo})
	if cfg.OpenDemo {
		logger.Warn("open demo: no sign-in, every visitor is the demo nurse; synthetic data only")
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 64 << 10,
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelWarn)}
	listener, err := net.Listen("tcp", net.JoinHostPort(cfg.Host, cfg.Port))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The language front-ends build on first use; build them now, off the
	// request path, so a nurse's first command in a language is not slow.
	go lang.Warm()
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		app.RunSweeper(ctx, cfg.SweepInterval, func(err error) {
			logger.Error("background sweep failed", "type", fmt.Sprintf("%T", err))
		})
	}()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	logger.Info("listening", "version", version, "address", listener.Addr().String(), "synthetic", true,
		"web", cfg.WebDir != "", "followUpChannel", cfg.FollowUp.Channel)
	var serveErr error
	select {
	case serveErr = <-done:
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			serveErr = err
		} else if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			serveErr = err
		}
	}
	stop()
	workers.Wait()
	return serveErr
}
