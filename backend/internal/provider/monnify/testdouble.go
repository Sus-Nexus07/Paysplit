package monnify

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// TestDoubleServer is an httptest-backed mock of Monnify's API for unit and integration tests ONLY.
type TestDoubleServer struct {
	Server *httptest.Server

	mu                    sync.Mutex
	APIKey                string
	SecretKey             string
	ActiveToken           string
	AuthCalls             int
	ExpireNextToken       bool
	TransferMode          string // "success", "failed", "timeout_then_success", "duplicate_d07", "pending_auth", "otp_dispatch_failed"
	ReservedAccounts      map[string]ReservedAccountResponse
	CreditsByAccountRef   map[string][]ReservedAccountTransaction
	VerifiedTransactions  map[string]VerifyTransactionResponse
	TransfersByRef        map[string]SingleTransferResponse
	TransferAttemptCounts map[string]int
}

func NewTestDoubleServer(apiKey, secretKey string) *TestDoubleServer {
	td := &TestDoubleServer{
		APIKey:                apiKey,
		SecretKey:             secretKey,
		ActiveToken:           "monnify-test-token-1",
		TransferMode:          "success",
		ReservedAccounts:      make(map[string]ReservedAccountResponse),
		CreditsByAccountRef:   make(map[string][]ReservedAccountTransaction),
		VerifiedTransactions:  make(map[string]VerifyTransactionResponse),
		TransfersByRef:        make(map[string]SingleTransferResponse),
		TransferAttemptCounts: make(map[string]int),
	}
	td.Server = httptest.NewServer(http.HandlerFunc(td.handle))
	return td
}

func (td *TestDoubleServer) Close() {
	td.Server.Close()
}

func (td *TestDoubleServer) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login":
		td.handleAuth(w, r)
	case !td.checkBearer(w, r):
		return
	case r.Method == http.MethodPost && r.URL.Path == "/api/v2/bank-transfer/reserved-accounts":
		td.handleCreateReservedAccount(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/banks":
		writeEnv(w, http.StatusOK, true, "0", "success", []Bank{
			{Code: "058", Name: "Guaranty Trust Bank"},
			{Code: "044", Name: "Access Bank"},
			{Code: "057", Name: "Zenith Bank"},
		})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v2/disbursements/account/validate":
		acct := r.URL.Query().Get("accountNumber")
		bank := r.URL.Query().Get("bankCode")
		if acct == "0000000000" {
			writeEnv(w, http.StatusNotFound, false, "99", "Account number could not be validated", nil)
			return
		}
		writeEnv(w, http.StatusOK, true, "0", "success", AccountValidationResponse{
			AccountNumber: acct,
			AccountName:   "Funke Adebayo",
			BankCode:      bank,
		})
	case r.Method == http.MethodPost && r.URL.Path == "/api/v2/disbursements/single":
		td.handleSingleTransfer(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/v2/disbursements/single/summary":
		td.handleTransferSummary(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/bank-transfer/reserved-accounts/transactions":
		td.handleListTransactions(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/v2/merchant/transactions/query":
		td.handleVerifyTransaction(w, r)
	default:
		writeEnv(w, http.StatusNotFound, false, "99", "Not found", nil)
	}
}

func (td *TestDoubleServer) handleAuth(w http.ResponseWriter, r *http.Request) {
	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte(td.APIKey+":"+td.SecretKey))
	if r.Header.Get("Authorization") != expected {
		writeEnv(w, http.StatusUnauthorized, false, "99", "Invalid credentials", nil)
		return
	}
	td.mu.Lock()
	td.AuthCalls++
	td.ActiveToken = "monnify-test-token-" + string(rune('0'+td.AuthCalls))
	tok := td.ActiveToken
	td.mu.Unlock()
	writeEnv(w, http.StatusOK, true, "0", "success", authBody{AccessToken: tok, ExpiresIn: 3600})
}

func (td *TestDoubleServer) checkBearer(w http.ResponseWriter, r *http.Request) bool {
	td.mu.Lock()
	defer td.mu.Unlock()
	if td.ExpireNextToken {
		td.ExpireNextToken = false
		writeEnv(w, http.StatusUnauthorized, false, "99", "Expired token", nil)
		return false
	}
	if r.Header.Get("Authorization") != "Bearer "+td.ActiveToken {
		writeEnv(w, http.StatusUnauthorized, false, "99", "Unauthorized", nil)
		return false
	}
	return true
}

func (td *TestDoubleServer) handleCreateReservedAccount(w http.ResponseWriter, r *http.Request) {
	var req CreateReservedAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeEnv(w, http.StatusBadRequest, false, "99", "Invalid JSON", nil)
		return
	}
	if len(req.BVN) != 11 && len(req.NIN) != 11 {
		writeEnv(w, http.StatusBadRequest, false, "99", "BVN or NIN is required and must be 11 digits", nil)
		return
	}
	td.mu.Lock()
	defer td.mu.Unlock()
	if existing, ok := td.ReservedAccounts[req.AccountReference]; ok {
		writeEnv(w, http.StatusOK, true, "0", "success", existing)
		return
	}
	res := ReservedAccountResponse{
		ContractCode:         req.ContractCode,
		AccountReference:     req.AccountReference,
		AccountName:          req.AccountName,
		CurrencyCode:         "NGN",
		CustomerEmail:        req.CustomerEmail,
		CustomerName:         req.CustomerName,
		ReservationReference: "RES-" + req.AccountReference,
		Status:               "ACTIVE",
		Accounts: []ReservedBankAccount{
			{BankCode: "035", BankName: "Wema bank", AccountNumber: "5029384756", AccountName: req.AccountName},
			{BankCode: "232", BankName: "Sterling bank", AccountNumber: "8102938475", AccountName: req.AccountName},
		},
	}
	td.ReservedAccounts[req.AccountReference] = res
	writeEnv(w, http.StatusOK, true, "0", "success", res)
}

func (td *TestDoubleServer) handleSingleTransfer(w http.ResponseWriter, r *http.Request) {
	var req SingleTransferRequest
	if err := decodeJSONUseNumber(readAll(r), &req); err != nil {
		writeEnv(w, http.StatusBadRequest, false, "99", "Invalid JSON", nil)
		return
	}
	td.mu.Lock()
	defer td.mu.Unlock()
	td.TransferAttemptCounts[req.Reference]++
	mode := td.TransferMode

	switch mode {
	case "timeout_then_success":
		td.TransfersByRef[req.Reference] = SingleTransferResponse{
			Amount: req.Amount, Reference: req.Reference, Status: "SUCCESS",
			TransactionReference: "MNFY|TX|" + req.Reference, Fee: json.Number("10.75"),
		}
		writeEnv(w, http.StatusServiceUnavailable, false, "99", "Temporary timeout", nil)
		return
	case "duplicate_d07":
		td.TransfersByRef[req.Reference] = SingleTransferResponse{
			Amount: req.Amount, Reference: req.Reference, Status: "SUCCESS",
			TransactionReference: "MNFY|TX|" + req.Reference, Fee: json.Number("10.75"),
		}
		writeEnv(w, http.StatusBadRequest, false, "D07", "Duplicate disbursement request", nil)
		return
	case "failed":
		res := SingleTransferResponse{
			Amount: req.Amount, Reference: req.Reference, Status: "FAILED",
			TransactionReference: "MNFY|TX|" + req.Reference, TransactionDescription: "Insufficient funds",
		}
		td.TransfersByRef[req.Reference] = res
		writeEnv(w, http.StatusOK, true, "0", "success", res)
		return
	case "pending_auth":
		res := SingleTransferResponse{
			Amount: req.Amount, Reference: req.Reference, Status: "PENDING_AUTHORIZATION",
			TransactionReference: "MNFY|TX|" + req.Reference, TwoFaEnabled: true,
			TransactionDescription: "OTP required",
		}
		td.TransfersByRef[req.Reference] = res
		writeEnv(w, http.StatusOK, true, "0", "success", res)
		return
	case "otp_dispatch_failed":
		res := SingleTransferResponse{
			Amount: req.Amount, Reference: req.Reference, Status: "OTP_EMAIL_DISPATCH_FAILED",
			TransactionReference: "MNFY|TX|" + req.Reference, TwoFaEnabled: true,
			TransactionDescription: "Failed to dispatch OTP email",
		}
		td.TransfersByRef[req.Reference] = res
		writeEnv(w, http.StatusOK, true, "0", "success", res)
		return
	default:
		res := SingleTransferResponse{
			Amount: req.Amount, Reference: req.Reference, Status: "SUCCESS",
			TransactionReference: "MNFY|TX|" + req.Reference, Fee: json.Number("10.75"),
		}
		td.TransfersByRef[req.Reference] = res
		writeEnv(w, http.StatusOK, true, "0", "success", res)
	}
}

func (td *TestDoubleServer) handleTransferSummary(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("reference")
	td.mu.Lock()
	defer td.mu.Unlock()
	res, ok := td.TransfersByRef[ref]
	if !ok {
		writeEnv(w, http.StatusNotFound, false, "D02", "Transaction does not exist", nil)
		return
	}
	writeEnv(w, http.StatusOK, true, "0", "success", res)
}

func (td *TestDoubleServer) handleListTransactions(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("accountReference")
	td.mu.Lock()
	items := td.CreditsByAccountRef[ref]
	td.mu.Unlock()
	writeEnv(w, http.StatusOK, true, "0", "success", ReservedAccountTransactionsPage{
		Content:       items,
		TotalElements: len(items),
		TotalPages:    1,
		Number:        0,
		Size:          20,
	})
}

func (td *TestDoubleServer) handleVerifyTransaction(w http.ResponseWriter, r *http.Request) {
	txRef := r.URL.Query().Get("transactionReference")
	td.mu.Lock()
	res, ok := td.VerifiedTransactions[txRef]
	td.mu.Unlock()
	if !ok {
		writeEnv(w, http.StatusNotFound, false, "99", "Transaction not found", nil)
		return
	}
	writeEnv(w, http.StatusOK, true, "0", "success", res)
}

func readAll(r *http.Request) []byte {
	var buf strings.Builder
	b := make([]byte, 1024)
	for {
		n, err := r.Body.Read(b)
		if n > 0 {
			buf.Write(b[:n])
		}
		if err != nil {
			break
		}
	}
	return []byte(buf.String())
}

func writeEnv(w http.ResponseWriter, status int, ok bool, code, msg string, body any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"requestSuccessful": ok,
		"responseCode":      code,
		"responseMessage":   msg,
		"responseBody":      body,
	})
}
