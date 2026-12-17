package hepaid

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// TestDoubleServer is an httptest server that mimics HePaid API responses.
// It is a TEST DOUBLE for automated tests ONLY; never use in production.
type TestDoubleServer struct {
	Server *httptest.Server

	mu              sync.Mutex
	BanksCalls      int
	VirtualAccounts map[string]VirtualAccount
	VATransactions  map[string][]Transaction
	Transfers       map[string]Transfer
	ResolveNames    map[string]string // "bankCode:accountNumber" -> accountName

	// Optional hooks to simulate failures, timeouts, or gateway refusals.
	ForceCreateVAErrorCode string
	ForceTransferHook      func(req CreateTransferInput, attempt int) (status int, body any)
	TransferAttempts       map[string]int
}

func NewTestDoubleServer() *TestDoubleServer {
	td := &TestDoubleServer{
		VirtualAccounts:  make(map[string]VirtualAccount),
		VATransactions:   make(map[string][]Transaction),
		Transfers:        make(map[string]Transfer),
		ResolveNames:     make(map[string]string),
		TransferAttempts: make(map[string]int),
	}
	td.Server = httptest.NewServer(http.HandlerFunc(td.serveHTTP))
	return td
}

func (td *TestDoubleServer) Close() {
	td.Server.Close()
}

func (td *TestDoubleServer) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		writeTDError(w, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/v1")
	switch {
	case r.Method == http.MethodGet && path == "/banks":
		td.mu.Lock()
		td.BanksCalls++
		td.mu.Unlock()
		writeTDOK(w, []Bank{
			{Code: "058", Name: "GTBank"},
			{Code: "044", Name: "Access Bank"},
		})

	case r.Method == http.MethodGet && path == "/banks/resolve":
		bankCode := r.URL.Query().Get("bankCode")
		acctNum := r.URL.Query().Get("accountNumber")
		td.mu.Lock()
		name, ok := td.ResolveNames[bankCode+":"+acctNum]
		td.mu.Unlock()
		if !ok {
			if acctNum == "0123456789" && bankCode == "058" {
				name = "CHUKWU EMEKA JOHN"
			} else {
				writeTDError(w, http.StatusUnprocessableEntity, "invalid_recipient", "No account matches that bank code and account number.")
				return
			}
		}
		writeTDOK(w, ResolvedAccount{
			BankCode:      bankCode,
			AccountNumber: acctNum,
			AccountName:   name,
			BankName:      "Test Bank",
		})

	case r.Method == http.MethodPost && path == "/virtual-accounts":
		if strings.TrimSpace(r.Header.Get("Idempotency-Key")) == "" {
			writeTDError(w, http.StatusBadRequest, "idempotency_key_required", "Idempotency-Key required.")
			return
		}
		var req CreateVirtualAccountInput
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeTDError(w, http.StatusBadRequest, "validation_failed", "Invalid JSON.")
			return
		}
		td.mu.Lock()
		defer td.mu.Unlock()
		if td.ForceCreateVAErrorCode != "" {
			writeTDError(w, http.StatusUnprocessableEntity, td.ForceCreateVAErrorCode, "Forced test double error: "+td.ForceCreateVAErrorCode)
			return
		}
		if existing, ok := td.VirtualAccounts[req.Reference]; ok {
			w.Header().Set("Idempotent-Replayed", "true")
			writeTDOK(w, existing)
			return
		}
		va := VirtualAccount{
			ID:          "va_id_" + req.Reference,
			Reference:   req.Reference,
			Mode:        "Test",
			Status:      "Active",
			Currency:    "NGN",
			AccountName: req.AccountName,
			Customer:    req.Customer,
			Accounts: []VirtualAccountNumber{
				{
					BankCode:      "50515",
					BankName:      "Moniepoint Microfinance Bank",
					AccountNumber: "6254727989",
					AccountName:   req.AccountName,
				},
				{
					BankCode:      "035",
					BankName:      "Wema Bank",
					AccountNumber: "0012345678",
					AccountName:   req.AccountName,
				},
			},
			IdentityType: req.Identity.Type,
			Gateway:      "monnify",
			CreatedAt:    "2026-10-14T09:30:00+00:00",
		}
		td.VirtualAccounts[req.Reference] = va
		writeTDOK(w, va)

	case r.Method == http.MethodGet && strings.HasPrefix(path, "/virtual-accounts/") && strings.HasSuffix(path, "/transactions"):
		ref := strings.TrimSuffix(strings.TrimPrefix(path, "/virtual-accounts/"), "/transactions")
		td.mu.Lock()
		txs := append([]Transaction(nil), td.VATransactions[ref]...)
		td.mu.Unlock()
		writeTDOK(w, PagedTransactions{
			Items:      txs,
			Page:       1,
			PageSize:   25,
			TotalCount: len(txs),
		})

	case r.Method == http.MethodGet && strings.HasPrefix(path, "/virtual-accounts/"):
		ref := strings.TrimPrefix(path, "/virtual-accounts/")
		td.mu.Lock()
		va, ok := td.VirtualAccounts[ref]
		td.mu.Unlock()
		if !ok {
			writeTDError(w, http.StatusNotFound, "not_found", "Virtual account not found.")
			return
		}
		writeTDOK(w, va)

	case r.Method == http.MethodPost && path == "/transfers":
		if strings.TrimSpace(r.Header.Get("Idempotency-Key")) == "" {
			writeTDError(w, http.StatusBadRequest, "idempotency_key_required", "Idempotency-Key required.")
			return
		}
		var req CreateTransferInput
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeTDError(w, http.StatusBadRequest, "validation_failed", "Invalid JSON.")
			return
		}
		td.mu.Lock()
		td.TransferAttempts[req.Reference]++
		attempt := td.TransferAttempts[req.Reference]
		hook := td.ForceTransferHook
		td.mu.Unlock()

		if hook != nil {
			status, body := hook(req, attempt)
			if status != 0 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if body != nil {
					_ = json.NewEncoder(w).Encode(body)
				}
				return
			}
		}

		td.mu.Lock()
		defer td.mu.Unlock()
		if existing, ok := td.Transfers[req.Reference]; ok {
			w.Header().Set("Idempotent-Replayed", "true")
			writeTDOK(w, existing)
			return
		}
		tr := Transfer{
			ID:        "tr_hp_" + req.Reference,
			Reference: req.Reference,
			Status:    "Pending",
			Amount:    req.Amount,
			Currency:  "NGN",
			Fee:       2500,
			Recipient: req.Recipient,
			Narration: req.Narration,
			CreatedAt: "2026-10-14T09:30:00+00:00",
		}
		td.Transfers[req.Reference] = tr
		writeTDOK(w, tr)

	case r.Method == http.MethodGet && strings.HasPrefix(path, "/transfers/"):
		ref := strings.TrimPrefix(path, "/transfers/")
		td.mu.Lock()
		tr, ok := td.Transfers[ref]
		td.mu.Unlock()
		if !ok {
			writeTDError(w, http.StatusNotFound, "not_found", "Transfer not found.")
			return
		}
		writeTDOK(w, tr)

	default:
		writeTDError(w, http.StatusNotFound, "not_found", "Endpoint not found.")
	}
}

func writeTDOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"data":    data,
		"error":   nil,
	})
}

func writeTDError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": false,
		"data":    nil,
		"error": map[string]any{
			"code":    code,
			"message": msg,
			"details": nil,
		},
	})
}
