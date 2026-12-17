package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/hepaid"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}
	if cfg.DatabaseURL == "" {
		logger.Error("DATABASE_URL is required for sweep job")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := repository.NewPostgresPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := repository.NewPostgresStore(pool)
	limits := service.TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.Kobo(cfg.VerifiedSingleTxLimitKobo),
		UnverifiedSingleTxLimitKobo: domain.Kobo(cfg.UnverifiedSingleTxLimitKobo),
	}
	payCycleSvc := service.NewPayCycleServiceWithLimits(store, limits)

	var adapter *hepaid.ServiceAdapter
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
		adapter = hepaid.NewServiceAdapter(hpClient)
	}

	deps := service.PaymentOrchestratorDeps{
		Store:         store,
		PayCycleSvc:   payCycleSvc,
		Limits:        limits,
		ProviderName:  "hepaid",
		WebhookParser: hepaid.ParseServiceWebhookEvent,
	}
	if adapter != nil {
		deps.Provisioner = adapter
		deps.CreditPoller = adapter
		deps.TransferExec = adapter
		deps.AccountLookup = adapter
		deps.BankDir = adapter
	}

	orchestrator := service.NewPaymentOrchestrator(deps)
	res, err := orchestrator.RunSweep(ctx)
	if err != nil {
		logger.Error("sweep job failed", "error", err)
		os.Exit(1)
	}

	logger.Info("sweep job completed",
		"events_processed", res.EventsProcessed,
		"transfers_submitted", res.TransfersSubmitted,
		"transfers_polled", res.TransfersPolled,
		"credits_polled", res.CreditsPolled,
		"reconciliation_mismatches", res.Reconciliation.MismatchCount,
	)
}
