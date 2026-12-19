package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

type fakeEmailSender struct {
	mu      sync.Mutex
	sent    []service.EmailDispatchMessage
	failErr error
}

func (f *fakeEmailSender) SendTransactionalEmail(_ context.Context, msg service.EmailDispatchMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		return f.failErr
	}
	f.sent = append(f.sent, msg)
	return nil
}

func TestManualKYCFallback_Receipts_Statements_And_EmailDispatch(t *testing.T) {
	ctx := context.Background()
	store := repository.NewMemoryStore()
	limits := service.TierLimitsConfig{VerifiedSingleTxLimitKobo: domain.NairaToKobo(5_000_000)}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, nil, limits, "development")
	apiSvc.SetManualKYCReview(true)

	emailer := &fakeEmailSender{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	apiSvc.SetEmailSender(emailer, logger)

	authCfg, signToken, _ := newTestES256Fixture(t)
	cfg := config.Config{
		AppEnv: "development", SupabaseURL: authCfg.SupabaseURL, PaymentProvider: "monnify",
		MonnifyEnv: "sandbox", EnableSimulatedPayins: true, EnableManualKYCReview: true,
		RateLimitPerIPPerMin: 500, RateLimitPerUserPerMin: 500,
	}
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService: apiSvc, PayCycleSvc: pcSvc, AuthConfig: &authCfg,
	})

	adminID := "77777777-7777-4777-8777-777777777701"
	userID := "77777777-7777-4777-8777-777777777702"
	otherID := "77777777-7777-4777-8777-777777777703"
	adminTok := signToken(adminID, "admin@example.com", "admin")
	userTok := signToken(userID, "ada@example.com", "user")
	otherTok := signToken(otherID, "other@example.com", "user")

	store.SeedProfile(domain.Profile{ID: adminID, Email: "admin@example.com", Role: domain.RoleAdmin, Country: "NG", KYCStatus: domain.KYCApproved})
	store.SeedProfile(domain.Profile{ID: userID, Email: "ada@example.com", FullName: "Ada Obi", Role: domain.RoleUser, Country: "NG", KYCStatus: domain.KYCUnverified})
	store.SeedProfile(domain.Profile{ID: otherID, Email: "other@example.com", Role: domain.RoleUser, Country: "NG", KYCStatus: domain.KYCUnverified})

	// 1. Manual KYC fallback (Dojah unset + ENABLE_MANUAL_KYC_REVIEW=true) -> in_review / Pending review
	kycRec := doReq(router, http.MethodPost, "/api/v1/kyc/start", userTok, map[string]any{
		"id_type": "BVN", "id_number": "22222222222", "selfie": "/9j/4AAQ",
	}, nil)
	if kycRec.Code != http.StatusOK {
		t.Fatalf("manual KYC start failed: %d (%s)", kycRec.Code, kycRec.Body.String())
	}
	var kycOut struct {
		Data service.StartKYCOutput `json:"data"`
	}
	_ = json.Unmarshal(kycRec.Body.Bytes(), &kycOut)
	if kycOut.Data.Status != domain.KYCInReview || kycOut.Data.DisplayStatus != "Pending review" {
		t.Fatalf("expected in_review/Pending review, got %+v", kycOut.Data)
	}

	// Admin lists pending KYC & approves
	pendRec := doReq(router, http.MethodGet, "/api/v1/admin/kyc/pending", adminTok, nil, nil)
	if pendRec.Code != http.StatusOK {
		t.Fatalf("admin list pending KYC failed: %d", pendRec.Code)
	}
	appRec := doReq(router, http.MethodPost, "/api/v1/admin/kyc/"+kycOut.Data.VerificationID+"/approve", adminTok, nil, nil)
	if appRec.Code != http.StatusOK {
		t.Fatalf("admin approve KYC failed: %d (%s)", appRec.Code, appRec.Body.String())
	}

	// Provision salary account & create wallet with formula-injection-like name "=SUM(A1)"
	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		_, err := tx.UpsertCollectionAccount(ctx, domain.CollectionAccount{
			UserID: userID, Provider: "monnify", AccountNumber: "5029384756",
			BankName: "Wema bank", BankCode: "035", AccountName: "Ada Obi",
			ProviderReference: "ps-va-" + userID, Status: "active", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		})
		return err
	})
	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", userTok, map[string]any{
		"name": "=CMD()", "category": "Savings",
	}, nil)
	var wResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wResp)
	_ = doReq(router, http.MethodPost, "/api/v1/split-rules", userTok, map[string]any{
		"name": "=HYPERLINK()", "target_type": "savings", "wallet_id": wResp.Data.ID,
		"allocation_type": "percentage", "percentage_bps": 5000, "priority": 1, "activate": true,
	}, nil)

	// Simulate pay-in to generate transactions
	simRec := doReq(router, http.MethodPost, "/api/v1/admin/simulate-payin", adminTok, map[string]any{
		"user_id": userID, "amount_kobo": 100000,
	}, map[string]string{"Idempotency-Key": "sim-3d-1"})
	if simRec.Code != http.StatusOK {
		t.Fatalf("simulate-payin failed: %d (%s)", simRec.Code, simRec.Body.String())
	}

	// 2. Receipts: owner gets 200, other user gets 404
	txListRec := doReq(router, http.MethodGet, "/api/v1/transactions", userTok, nil, nil)
	var txList struct {
		Data struct {
			Transactions []domain.TransactionRecord `json:"transactions"`
		} `json:"data"`
	}
	_ = json.Unmarshal(txListRec.Body.Bytes(), &txList)
	if len(txList.Data.Transactions) == 0 {
		t.Fatal("expected transactions")
	}
	txID := txList.Data.Transactions[0].ID

	recOK := doReq(router, http.MethodGet, "/api/v1/transactions/"+txID+"/receipt", userTok, nil, nil)
	if recOK.Code != http.StatusOK {
		t.Fatalf("receipt failed: %d (%s)", recOK.Code, recOK.Body.String())
	}
	recOther := doReq(router, http.MethodGet, "/api/v1/transactions/"+txID+"/receipt", otherTok, nil, nil)
	if recOther.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-user receipt, got %d", recOther.Code)
	}

	// 3. Statements CSV: format=pdf rejected, format=csv reconciles totals & escapes '='
	pdfRec := doReq(router, http.MethodGet, "/api/v1/statements?format=pdf", userTok, nil, nil)
	if pdfRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for format=pdf, got %d", pdfRec.Code)
	}
	csvRec := doReq(router, http.MethodGet, "/api/v1/statements?format=csv", userTok, nil, nil)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("statements csv failed: %d", csvRec.Code)
	}
	rows, err := csv.NewReader(strings.NewReader(csvRec.Body.String())).ReadAll()
	if err != nil || len(rows) < 3 {
		t.Fatalf("invalid csv output: rows=%d err=%v", len(rows), err)
	}
	var sumKobo int64
	for _, r := range rows[1 : len(rows)-1] {
		k, _ := strconv.ParseInt(r[7], 10, 64)
		sumKobo += k
		if strings.HasPrefix(r[4], "=") {
			t.Fatalf("CSV formula injection not sanitized in description: %q", r[4])
		}
	}
	totalsRow := rows[len(rows)-1]
	if totalsRow[0] != "TOTALS" || totalsRow[7] != strconv.FormatInt(sumKobo, 10) {
		t.Fatalf("CSV totals row mismatch: got %v, summed=%d", totalsRow, sumKobo)
	}

	// 4. Email dedupe & async worker delivery
	service.DispatchEmail(ctx, store, emailer, logger, userID, "dedupe-k1", "salary_received", "Sub", "Head", []string{"<b>hi</b>"}, false)
	service.DispatchEmail(ctx, store, emailer, logger, userID, "dedupe-k1", "salary_received", "Sub", "Head", []string{"<b>hi</b>"}, false)
	service.ProcessDueEmails(ctx, store, emailer, logger, 20, time.Millisecond)
	emailer.mu.Lock()
	sentCount := len(emailer.sent)
	emailer.mu.Unlock()
	if sentCount != 3 { // 2 KYC emails (in_review + approved) + 1 deduped salary email
		t.Fatalf("expected 3 emails (with dedupe), got %d", sentCount)
	}
	// Failure must not panic or error
	emailer.mu.Lock()
	emailer.failErr = errors.New("smtp down")
	emailer.mu.Unlock()
	service.DispatchEmail(ctx, store, emailer, logger, userID, "dedupe-k2", "failed_transfer_alert", "Fail", "Fail", []string{"reason"}, true)
	service.ProcessDueEmails(ctx, store, emailer, logger, 20, time.Millisecond)

	// 5. GET /api/v1/status exposes mode object
	statusReq := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	statusRec := httptest.NewRecorder()
	router.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/status, got %d", statusRec.Code)
	}
	var statusEnv struct {
		Data struct {
			Mode struct {
				PaymentEnv      string `json:"payment_env"`
				ManualKYCReview bool   `json:"manual_kyc_review"`
				SimulatedPayins bool   `json:"simulated_payins"`
			} `json:"mode"`
		} `json:"data"`
	}
	if err := json.Unmarshal(statusRec.Body.Bytes(), &statusEnv); err != nil {
		t.Fatalf("decode /api/v1/status: %v", err)
	}
	if statusEnv.Data.Mode.PaymentEnv != "sandbox" || !statusEnv.Data.Mode.ManualKYCReview {
		t.Fatalf("unexpected /api/v1/status mode: %+v", statusEnv.Data.Mode)
	}
}
