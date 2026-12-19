package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	httpapi "github.com/Sus-Nexus07/Paysplit/backend/internal/http"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/dojah"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/hepaid"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/monnify"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stdout, nil)).Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	logLevel := slog.LevelInfo
	if cfg.Debug && cfg.AppEnv != "production" {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	}))

	var store repository.PaySplitStore
	var pinger httpapi.DBPinger
	if cfg.DatabaseURL != "" {
		pool, err := repository.NewPostgresPool(context.Background(), cfg.DatabaseURL)
		if err != nil {
			logger.Error("failed to connect to PostgreSQL", "error", err)
			os.Exit(1)
		}
		defer pool.Close()

		pgStore := repository.NewPostgresStore(pool)
		store = pgStore
		pinger = pgStore
		logger.Info("connected to PostgreSQL database pool")
	} else {
		if cfg.AppEnv == "production" {
			logger.Error("DATABASE_URL is required in production")
			os.Exit(1)
		}
		logger.Warn("DATABASE_URL is not set; starting API with in-memory store (non-production)")
		store = repository.NewMemoryStore()
	}

	limits := service.TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.Kobo(cfg.VerifiedSingleTxLimitKobo),
		UnverifiedSingleTxLimitKobo: domain.Kobo(cfg.UnverifiedSingleTxLimitKobo),
	}
	payCycleSvc := service.NewPayCycleServiceWithLimits(store, limits)
	var accountLookup service.AccountLookupPort
	var orchestrator *service.PaymentOrchestrator
	var monnifyClient *monnify.Client

	switch cfg.PaymentProvider {
	case "monnify":
		if cfg.MonnifyBaseURL != "" && cfg.MonnifyAPIKey != "" && cfg.MonnifySecretKey != "" && cfg.MonnifyContractCode != "" {
			mc, err := monnify.NewClient(monnify.Config{
				BaseURL:       cfg.MonnifyBaseURL,
				APIKey:        cfg.MonnifyAPIKey,
				SecretKey:     cfg.MonnifySecretKey,
				ContractCode:  cfg.MonnifyContractCode,
				SourceAccount: cfg.MonnifySourceAccount,
				Env:           monnify.Env(cfg.MonnifyEnv),
			})
			if err != nil {
				logger.Error("failed to initialize Monnify client", "error", err)
				os.Exit(1)
			}
			monnifyClient = mc
			adapter := monnify.NewServiceAdapter(mc)
			accountLookup = adapter
			orchestrator = service.NewPaymentOrchestrator(service.PaymentOrchestratorDeps{
				Store:         store,
				PayCycleSvc:   payCycleSvc,
				Limits:        limits,
				ProviderName:  "monnify",
				Provisioner:   adapter,
				CreditPoller:  adapter,
				TransferExec:  adapter,
				AccountLookup: adapter,
				BankDir:       adapter,
				WebhookParser: monnify.ParseServiceWebhookEvent,
			})
			if cfg.MonnifyEnv == "sandbox" {
				logger.Info("monnify configured in sandbox mode: unsigned webhooks are verified via Monnify API before processing")
			}
		} else {
			logger.Warn("MONNIFY_* config is incomplete; provider-backed endpoints will return 503")
		}
	case "hepaid":
		if cfg.HePaidBaseURL != "" && cfg.HePaidSecretKey != "" {
			hpClient, err := hepaid.NewClient(hepaid.Config{
				BaseURL:       cfg.HePaidBaseURL,
				SecretKey:     cfg.HePaidSecretKey,
				WebhookSecret: cfg.HePaidWebhookSecret,
			})
			if err != nil {
				logger.Error("failed to initialize HePaid client", "error", err)
				os.Exit(1)
			}
			adapter := hepaid.NewServiceAdapter(hpClient)
			accountLookup = adapter
			orchestrator = service.NewPaymentOrchestrator(service.PaymentOrchestratorDeps{
				Store:         store,
				PayCycleSvc:   payCycleSvc,
				Limits:        limits,
				ProviderName:  "hepaid",
				Provisioner:   adapter,
				CreditPoller:  adapter,
				TransferExec:  adapter,
				AccountLookup: adapter,
				BankDir:       adapter,
				WebhookParser: hepaid.ParseServiceWebhookEvent,
			})
			if cfg.HePaidWebhookSecret == "" {
				logger.Warn("HEPAID_WEBHOOK_SECRET is not set; webhooks are disabled (404) and polling fallback is in use")
			}
		} else {
			logger.Warn("HEPAID_BASE_URL or HEPAID_SECRET_KEY is not set; provider-backed endpoints will return 503")
		}
	}

	apiSvc := service.NewAPIService(store, payCycleSvc, accountLookup, limits, cfg.AppEnv)

	if cfg.DojahBaseURL != "" && cfg.DojahAppID != "" && cfg.DojahPrivateKey != "" {
		djClient, err := dojah.NewClient(dojah.Config{
			BaseURL:    cfg.DojahBaseURL,
			AppID:      cfg.DojahAppID,
			PrivateKey: cfg.DojahPrivateKey,
		})
		if err != nil {
			logger.Error("failed to initialize Dojah client", "error", err)
			os.Exit(1)
		}
		djAdapter := dojah.NewAdapter(djClient)
		regionRouter := provider.NewCountryRegionRouter(
			map[string]provider.VerificationProvider{"NG": djAdapter},
			nil,
		)
		if _, err := regionRouter.SelectVerificationProvider("NG"); err == nil {
			apiSvc.SetKYCVerifier(djAdapter)
		}
	} else {
		logger.Warn("DOJAH_APP_ID or DOJAH_PRIVATE_KEY is not set; POST /api/v1/kyc/start will return 503")
	}

	router := httpapi.NewRouterWithDeps(cfg, logger, httpapi.RouterDeps{
		APIService:    apiSvc,
		PayCycleSvc:   payCycleSvc,
		Orchestrator:  orchestrator,
		MonnifyClient: monnifyClient,
		DBPinger:      pinger,
	})

	// Explicit http.Server timeouts and header limits to mitigate slowloris and unbounded header attacks.
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1 MiB
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting paysplit api server", "port", cfg.Port, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server exited with error", "error", err)
			os.Exit(1)
		}
	case sig := <-stop:
		logger.Info("shutting down server", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}
	}
}
