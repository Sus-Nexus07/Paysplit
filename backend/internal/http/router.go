package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/monnify"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

// DBPinger checks database connectivity for readiness probes.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// RouterDeps holds optional dependencies for constructing the HTTP router.
type RouterDeps struct {
	APIService    *service.APIService
	PayCycleSvc   *service.PayCycleService
	Orchestrator  *service.PaymentOrchestrator
	MonnifyClient *monnify.Client
	DBPinger      DBPinger
	AuthConfig    *AuthConfig
}

func NewRouter(cfg config.Config, logger *slog.Logger, payCycleSvc *service.PayCycleService) http.Handler {
	return NewRouterWithDeps(cfg, logger, RouterDeps{
		PayCycleSvc: payCycleSvc,
	})
}

func NewRouterWithDeps(cfg config.Config, logger *slog.Logger, deps RouterDeps) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]any{
			"status":    "ok",
			"service":   "paysplit-api",
			"env":       cfg.AppEnv,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if deps.DBPinger != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := deps.DBPinger.Ping(ctx); err != nil {
				WriteError(w, http.StatusServiceUnavailable, "NOT_READY", "Database readiness check failed")
				return
			}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"status": "ready"})
	})

	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]any{
			"api_version": "v1",
			"currency":    "NGN",
			"unit":        "kobo",
			"mode": map[string]any{
				"payment_env":                        cfg.PaymentEnv(),
				"manual_kyc_review":                  cfg.EnableManualKYCReview,
				"simulated_payins":                   cfg.EnableSimulatedPayins,
				"allow_unverified_beneficiary_names": cfg.AllowUnverifiedBeneficiaryNames,
			},
		})
	})

	authCfg := AuthConfig{
		SupabaseURL: cfg.SupabaseURL,
	}
	if deps.AuthConfig != nil {
		authCfg = *deps.AuthConfig
	}
	authMW := RequireAuth(authCfg, logger)
	ipLimiter := NewRateLimiter(cfg.RateLimitPerIPPerMin, time.Minute)
	userLimiter := NewRateLimiter(cfg.RateLimitPerUserPerMin, time.Minute)

	if deps.APIService != nil {
		h := &apiHandlers{
			svc:                    deps.APIService,
			orchestrator:           deps.Orchestrator,
			monnifyClient:          deps.MonnifyClient,
			monnifySecretKey:       cfg.MonnifySecretKey,
			monnifyEnv:             cfg.MonnifyEnv,
			monnifyAllowedIPs:      cfg.MonnifyWebhookAllowIP,
			enableSimulatedPayins:  cfg.EnableSimulatedPayins,
			appEnv:                 cfg.AppEnv,
			trustedProxyCount:      cfg.TrustedProxyCount,
			webhookSecret:          cfg.HePaidWebhookSecret,
			sweepSecret:            cfg.SweepSecret,
			pollingIntervalSeconds: cfg.PollingIntervalSeconds,
			logger:                 logger,
		}
		protect := func(handler http.HandlerFunc) http.Handler {
			return authMW(h.ensureProfile(handler))
		}
		protectSensitive := func(handler http.HandlerFunc) http.Handler {
			return authMW(userLimiter.MiddlewareByUser()(h.ensureProfile(handler)))
		}
		protectAdmin := func(handler http.HandlerFunc) http.Handler {
			return authMW(RequireAdmin(deps.APIService.GetUserRole, logger)(handler))
		}

		// Customer routes
		mux.Handle("GET /api/v1/me", protect(h.getMe))
		mux.Handle("PATCH /api/v1/me/profile", protect(h.patchMyProfile))
		mux.Handle("GET /api/v1/me/salary-account", protect(h.getMySalaryAccount))
		mux.Handle("GET /api/v1/me/export", protect(h.exportMyData))
		mux.Handle("POST /api/v1/salary-account/provision", protectSensitive(h.provisionSalaryAccount))
		mux.Handle("GET /api/v1/banks", protect(h.listBanks))
		mux.Handle("GET /api/v1/dashboard", protect(h.getDashboard))

		mux.Handle("POST /api/v1/wallets", protect(h.createWallet))
		mux.Handle("GET /api/v1/wallets", protect(h.listWallets))
		mux.Handle("GET /api/v1/wallets/{id}", protect(h.getWallet))
		mux.Handle("PATCH /api/v1/wallets/{id}", protect(h.updateWallet))
		mux.Handle("DELETE /api/v1/wallets/{id}", protect(h.deleteWallet))
		mux.Handle("POST /api/v1/wallets/{id}/move-to-main", protectSensitive(h.moveWalletToMain))

		mux.Handle("POST /api/v1/beneficiaries/lookup", protectSensitive(h.lookupBeneficiary))
		mux.Handle("POST /api/v1/beneficiaries", protect(h.createBeneficiary))
		mux.Handle("GET /api/v1/beneficiaries", protect(h.listBeneficiaries))
		mux.Handle("GET /api/v1/beneficiaries/{id}", protect(h.getBeneficiary))
		mux.Handle("PATCH /api/v1/beneficiaries/{id}", protect(h.updateBeneficiary))
		mux.Handle("DELETE /api/v1/beneficiaries/{id}", protect(h.deleteBeneficiary))

		mux.Handle("POST /api/v1/split-rules", protect(h.createSplitRule))
		mux.Handle("GET /api/v1/split-rules", protect(h.listSplitRules))
		mux.Handle("GET /api/v1/split-rules/{id}", protect(h.getSplitRule))
		mux.Handle("PATCH /api/v1/split-rules/{id}", protect(h.updateSplitRule))
		mux.Handle("POST /api/v1/split-rules/{id}/activate", protectSensitive(h.activateSplitRule))
		mux.Handle("POST /api/v1/split-rules/{id}/pause", protect(h.pauseSplitRule))
		mux.Handle("POST /api/v1/split-rules/{id}/resume", protectSensitive(h.activateSplitRule))
		mux.Handle("DELETE /api/v1/split-rules/{id}", protect(h.deleteSplitRule))

		mux.Handle("GET /api/v1/splits/executions", protect(h.listExecutions))
		mux.Handle("GET /api/v1/splits/executions/{id}", protect(h.getExecutionDetail))
		mux.Handle("POST /api/v1/splits/run-now/preview", protect(h.previewRunNow))
		mux.Handle("POST /api/v1/splits/run-now", protectSensitive(h.executeRunNow))

		mux.Handle("GET /api/v1/transactions", protect(h.listTransactions))
		mux.Handle("GET /api/v1/transactions/{id}", protect(h.getTransactionDetail))
		mux.Handle("GET /api/v1/transactions/{id}/receipt", protect(h.getTransactionReceipt))
		mux.Handle("GET /api/v1/statements", protect(h.getStatementsCSV))

		mux.Handle("GET /api/v1/notifications", protect(h.listNotifications))
		mux.Handle("POST /api/v1/notifications/{id}/read", protect(h.markNotificationRead))
		mux.Handle("GET /api/v1/notifications/preferences", protect(h.getNotificationPreferences))
		mux.Handle("PUT /api/v1/notifications/preferences", protect(h.updateNotificationPreferences))

		mux.Handle("POST /api/v1/kyc/start", protectSensitive(h.startKYC))

		// Admin routes (role verified from DB profiles table, never JWT claims)
		mux.Handle("GET /api/v1/admin/users", protectAdmin(h.adminListUsers))
		mux.Handle("GET /api/v1/admin/users/{id}", protectAdmin(h.adminGetUserDetail))
		mux.Handle("GET /api/v1/admin/salary-transactions", protectAdmin(h.adminListSalaryTransactions))
		mux.Handle("GET /api/v1/admin/reconciliation", protectAdmin(h.adminReconcileLedger))
		mux.Handle("GET /api/v1/admin/simulate-payin", protectAdmin(h.adminListSimulatedPayIns))
		mux.Handle("POST /api/v1/admin/simulate-payin", protectAdmin(h.adminSimulatePayIn))
		mux.Handle("GET /api/v1/admin/kyc/pending", protectAdmin(h.adminListPendingKYC))
		mux.Handle("POST /api/v1/admin/kyc/{id}/approve", protectAdmin(h.adminApproveKYC))
		mux.Handle("POST /api/v1/admin/kyc/{id}/reject", protectAdmin(h.adminRejectKYC))

		// Development-only pay-in stub (returns 404 in any non-development environment)
		if cfg.AppEnv == "development" {
			mux.Handle("POST /dev/simulate-payin", protectSensitive(h.devSimulatePayIn))
		}

		// Public provider webhooks
		mux.HandleFunc("POST /webhooks/hepaid", h.handleHePaidWebhook)
		mux.HandleFunc("POST /webhooks/monnify", h.handleMonnifyWebhook)

		// Internal sweeper job endpoint (protected by X-Sweep-Secret; returns 404 when unset)
		mux.HandleFunc("POST /internal/jobs/sweep", h.handleSweepJob)
	}

	// Wrap mux so unknown routes return clean JSON 404 instead of Go's default plain-text response.
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		if pattern == "" {
			WriteError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
			return
		}
		mux.ServeHTTP(w, r)
	})

	origins := cfg.AllowedOrigins
	if len(origins) == 0 && cfg.FrontendOrigin != "" {
		origins = []string{cfg.FrontendOrigin}
	}

	proxyHops := cfg.TrustedProxyCount
	if proxyHops == 0 && cfg.TrustedProxy {
		proxyHops = 1
	}
	var handler http.Handler = root
	handler = ipLimiter.MiddlewareByIP(proxyHops)(handler)
	handler = RequestLogger(logger)(handler)
	handler = CORS(origins)(handler)
	handler = SecurityHeaders(cfg)(handler)
	handler = Recoverer(logger)(handler)
	return handler
}
