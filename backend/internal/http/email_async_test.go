package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

type hangingEmailSender struct {
	hang      bool
	failErr   error
	sentCount atomic.Int32
}

func (h *hangingEmailSender) SendTransactionalEmail(ctx context.Context, _ service.EmailDispatchMessage) error {
	if h.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	if h.failErr != nil {
		return h.failErr
	}
	h.sentCount.Add(1)
	return nil
}

func TestEmail_OffRequestPath_HangingSMTP_RetryAndConcurrencyDedupe(t *testing.T) {
	store := repository.NewMemoryStore()
	limits := service.TierLimitsConfig{VerifiedSingleTxLimitKobo: domain.NairaToKobo(5_000_000)}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, nil, limits, "development")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	sender := &hangingEmailSender{hang: true}
	apiSvc.SetManualKYCReview(true)
	apiSvc.SetEmailSender(sender, logger)

	authCfg, signToken, _ := newTestES256Fixture(t)
	cfg := config.Config{
		AppEnv:                 "development",
		SupabaseURL:            authCfg.SupabaseURL,
		PaymentProvider:        "monnify",
		MonnifyEnv:             "sandbox",
		RateLimitPerIPPerMin:   500,
		RateLimitPerUserPerMin: 500,
	}
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService:  apiSvc,
		PayCycleSvc: pcSvc,
		AuthConfig:  &authCfg,
	})

	userID := "00000000-0000-4000-8000-000000000888"
	tok := signToken(userID, "async-email@example.com", "user")

	// 1. Even with a hanging SMTP server, POST /api/v1/kyc/start returns immediately (< 500ms).
	body, _ := json.Marshal(map[string]any{
		"id_type":   "BVN",
		"id_number": "22222222222",
	})
	start := time.Now()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kyc/start", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("expected HTTP handler to return fast without blocking on SMTP, took %v", elapsed)
	}

	// 2. Failing sender retries up to max_attempts (5) and marks notification email_status=failed.
	ctx := context.Background()
	sender.hang = false
	sender.failErr = errors.New("smtp connection refused")
	for attempt := 1; attempt <= 5; attempt++ {
		_, failed := service.ProcessDueEmails(ctx, store, sender, logger, 10, time.Nanosecond)
		if attempt < 5 && failed != 0 {
			t.Fatalf("attempt %d: expected failed=0 before max_attempts, got %d", attempt, failed)
		}
		if attempt == 5 && failed != 1 {
			t.Fatalf("attempt 5: expected final failed=1, got %d", failed)
		}
		time.Sleep(2 * time.Millisecond)
	}

	var emailStatus string
	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		ns, err := tx.ListNotifications(ctx, userID, 20, 0)
		if err != nil {
			return err
		}
		for _, n := range ns {
			if n.Channel == "email" {
				emailStatus = n.EmailStatus
			}
		}
		return nil
	})
	if emailStatus != "failed" {
		t.Fatalf("expected notification email_status='failed' after max retries, got %q", emailStatus)
	}

	// 3. Concurrency dedupe: 8 concurrent DispatchEmail calls with same dedupe_key send exactly 1 email.
	sender.failErr = nil
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			service.DispatchEmail(ctx, store, sender, logger, userID, "concurrent-dedupe-key", "salary_received", "Salary", "Salary received", []string{"Line 1"}, false)
		}()
	}
	wg.Wait()
	sent, _ := service.ProcessDueEmails(ctx, store, sender, logger, 20, time.Millisecond)
	if sent != 1 || sender.sentCount.Load() != 1 {
		t.Fatalf("expected exactly 1 email sent under concurrent dedupe, got sent=%d total=%d", sent, sender.sentCount.Load())
	}
}
