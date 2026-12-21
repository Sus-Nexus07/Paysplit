package httpapi

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/hepaid"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/monnify"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

type apiHandlers struct {
	svc                    *service.APIService
	orchestrator           *service.PaymentOrchestrator
	monnifyClient          *monnify.Client
	monnifySecretKey       string
	monnifyEnv             string
	monnifyAllowedIPs      []string
	enableSimulatedPayins  bool
	appEnv                 string
	trustedProxyCount      int
	webhookSecret          string
	sweepSecret            string
	pollingIntervalSeconds int
	logger                 *slog.Logger
}

// ensureProfile ensures the authenticated JWT subject has a profile row (get-or-create).
func (h *apiHandlers) ensureProfile(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := UserFromContext(r.Context())
		if !ok || u.UserID == "" {
			WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}
		if _, _, err := h.svc.GetOrCreateMe(r.Context(), u.UserID, u.Email); err != nil {
			WriteDomainErrorCtx(r.Context(), w, h.logger, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *apiHandlers) getMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	profile, collAcct, err := h.svc.GetOrCreateMe(r.Context(), u.UserID, u.Email)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	latestKYC, _ := h.svc.GetLatestKYCVerification(r.Context(), u.UserID)
	WriteJSON(w, http.StatusOK, map[string]any{
		"profile":        profileDTO(profile),
		"salary_account": collAcct,
		"latest_kyc":     latestKYC,
	})
}

func (h *apiHandlers) patchMyProfile(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		Country           string `json:"country"`
		Phone             string `json:"phone"`
		ExpectedSalaryDay *int   `json:"expected_salary_day"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	profile, err := h.svc.UpdateMyProfile(r.Context(), u.UserID, req.Country, req.Phone, req.ExpectedSalaryDay)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, profileDTO(profile))
}

func (h *apiHandlers) exportMyData(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	profile, collAcct, err := h.svc.GetOrCreateMe(r.Context(), u.UserID, u.Email)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	wallets, err := h.svc.ListWallets(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	bs, err := h.svc.ListBeneficiaries(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	benDTOs := make([]map[string]any, 0, len(bs))
	for _, b := range bs {
		benDTOs = append(benDTOs, beneficiaryDTO(b))
	}
	rules, err := h.svc.ListSplitRules(r.Context(), u.UserID, "")
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	executions, err := h.svc.ListExecutions(r.Context(), u.UserID, 500, 0)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	txs, _, err := h.svc.ListTransactions(r.Context(), u.UserID, repository.TransactionFilter{Limit: 1000, Offset: 0})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="paysplit-user-export.json"`)
	WriteJSON(w, http.StatusOK, map[string]any{
		"exported_at":    time.Now().UTC().Format(time.RFC3339),
		"profile":        profileDTO(profile),
		"salary_account": collAcct,
		"wallets":        wallets,
		"beneficiaries":  benDTOs,
		"split_rules":    rules,
		"executions":     executions,
		"transactions":   txs,
	})
}

func (h *apiHandlers) getDashboard(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	data, err := h.svc.GetDashboard(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"profile":                   profileDTO(data.Profile),
		"salary_account":            data.SalaryAccount,
		"main_balance_kobo":         data.MainBalanceKobo,
		"main_reserved_kobo":        data.MainReservedKobo,
		"period_label":              data.PeriodLabel,
		"salary_received_kobo":      data.SalaryReceivedKobo,
		"simulated_salary_kobo":     data.SimulatedSalaryKobo,
		"salary_source_label":       data.SalarySourceLabel,
		"total_allocated_kobo":      data.TotalAllocatedKobo,
		"total_wallet_balance_kobo": data.TotalWalletBalanceKobo,
		"remaining_salary_kobo":     data.RemainingSalaryKobo,
		"unallocated_salary_kobo":   data.UnallocatedSalaryKobo,
		"next_expected_salary_date": data.NextExpectedSalaryDate,
		"next_expected_split_date":  data.NextExpectedSplitDate,
		"wallets":                   data.Wallets,
		"recent_splits":             data.RecentSplits,
		"recent_transactions":       data.RecentTransactions,
		"setup_prompts":             data.SetupPrompts,
	})
}

func (h *apiHandlers) createWallet(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		Name             string       `json:"name"`
		Category         string       `json:"category"`
		TargetAmountKobo *domain.Kobo `json:"target_amount_kobo"`
		Description      string       `json:"description"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	wallet, err := h.svc.CreateWallet(r.Context(), u.UserID, req.Name, req.Category, req.Description, req.TargetAmountKobo)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusCreated, wallet)
}

func (h *apiHandlers) listWallets(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	wallets, err := h.svc.ListWallets(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"wallets": wallets})
}

func (h *apiHandlers) getWallet(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	walletID := r.PathValue("id")
	wallet, rule, err := h.svc.GetWallet(r.Context(), u.UserID, walletID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"wallet":      wallet,
		"linked_rule": rule,
		"split_rule":  rule,
	})
}

func (h *apiHandlers) updateWallet(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	walletID := r.PathValue("id")
	var req struct {
		Name             string       `json:"name"`
		Category         string       `json:"category"`
		TargetAmountKobo *domain.Kobo `json:"target_amount_kobo"`
		Description      string       `json:"description"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	wallet, err := h.svc.UpdateWallet(r.Context(), u.UserID, walletID, req.Name, req.Category, req.Description, req.TargetAmountKobo)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, wallet)
}

func (h *apiHandlers) deleteWallet(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	walletID := r.PathValue("id")
	if err := h.svc.DeleteWallet(r.Context(), u.UserID, walletID); err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *apiHandlers) moveWalletToMain(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	walletID := r.PathValue("id")
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	rawBody, reqHash, err := readBodyAndHash(w, r)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	var req struct {
		AmountKobo domain.Kobo `json:"amount_kobo"`
	}
	if err := decodeJSONBytes(rawBody, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}

	endpoint := "POST:/api/v1/wallets/" + walletID + "/move-to-main"
	statusCode, respBody, replayed, err := h.svc.RunIdempotent(r.Context(), u.UserID, endpoint, idemKey, reqHash, func(tx repository.TxStore) (int, []byte, error) {
		ltx, err := h.svc.MoveWalletToMainTx(r.Context(), tx, u.UserID, walletID, req.AmountKobo, idemKey)
		if err != nil {
			return 0, nil, err
		}
		b, err := marshalSuccessResponse(map[string]any{
			"transaction_id": ltx.ID,
			"reference":      ltx.Reference,
			"description":    ltx.Description,
		})
		return http.StatusOK, b, err
	})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	if replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	writeRawJSON(w, statusCode, respBody)
}

func (h *apiHandlers) lookupBeneficiary(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		BankCode      string `json:"bank_code"`
		AccountNumber string `json:"account_number"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	acctName, err := h.svc.LookupBeneficiaryAccount(r.Context(), u.UserID, req.BankCode, req.AccountNumber)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"account_name": acctName})
}

func (h *apiHandlers) createBeneficiary(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		Name          string `json:"name"`
		Category      string `json:"category"`
		BankName      string `json:"bank_name"`
		BankCode      string `json:"bank_code"`
		AccountNumber string `json:"account_number"`
		AccountName   string `json:"account_name"`
		NameVerified  *bool  `json:"name_verified"`
		Narration     string `json:"narration"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	nameVerified := true
	if req.NameVerified != nil {
		nameVerified = *req.NameVerified
	}
	b, err := h.svc.CreateBeneficiary(r.Context(), u.UserID, domain.Beneficiary{
		Name:          req.Name,
		Category:      req.Category,
		BankName:      req.BankName,
		BankCode:      req.BankCode,
		AccountNumber: req.AccountNumber,
		AccountName:   req.AccountName,
		NameVerified:  nameVerified,
		Narration:     req.Narration,
	})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusCreated, beneficiaryDTO(b))
}

func (h *apiHandlers) listBeneficiaries(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	bs, err := h.svc.ListBeneficiaries(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	dtos := make([]map[string]any, 0, len(bs))
	for _, b := range bs {
		dtos = append(dtos, beneficiaryDTO(b))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"beneficiaries": dtos})
}

func (h *apiHandlers) getBeneficiary(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	b, rule, err := h.svc.GetBeneficiary(r.Context(), u.UserID, r.PathValue("id"))
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"beneficiary": beneficiaryDTO(b),
		"linked_rule": rule,
		"split_rule":  rule,
	})
}

func (h *apiHandlers) updateBeneficiary(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		Name          string `json:"name"`
		Category      string `json:"category"`
		BankName      string `json:"bank_name"`
		BankCode      string `json:"bank_code"`
		AccountNumber string `json:"account_number"`
		AccountName   string `json:"account_name"`
		NameVerified  *bool  `json:"name_verified"`
		Narration     string `json:"narration"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	b, err := h.svc.UpdateBeneficiary(r.Context(), u.UserID, domain.Beneficiary{
		ID:            r.PathValue("id"),
		Name:          req.Name,
		Category:      req.Category,
		BankName:      req.BankName,
		BankCode:      req.BankCode,
		AccountNumber: req.AccountNumber,
		AccountName:   req.AccountName,
		Narration:     req.Narration,
	}, req.NameVerified)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, beneficiaryDTO(b))
}

func (h *apiHandlers) deleteBeneficiary(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	if err := h.svc.DeleteBeneficiary(r.Context(), u.UserID, r.PathValue("id")); err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *apiHandlers) createSplitRule(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		Name            string                `json:"name"`
		TargetType      domain.TargetType     `json:"target_type"`
		WalletID        string                `json:"wallet_id"`
		BeneficiaryID   string                `json:"beneficiary_id"`
		AllocationType  domain.AllocationType `json:"allocation_type"`
		FixedAmountKobo domain.Kobo           `json:"fixed_amount_kobo"`
		PercentageBps   domain.BasisPoints    `json:"percentage_bps"`
		Priority        int                   `json:"priority"`
		Activate        bool                  `json:"activate"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	rule, err := h.svc.CreateSplitRule(r.Context(), u.UserID, domain.SplitRule{
		Name:            req.Name,
		TargetType:      req.TargetType,
		WalletID:        req.WalletID,
		BeneficiaryID:   req.BeneficiaryID,
		AllocationType:  req.AllocationType,
		FixedAmountKobo: req.FixedAmountKobo,
		PercentageBps:   req.PercentageBps,
		Priority:        req.Priority,
	}, req.Activate)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusCreated, rule)
}

func (h *apiHandlers) listSplitRules(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	if statusFilter != "" && statusFilter != "draft" && statusFilter != "active" && statusFilter != "paused" {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "status filter must be draft, active, or paused")
		return
	}
	rules, err := h.svc.ListSplitRules(r.Context(), u.UserID, statusFilter)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"split_rules": rules})
}

func (h *apiHandlers) getSplitRule(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	rule, err := h.svc.GetSplitRule(r.Context(), u.UserID, r.PathValue("id"))
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, rule)
}

func (h *apiHandlers) updateSplitRule(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		Name            string                `json:"name"`
		AllocationType  domain.AllocationType `json:"allocation_type"`
		FixedAmountKobo domain.Kobo           `json:"fixed_amount_kobo"`
		PercentageBps   domain.BasisPoints    `json:"percentage_bps"`
		Priority        int                   `json:"priority"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	rule, err := h.svc.UpdateSplitRule(r.Context(), u.UserID, r.PathValue("id"), domain.SplitRule{
		Name:            req.Name,
		AllocationType:  req.AllocationType,
		FixedAmountKobo: req.FixedAmountKobo,
		PercentageBps:   req.PercentageBps,
		Priority:        req.Priority,
	})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, rule)
}

func (h *apiHandlers) activateSplitRule(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	rule, err := h.svc.ChangeSplitRuleStatus(r.Context(), u.UserID, r.PathValue("id"), domain.RuleStatusActive)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, rule)
}

func (h *apiHandlers) pauseSplitRule(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	rule, err := h.svc.ChangeSplitRuleStatus(r.Context(), u.UserID, r.PathValue("id"), domain.RuleStatusPaused)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, rule)
}

func (h *apiHandlers) deleteSplitRule(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	if err := h.svc.DeleteSplitRule(r.Context(), u.UserID, r.PathValue("id")); err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *apiHandlers) listExecutions(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	limit, offset := parsePagination(r)
	cycles, err := h.svc.ListExecutions(r.Context(), u.UserID, limit, offset)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"executions": cycles, "limit": limit, "offset": offset})
}

func (h *apiHandlers) getExecutionDetail(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	cycle, allocs, err := h.svc.GetExecutionDetail(r.Context(), u.UserID, r.PathValue("id"))
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"execution":   cycle,
		"allocations": allocs,
	})
}

func (h *apiHandlers) previewRunNow(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	plan, err := h.svc.PreviewRunNow(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, plan)
}

func (h *apiHandlers) executeRunNow(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	_, reqHash, err := readBodyAndHash(w, r)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	statusCode, respBody, replayed, err := h.svc.RunIdempotent(r.Context(), u.UserID, "POST:/api/v1/splits/run-now", idemKey, reqHash, func(tx repository.TxStore) (int, []byte, error) {
		res, err := h.svc.ExecuteRunNowTx(r.Context(), tx, u.UserID, idemKey)
		if err != nil {
			return 0, nil, err
		}
		b, err := marshalSuccessResponse(res)
		return http.StatusOK, b, err
	})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	if replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	writeRawJSON(w, statusCode, respBody)
}

func (h *apiHandlers) listTransactions(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	limit, offset := parsePagination(r)
	q := r.URL.Query()
	filter := repository.TransactionFilter{
		Type:          strings.TrimSpace(q.Get("type")),
		Status:        strings.TrimSpace(q.Get("status")),
		WalletID:      strings.TrimSpace(q.Get("wallet_id")),
		BeneficiaryID: strings.TrimSpace(q.Get("beneficiary_id")),
		Search:        strings.TrimSpace(q.Get("search")),
		Limit:         limit,
		Offset:        offset,
	}
	if rawFrom := strings.TrimSpace(q.Get("from")); rawFrom != "" {
		t, err := time.Parse(time.RFC3339, rawFrom)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "from must be RFC3339 timestamp")
			return
		}
		filter.From = &t
	}
	if rawTo := strings.TrimSpace(q.Get("to")); rawTo != "" {
		t, err := time.Parse(time.RFC3339, rawTo)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "to must be RFC3339 timestamp")
			return
		}
		filter.To = &t
	}
	txs, total, err := h.svc.ListTransactions(r.Context(), u.UserID, filter)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"transactions": txs,
		"total":        total,
		"limit":        limit,
		"offset":       offset,
	})
}

func (h *apiHandlers) getTransactionDetail(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	rec, err := h.svc.GetTransactionDetail(r.Context(), u.UserID, r.PathValue("id"))
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, rec)
}

func (h *apiHandlers) getTransactionReceipt(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	receipt, err := h.svc.GetTransactionReceipt(r.Context(), u.UserID, id)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, receipt)
}

func (h *apiHandlers) getStatementsCSV(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	q := r.URL.Query()
	format := strings.ToLower(strings.TrimSpace(q.Get("format")))
	if format != "" && format != "csv" {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Only format=csv is supported")
		return
	}
	var from, to *time.Time
	if rawFrom := strings.TrimSpace(q.Get("from")); rawFrom != "" {
		t, err := time.Parse(time.RFC3339, rawFrom)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "from must be RFC3339 timestamp")
			return
		}
		from = &t
	}
	if rawTo := strings.TrimSpace(q.Get("to")); rawTo != "" {
		t, err := time.Parse(time.RFC3339, rawTo)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "to must be RFC3339 timestamp")
			return
		}
		to = &t
	}

	var buf bytes.Buffer
	if err := h.svc.WriteStatementCSV(r.Context(), u.UserID, from, to, &buf); err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="paysplit-statement.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (h *apiHandlers) listNotifications(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	limit, offset := parsePagination(r)
	ns, err := h.svc.ListNotifications(r.Context(), u.UserID, limit, offset)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"notifications": ns})
}

func (h *apiHandlers) markNotificationRead(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	if err := h.svc.MarkNotificationRead(r.Context(), u.UserID, r.PathValue("id")); err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"read": true})
}

func (h *apiHandlers) getNotificationPreferences(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	prefs, err := h.svc.GetNotificationPreferences(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, prefs)
}

func (h *apiHandlers) updateNotificationPreferences(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		EmailEnabled             bool `json:"email_enabled"`
		SalaryReceivedEmail      bool `json:"salary_received_email"`
		DisbursementReceiptEmail bool `json:"disbursement_receipt_email"`
		FailedTransferEmail      bool `json:"failed_transfer_email"`
		MonthlySummaryEmail      bool `json:"monthly_summary_email"`
		InAppEnabled             bool `json:"in_app_enabled"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	prefs, err := h.svc.UpdateNotificationPreferences(r.Context(), domain.NotificationPreferences{
		UserID:                   u.UserID,
		EmailEnabled:             req.EmailEnabled,
		SalaryReceivedEmail:      req.SalaryReceivedEmail,
		DisbursementReceiptEmail: req.DisbursementReceiptEmail,
		FailedTransferEmail:      req.FailedTransferEmail,
		MonthlySummaryEmail:      req.MonthlySummaryEmail,
		InAppEnabled:             req.InAppEnabled,
	})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, prefs)
}

func (h *apiHandlers) startKYC(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req struct {
		IDType    string `json:"id_type"`
		IDNumber  string `json:"id_number"`
		Selfie    string `json:"selfie"`
		Provision bool   `json:"provision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	var provisioner service.SalaryAccountProvisioner
	if h.orchestrator != nil {
		provisioner = h.orchestrator
	}
	out, err := h.svc.StartKYC(r.Context(), service.StartKYCInput{
		UserID:    u.UserID,
		IDType:    req.IDType,
		IDNumber:  req.IDNumber,
		SelfieB64: req.Selfie,
		Provision: req.Provision,
	}, provisioner)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *apiHandlers) adminListPendingKYC(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	limit, offset := parsePagination(r)
	rows, total, err := h.svc.AdminListPendingKYCReviews(r.Context(), u.UserID, limit, offset)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"verifications": rows,
		"total":         total,
		"limit":         limit,
		"offset":        offset,
	})
}

func (h *apiHandlers) adminApproveKYC(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	res, err := h.svc.AdminReviewKYC(r.Context(), u.UserID, id, true, "")
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *apiHandlers) adminRejectKYC(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	var req struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	res, err := h.svc.AdminReviewKYC(r.Context(), u.UserID, id, false, req.Reason)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *apiHandlers) adminListUsers(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	limit, offset := parsePagination(r)
	q := r.URL.Query()
	stats, users, total, err := h.svc.AdminListUsers(r.Context(), u.UserID, repository.AdminUserFilter{
		Search:    strings.TrimSpace(q.Get("search")),
		KYCStatus: strings.TrimSpace(q.Get("kyc_status")),
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"stats":  stats,
		"users":  users,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

func (h *apiHandlers) adminGetUserDetail(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	detail, err := h.svc.AdminGetUserDetail(r.Context(), u.UserID, r.PathValue("id"))
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	maskedBeneficiaries := make([]map[string]any, 0, len(detail.Beneficiaries))
	for _, b := range detail.Beneficiaries {
		maskedBeneficiaries = append(maskedBeneficiaries, beneficiaryDTO(b))
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"profile":        profileDTO(detail.Profile),
		"salary_account": detail.SalaryAccount,
		"wallets":        detail.Wallets,
		"beneficiaries":  maskedBeneficiaries,
		"split_rules":    detail.SplitRules,
		"executions":     detail.Executions,
	})
}

func (h *apiHandlers) adminListSalaryTransactions(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	limit, offset := parsePagination(r)
	q := r.URL.Query()
	txs, total, err := h.svc.AdminListSalaryTransactions(r.Context(), u.UserID, repository.AdminSalaryFilter{
		UserID: strings.TrimSpace(q.Get("user_id")),
		Status: strings.TrimSpace(q.Get("status")),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"salary_transactions": txs,
		"total":               total,
		"limit":               limit,
		"offset":              offset,
	})
}

func (h *apiHandlers) adminReconcileLedger(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	report, err := h.svc.AdminReconcileLedger(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	report.PollingIntervalSeconds = h.pollingIntervalSeconds
	WriteJSON(w, http.StatusOK, report)
}

func (h *apiHandlers) provisionSalaryAccount(w http.ResponseWriter, r *http.Request) {
	if h.orchestrator == nil {
		WriteError(w, http.StatusServiceUnavailable, "PROVIDER_NOT_CONFIGURED", "Provider not configured")
		return
	}
	u, _ := UserFromContext(r.Context())
	var req struct {
		IdentityType   string `json:"identity_type"`
		IdentityNumber string `json:"identity_number"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	ca, err := h.orchestrator.ProvisionSalaryAccount(r.Context(), u.UserID, req.IdentityType, req.IdentityNumber)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, ca)
}

func (h *apiHandlers) getMySalaryAccount(w http.ResponseWriter, r *http.Request) {
	if h.orchestrator == nil {
		WriteError(w, http.StatusServiceUnavailable, "PROVIDER_NOT_CONFIGURED", "Provider not configured")
		return
	}
	u, _ := UserFromContext(r.Context())
	ca, err := h.orchestrator.GetMySalaryAccount(r.Context(), u.UserID)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, ca)
}

func (h *apiHandlers) listBanks(w http.ResponseWriter, r *http.Request) {
	if h.orchestrator == nil {
		WriteError(w, http.StatusServiceUnavailable, "PROVIDER_NOT_CONFIGURED", "Provider not configured")
		return
	}
	currency := strings.TrimSpace(r.URL.Query().Get("currency"))
	if currency == "" {
		currency = "NGN"
	}
	banks, err := h.orchestrator.ListBanks(r.Context(), currency)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"banks": banks})
}

func (h *apiHandlers) handleHePaidWebhook(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(h.webhookSecret) == "" || h.orchestrator == nil {
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
		return
	}
	rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	sigHeader := r.Header.Get("HePaid-Signature")
	if err := hepaid.VerifyWebhookSignature(rawBody, sigHeader, h.webhookSecret, hepaid.DefaultWebhookTolerance); err != nil {
		// Reject invalid or stale signatures with 400 and no body detail.
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	parsed, err := hepaid.ParseServiceWebhookEvent(rawBody)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if _, err := h.orchestrator.IngestAndProcessWebhookEvent(
		r.Context(), "hepaid", parsed.EventID, parsed.EventType, true, rawBody, parsed,
	); err != nil && h.logger != nil {
		// Event is already persisted in webhook_events for sweeper retry; return 200 fast.
		h.logger.Warn("webhook_processing_deferred_to_sweeper", "event_id", parsed.EventID, "event_type", parsed.EventType, "error", err)
	}
	w.WriteHeader(http.StatusOK)
}

func (h *apiHandlers) handleMonnifyWebhook(w http.ResponseWriter, r *http.Request) {
	if h.orchestrator == nil {
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
		return
	}
	if len(h.monnifyAllowedIPs) > 0 {
		ip := extractWebhookClientIP(r, h.trustedProxyCount)
		allowed := false
		for _, candidate := range h.monnifyAllowedIPs {
			if ip == strings.TrimSpace(candidate) {
				allowed = true
				break
			}
		}
		if !allowed {
			w.WriteHeader(http.StatusForbidden)
			return
		}
	}

	rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	isSandbox := strings.EqualFold(h.monnifyEnv, "sandbox")
	if !isSandbox || h.appEnv == "production" && !isSandbox {
		sigHeader := r.Header.Get("monnify-signature")
		if err := monnify.VerifyWebhookSignature(rawBody, sigHeader, h.monnifySecretKey); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}

	parsed, err := monnify.ParseServiceWebhookEvent(rawBody)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sigValid := !isSandbox
	// In sandbox mode, Monnify sends no signature; never trust the body directly.
	// Use the event only as a hint and verify via the Monnify API.
	if isSandbox && parsed.EventType != "unknown" {
		if h.monnifyClient == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch parsed.EventType {
		case "virtual_account.credited":
			verified, vErr := h.monnifyClient.VerifyTransaction(r.Context(), parsed.ProviderReference)
			if vErr != nil {
				if h.logger != nil {
					h.logger.Warn("monnify_sandbox_verify_tx_failed", "ref", parsed.ProviderReference, "error", vErr)
				}
				w.WriteHeader(http.StatusOK)
				return
			}
			if !strings.EqualFold(verified.PaymentStatus, "PAID") && !strings.EqualFold(verified.PaymentStatus, "OVERPAID") {
				w.WriteHeader(http.StatusOK)
				return
			}
			amtKobo, aErr := monnify.ParseNairaNumberToKobo(verified.AmountPaid)
			if aErr != nil || amtKobo <= 0 {
				w.WriteHeader(http.StatusOK)
				return
			}
			feeKobo, _ := monnify.ParseNairaNumberToKobo(verified.Fee)
			if feeKobo == 0 && strings.TrimSpace(verified.SettlementAmount.String()) != "" {
				if settleKobo, sErr := monnify.ParseNairaNumberToKobo(verified.SettlementAmount); sErr == nil && amtKobo > settleKobo {
					feeKobo = amtKobo - settleKobo
				}
			}
			parsed.AmountKobo = amtKobo
			parsed.FeeKobo = feeKobo
			parsed.Status = "confirmed"
			sigValid = true

		case "transfer.succeeded", "transfer.failed", "transfer.reversed":
			verified, vErr := h.monnifyClient.GetSingleTransferSummary(r.Context(), parsed.TransferReference)
			if vErr != nil {
				if h.logger != nil {
					h.logger.Warn("monnify_sandbox_verify_transfer_failed", "ref", parsed.TransferReference, "error", vErr)
				}
				w.WriteHeader(http.StatusOK)
				return
			}
			switch strings.ToUpper(strings.TrimSpace(verified.Status)) {
			case "SUCCESS", "COMPLETED":
				parsed.EventType = "transfer.succeeded"
				parsed.Status = "success"
			case "FAILED", "EXPIRED":
				parsed.EventType = "transfer.failed"
				parsed.Status = "failed"
			case "REVERSED":
				parsed.EventType = "transfer.reversed"
				parsed.Status = "reversed"
			default:
				// Still pending/awaiting_authorization/processing: do not apply terminal outcome.
				w.WriteHeader(http.StatusOK)
				return
			}
			feeNum := verified.Fee
			if strings.TrimSpace(feeNum.String()) == "" {
				feeNum = verified.TotalFee
			}
			parsed.FeeKobo, _ = monnify.ParseNairaNumberToKobo(feeNum)
			parsed.ProviderReference = verified.TransactionReference
			parsed.FailureReason = verified.TransactionDescription
			sigValid = true
		}
	}

	if _, err := h.orchestrator.IngestAndProcessWebhookEvent(
		r.Context(), "monnify", parsed.EventID, parsed.EventType, sigValid, rawBody, parsed,
	); err != nil && h.logger != nil {
		h.logger.Warn("monnify_webhook_processing_deferred_to_sweeper", "event_id", parsed.EventID, "event_type", parsed.EventType, "error", err)
	}
	w.WriteHeader(http.StatusOK)
}

func extractWebhookClientIP(r *http.Request, trustedProxyCount int) string {
	if trustedProxyCount > 0 {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			idx := len(parts) - trustedProxyCount
			if idx < 0 {
				idx = 0
			}
			if ip := strings.TrimSpace(parts[idx]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func (h *apiHandlers) handleSweepJob(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(h.sweepSecret) == "" {
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
		return
	}
	if h.orchestrator == nil {
		WriteError(w, http.StatusServiceUnavailable, "PROVIDER_NOT_CONFIGURED", "Provider not configured")
		return
	}
	provided := strings.TrimSpace(r.Header.Get("X-Sweep-Secret"))
	if len(provided) != len(h.sweepSecret) || subtle.ConstantTimeCompare([]byte(provided), []byte(h.sweepSecret)) != 1 {
		WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid sweep secret")
		return
	}
	res, err := h.orchestrator.RunSweep(r.Context())
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *apiHandlers) devSimulatePayIn(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFromContext(r.Context())
	var req struct {
		AmountKobo        domain.Kobo `json:"amount_kobo"`
		ProviderReference string      `json:"provider_reference"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	if h.logger != nil {
		h.logger.Warn("dev_stub_simulate_payin_invoked", "request_id", RequestIDFromContext(r.Context()), "user_id", u.UserID)
	}
	res, err := h.svc.DevSimulatePayIn(r.Context(), u.UserID, req.AmountKobo, req.ProviderReference)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *apiHandlers) adminListSimulatedPayIns(w http.ResponseWriter, r *http.Request) {
	if !(strings.EqualFold(h.monnifyEnv, "sandbox") && h.enableSimulatedPayins) {
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
		return
	}
	adminUser, _ := UserFromContext(r.Context())
	limit, offset := parsePagination(r)
	runs, total, err := h.svc.AdminListSimulatedPayIns(r.Context(), adminUser.UserID, limit, offset)
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"simulated_payins": runs,
		"total":            total,
		"limit":            limit,
		"offset":           offset,
	})
}

func (h *apiHandlers) adminSimulatePayIn(w http.ResponseWriter, r *http.Request) {
	if !(strings.EqualFold(h.monnifyEnv, "sandbox") && h.enableSimulatedPayins) {
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
		return
	}
	adminUser, _ := UserFromContext(r.Context())
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	rawBody, reqHash, err := readBodyAndHash(w, r)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	var req struct {
		UserID     string      `json:"user_id"`
		AmountKobo domain.Kobo `json:"amount_kobo"`
	}
	if err := json.Unmarshal(rawBody, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request payload")
		return
	}
	if strings.TrimSpace(req.UserID) == "" || req.AmountKobo <= 0 || req.AmountKobo > domain.MaxKoboAmount {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "user_id and positive amount_kobo are required")
		return
	}

	statusCode, respBody, replayed, err := h.svc.RunIdempotent(r.Context(), adminUser.UserID, "POST:/api/v1/admin/simulate-payin", idemKey, reqHash, func(tx repository.TxStore) (int, []byte, error) {
		res, err := h.svc.AdminSimulatePayInTx(r.Context(), tx, adminUser.UserID, strings.TrimSpace(req.UserID), req.AmountKobo)
		if err != nil {
			return 0, nil, err
		}
		b, err := marshalSuccessResponse(map[string]any{
			"source":              "Simulated (sandbox)",
			"is_simulated":        true,
			"provider":            "monnify-sandbox-simulated",
			"pay_cycle_id":        res.PayCycle.ID,
			"incoming_payment_id": res.PayCycle.IncomingPaymentID,
			"allocated_kobo":      res.PayCycle.AllocatedKobo,
			"remaining_kobo":      res.PayCycle.UnallocatedKobo,
			"status":              res.PayCycle.Status,
		})
		return http.StatusOK, b, err
	})
	if err != nil {
		WriteDomainErrorCtx(r.Context(), w, h.logger, err)
		return
	}
	if replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	writeRawJSON(w, statusCode, respBody)
}

func profileDTO(p domain.Profile) map[string]any {
	return map[string]any{
		"id":                  p.ID,
		"email":               p.Email,
		"full_name":           p.FullName,
		"phone":               p.Phone,
		"role":                p.Role,
		"country":             p.Country,
		"expected_salary_day": p.ExpectedSalaryDay,
		"kyc_status":          p.KYCStatus,
		"kyc_display_status":  p.KYCStatus.DisplayStatus(),
		"created_at":          p.CreatedAt,
		"updated_at":          p.UpdatedAt,
	}
}

func beneficiaryDTO(b domain.Beneficiary) map[string]any {
	return map[string]any{
		"id":                    b.ID,
		"user_id":               b.UserID,
		"name":                  b.Name,
		"category":              b.Category,
		"bank_name":             b.BankName,
		"bank_code":             b.BankCode,
		"account_number_masked": domain.MaskAccountNumber(b.AccountNumber),
		"account_name":          b.AccountName,
		"name_verified":         b.NameVerified,
		"narration":             b.Narration,
		"status":                b.Status,
		"created_at":            b.CreatedAt,
		"updated_at":            b.UpdatedAt,
	}
}

func parsePagination(r *http.Request) (int, int) {
	limit := 20
	offset := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 100 {
			limit = v
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			offset = v
		}
	}
	return limit, offset
}

func readBodyAndHash(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	if r.Body == nil {
		sum := sha256.Sum256(nil)
		return nil, hex.EncodeToString(sum[:]), nil
	}
	limited := http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", err
	}
	trimmed := bytes.TrimSpace(raw)
	sum := sha256.Sum256(trimmed)
	return trimmed, hex.EncodeToString(sum[:]), nil
}

func decodeJSONBytes(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func writeRawJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
