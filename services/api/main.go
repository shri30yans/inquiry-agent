// Command api serves the web application, tenant API and provider webhooks.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/app"
	"github.com/zyphrlabs/inquiry-agent/internal/channelsync"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/httpapi"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/email/imapsmtp"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging/whatsappcloud"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/transactionalemail"
	"github.com/zyphrlabs/inquiry-agent/internal/web"
	whatsappwebhook "github.com/zyphrlabs/inquiry-agent/internal/webhooks/whatsapp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "api: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := observability.NewLogger(observability.Options{Level: cfg.LogLevel, JSON: cfg.Mode != config.ModeDevelopment})
	database, err := db.Open(ctx, cfg.DB, "inquiry-agent-api")
	if err != nil {
		return err
	}
	defer database.Close()

	mux := http.NewServeMux()
	dependencies, err := app.NewAPI(cfg, app.Dependencies{Database: database, Logger: logger})
	if err != nil {
		return fmt.Errorf("wire application API: %w", err)
	}
	application, err := httpapi.New(dependencies)
	if err != nil {
		return fmt.Errorf("initialize HTTP transport: %w", err)
	}
	mux.Handle("/api/", application.Handler())
	mux.Handle("/public/", application.Handler())
	dist := os.DirFS(cfg.Web.DistDir)
	if err := web.CheckBuild(dist); err != nil {
		if cfg.Mode != config.ModeDevelopment {
			return err
		}
		logger.Warn("frontend build missing; use the Vite dev server or run make web-build", "dir", cfg.Web.DistDir)
	}
	mux.Handle("/", web.Handler(dist))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		var schemaReady bool
		err := database.Pool().QueryRow(pingCtx, `
			SELECT to_regclass('public.channel_accounts') IS NOT NULL
			   AND to_regclass('public.provider_events') IS NOT NULL
			   AND to_regclass('public.conversations') IS NOT NULL
			   AND to_regclass('public.messages') IS NOT NULL
			   AND to_regclass('public.agents') IS NOT NULL
			   AND to_regclass('public.handling_policies') IS NOT NULL
			   AND to_regclass('public.channel_policy_assignments') IS NOT NULL
			   AND to_regclass('public.website_sessions') IS NOT NULL
			   AND to_regclass('public.website_message_requests') IS NOT NULL
			   AND to_regclass('public.user_accounts') IS NOT NULL
			   AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='drafts' AND column_name='source_message_id')`).Scan(&schemaReady)
		if err != nil || !schemaReady {
			http.Error(w, "database schema unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	if cfg.WhatsApp.AppSecret != "" {
		provider, err := messaging.ForProviderWithDeps(messaging.ProviderWhatsAppCloud, messaging.Deps{
			Clock: clock.Real{}, Log: logger,
		})
		if err != nil {
			return fmt.Errorf("wire WhatsApp provider: %w", err)
		}
		verifier, ok := provider.(messaging.WebhookVerifier)
		if !ok {
			return errors.New("wire WhatsApp provider: adapter does not support webhooks")
		}
		ingest := conversations.NewIngest(nil, 0, logger)
		statusService, err := delivery.NewWhatsAppStatusService(database, clock.Real{})
		if err != nil {
			return fmt.Errorf("wire WhatsApp delivery status: %w", err)
		}
		ingestor, err := channelsync.NewWhatsAppIngestor(database, clock.Real{}, ingest, statusService)
		if err != nil {
			return err
		}
		handler, err := whatsappwebhook.NewHandler(verifier, ingestor, cfg.WhatsApp.AppSecret, cfg.WhatsApp.VerifyToken)
		if err != nil {
			return err
		}
		mux.Handle("/webhooks/whatsapp", handler)
		logger.Info("WhatsApp webhook enabled")
	} else {
		mux.HandleFunc("/webhooks/whatsapp", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "WhatsApp webhook is not configured", http.StatusNotFound)
		})
	}
	if cfg.TransactionalEmail.SESTopicARN != "" {
		handler, err := transactionalemail.NewSNSWebhook(database, cfg.TransactionalEmail.SESRegion, cfg.TransactionalEmail.SESTopicARN)
		if err != nil {
			return fmt.Errorf("wire transactional email webhook: %w", err)
		}
		mux.Handle("POST /webhooks/email/ses", handler)
	}

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           securityHeaders(mux, cfg.Auth.SupabaseURL),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() {
		logger.Info("API listening", "address", cfg.HTTPAddr)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown HTTP: %w", err)
		}
		return nil
	}
}

func securityHeaders(next http.Handler, supabaseURL string) http.Handler {
	connectSource := "'self'"
	if parsed, err := url.Parse(supabaseURL); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
		connectSource += " " + parsed.Scheme + "://" + parsed.Host
	}
	policy := "default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src " + connectSource
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}
