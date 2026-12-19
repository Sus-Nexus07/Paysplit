package monnify

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultTimeout = 15 * time.Second

type Env string

const (
	EnvSandbox Env = "sandbox"
	EnvLive    Env = "live"
)

type Config struct {
	BaseURL       string
	APIKey        string
	SecretKey     string
	ContractCode  string
	SourceAccount string
	Env           Env
	HTTPClient    *http.Client
	Now           func() time.Time
}

type Client struct {
	baseURL       string
	apiKey        string
	secretKey     string
	contractCode  string
	sourceAccount string
	env           Env
	httpClient    *http.Client
	now           func() time.Time

	tokenMu     sync.Mutex
	cachedToken string
	tokenExpiry time.Time
}

func NewClient(cfg Config) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("monnify base URL is required")
	}
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, fmt.Errorf("monnify api key is required")
	}
	if strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, fmt.Errorf("monnify secret key is required")
	}
	if strings.TrimSpace(cfg.ContractCode) == "" {
		return nil, fmt.Errorf("monnify contract code is required")
	}
	env := cfg.Env
	if env == "" {
		env = EnvSandbox
	}
	if env != EnvSandbox && env != EnvLive {
		return nil, fmt.Errorf("invalid monnify env %q", env)
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultTimeout}
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Client{
		baseURL:       base,
		apiKey:        strings.TrimSpace(cfg.APIKey),
		secretKey:     strings.TrimSpace(cfg.SecretKey),
		contractCode:  strings.TrimSpace(cfg.ContractCode),
		sourceAccount: strings.TrimSpace(cfg.SourceAccount),
		env:           env,
		httpClient:    hc,
		now:           nowFn,
	}, nil
}

type APIError struct {
	HTTPStatus      int
	ResponseCode    string
	ResponseMessage string
	Ambiguous       bool
	Temporary       bool
	Cause           error
}

func (e *APIError) Error() string {
	if e.ResponseCode != "" || e.ResponseMessage != "" {
		return fmt.Sprintf("monnify error (status=%d code=%s): %s", e.HTTPStatus, e.ResponseCode, e.ResponseMessage)
	}
	if e.Cause != nil {
		return fmt.Sprintf("monnify request failed (status=%d): %v", e.HTTPStatus, e.Cause)
	}
	return fmt.Sprintf("monnify error (status=%d)", e.HTTPStatus)
}

func (e *APIError) Unwrap() error { return e.Cause }

type apiEnvelope struct {
	RequestSuccessful bool            `json:"requestSuccessful"`
	ResponseMessage   string          `json:"responseMessage"`
	ResponseCode      json.RawMessage `json:"responseCode"`
	ResponseBody      json.RawMessage `json:"responseBody"`
}

func (e apiEnvelope) codeString() string {
	s := strings.TrimSpace(string(e.ResponseCode))
	return strings.Trim(s, `"`)
}

type authBody struct {
	AccessToken string `json:"accessToken"`
	ExpiresIn   int64  `json:"expiresIn"`
}

func (c *Client) getToken(ctx context.Context, forceRefresh bool) (string, error) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()

	now := c.now()
	if !forceRefresh && c.cachedToken != "" && now.Add(60*time.Second).Before(c.tokenExpiry) {
		return c.cachedToken, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/auth/login", nil)
	if err != nil {
		return "", &APIError{Cause: err, Ambiguous: true}
	}
	creds := base64.StdEncoding.EncodeToString([]byte(c.apiKey + ":" + c.secretKey))
	req.Header.Set("Authorization", "Basic "+creds)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", classifyTransportErr(err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", &APIError{HTTPStatus: resp.StatusCode, Cause: err, Ambiguous: true}
	}

	var env apiEnvelope
	if err := decodeJSONUseNumber(raw, &env); err != nil {
		return "", &APIError{HTTPStatus: resp.StatusCode, Cause: err, Ambiguous: resp.StatusCode >= 500}
	}
	if resp.StatusCode != http.StatusOK || !env.RequestSuccessful {
		return "", &APIError{
			HTTPStatus:      resp.StatusCode,
			ResponseCode:    env.codeString(),
			ResponseMessage: env.ResponseMessage,
			Ambiguous:       resp.StatusCode >= 500,
			Temporary:       resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500,
		}
	}

	var body authBody
	if err := decodeJSONUseNumber(env.ResponseBody, &body); err != nil {
		return "", &APIError{HTTPStatus: resp.StatusCode, Cause: err}
	}
	if strings.TrimSpace(body.AccessToken) == "" {
		return "", &APIError{HTTPStatus: resp.StatusCode, ResponseMessage: "empty access token from auth"}
	}
	ttl := time.Duration(body.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	c.cachedToken = body.AccessToken
	c.tokenExpiry = now.Add(ttl)
	return c.cachedToken, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, out any) error {
	var bodyBytes []byte
	if reqBody != nil {
		var err error
		bodyBytes, err = json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal monnify request: %w", err)
		}
	}

	for attempt := 0; attempt < 2; attempt++ {
		token, err := c.getToken(ctx, attempt > 0)
		if err != nil {
			return err
		}

		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
		if err != nil {
			return fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		if bodyBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return classifyTransportErr(err)
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			return &APIError{HTTPStatus: resp.StatusCode, Cause: readErr, Ambiguous: true}
		}

		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			continue
		}

		var env apiEnvelope
		if err := decodeJSONUseNumber(raw, &env); err != nil {
			return &APIError{
				HTTPStatus: resp.StatusCode,
				Cause:      err,
				Ambiguous:  resp.StatusCode >= 500,
			}
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 || !env.RequestSuccessful {
			code := env.codeString()
			return &APIError{
				HTTPStatus:      resp.StatusCode,
				ResponseCode:    code,
				ResponseMessage: env.ResponseMessage,
				Ambiguous:       resp.StatusCode >= 500 || code == "99",
				Temporary:       resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500,
			}
		}

		if out != nil && len(env.ResponseBody) > 0 {
			if err := decodeJSONUseNumber(env.ResponseBody, out); err != nil {
				return &APIError{HTTPStatus: resp.StatusCode, Cause: err}
			}
		}
		return nil
	}

	return &APIError{HTTPStatus: http.StatusUnauthorized, ResponseMessage: "monnify authentication failed after refresh"}
}

func classifyTransportErr(err error) error {
	var netErr net.Error
	isTimeout := errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
	return &APIError{
		Cause:     err,
		Ambiguous: true,
		Temporary: isTimeout,
	}
}

func decodeJSONUseNumber(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(dst)
}

// --- Reserved Accounts ---

type CreateReservedAccountRequest struct {
	AccountReference     string `json:"accountReference"`
	AccountName          string `json:"accountName"`
	CurrencyCode         string `json:"currencyCode"`
	ContractCode         string `json:"contractCode"`
	CustomerEmail        string `json:"customerEmail"`
	CustomerName         string `json:"customerName,omitempty"`
	BVN                  string `json:"bvn,omitempty"`
	NIN                  string `json:"nin,omitempty"`
	GetAllAvailableBanks bool   `json:"getAllAvailableBanks"`
}

type ReservedBankAccount struct {
	BankCode      string `json:"bankCode"`
	BankName      string `json:"bankName"`
	AccountNumber string `json:"accountNumber"`
	AccountName   string `json:"accountName"`
}

type ReservedAccountResponse struct {
	ContractCode         string                `json:"contractCode"`
	AccountReference     string                `json:"accountReference"`
	AccountName          string                `json:"accountName"`
	CurrencyCode         string                `json:"currencyCode"`
	CustomerEmail        string                `json:"customerEmail"`
	CustomerName         string                `json:"customerName"`
	ReservationReference string                `json:"reservationReference"`
	Status               string                `json:"status"`
	Accounts             []ReservedBankAccount `json:"accounts"`
}

func (c *Client) CreateReservedAccount(ctx context.Context, req CreateReservedAccountRequest) (ReservedAccountResponse, error) {
	if req.ContractCode == "" {
		req.ContractCode = c.contractCode
	}
	if req.CurrencyCode == "" {
		req.CurrencyCode = "NGN"
	}
	req.GetAllAvailableBanks = true
	var out ReservedAccountResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v2/bank-transfer/reserved-accounts", req, &out)
	return out, err
}

// --- Banks & Name Enquiry ---

type Bank struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func (c *Client) ListBanks(ctx context.Context) ([]Bank, error) {
	var out []Bank
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/banks", nil, &out)
	return out, err
}

type AccountValidationResponse struct {
	AccountNumber string `json:"accountNumber"`
	AccountName   string `json:"accountName"`
	BankCode      string `json:"bankCode"`
}

func (c *Client) ValidateBankAccount(ctx context.Context, accountNumber, bankCode string) (AccountValidationResponse, error) {
	q := url.Values{}
	q.Set("accountNumber", strings.TrimSpace(accountNumber))
	q.Set("bankCode", strings.TrimSpace(bankCode))
	var out AccountValidationResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/v2/disbursements/account/validate?"+q.Encode(), nil, &out)
	return out, err
}

// --- Single Transfers ---

type SingleTransferRequest struct {
	Amount                   json.Number `json:"amount"`
	Reference                string      `json:"reference"`
	Narration                string      `json:"narration"`
	DestinationBankCode      string      `json:"destinationBankCode"`
	DestinationAccountNumber string      `json:"destinationAccountNumber"`
	DestinationAccountName   string      `json:"destinationAccountName,omitempty"`
	Currency                 string      `json:"currency"`
	SourceAccountNumber      string      `json:"sourceAccountNumber"`
	Async                    bool        `json:"async,omitempty"`
}

type SingleTransferResponse struct {
	Amount                   json.Number `json:"amount"`
	Reference                string      `json:"reference"`
	Status                   string      `json:"status"`
	TransactionReference     string      `json:"transactionReference"`
	TransactionDescription   string      `json:"transactionDescription"`
	Fee                      json.Number `json:"fee"`
	TotalFee                 json.Number `json:"totalFee"`
	DestinationAccountNumber string      `json:"destinationAccountNumber"`
	DestinationAccountName   string      `json:"destinationAccountName"`
	DestinationBankCode      string      `json:"destinationBankCode"`
	DestinationBankName      string      `json:"destinationBankName"`
	TwoFaEnabled             bool        `json:"twoFaEnabled"`
}

func (c *Client) InitiateSingleTransfer(ctx context.Context, req SingleTransferRequest) (SingleTransferResponse, error) {
	if req.Currency == "" {
		req.Currency = "NGN"
	}
	if req.SourceAccountNumber == "" {
		req.SourceAccountNumber = c.sourceAccount
	}
	var out SingleTransferResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/v2/disbursements/single", req, &out)
	return out, err
}

func (c *Client) GetSingleTransferSummary(ctx context.Context, reference string) (SingleTransferResponse, error) {
	q := url.Values{}
	q.Set("reference", strings.TrimSpace(reference))
	var out SingleTransferResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/v2/disbursements/single/summary?"+q.Encode(), nil, &out)
	return out, err
}

// --- Reserved Account Transactions & Verify Transaction ---

type ReservedAccountTransaction struct {
	TransactionReference string      `json:"transactionReference"`
	PaymentReference     string      `json:"paymentReference"`
	Amount               json.Number `json:"amount"`
	AmountPaid           json.Number `json:"amountPaid"`
	Fee                  json.Number `json:"fee"`
	CurrencyCode         string      `json:"currencyCode"`
	PaymentStatus        string      `json:"paymentStatus"`
	PaidOn               string      `json:"paidOn"`
	CreatedOn            string      `json:"createdOn"`
	CompletedOn          string      `json:"completedOn"`
}

type ReservedAccountTransactionsPage struct {
	Content       []ReservedAccountTransaction `json:"content"`
	TotalElements int                          `json:"totalElements"`
	TotalPages    int                          `json:"totalPages"`
	Number        int                          `json:"number"`
	Size          int                          `json:"size"`
}

func (c *Client) ListReservedAccountTransactions(ctx context.Context, accountReference string, zeroBasedPage, size int) (ReservedAccountTransactionsPage, error) {
	if zeroBasedPage < 0 {
		zeroBasedPage = 0
	}
	if size <= 0 {
		size = 20
	}
	q := url.Values{}
	q.Set("accountReference", strings.TrimSpace(accountReference))
	q.Set("page", strconv.Itoa(zeroBasedPage))
	q.Set("size", strconv.Itoa(size))
	var out ReservedAccountTransactionsPage
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/bank-transfer/reserved-accounts/transactions?"+q.Encode(), nil, &out)
	return out, err
}

type VerifyTransactionResponse struct {
	TransactionReference string      `json:"transactionReference"`
	PaymentReference     string      `json:"paymentReference"`
	AmountPaid           json.Number `json:"amountPaid"`
	TotalPayable         json.Number `json:"totalPayable"`
	SettlementAmount     json.Number `json:"settlementAmount"`
	Fee                  json.Number `json:"fee"`
	PaymentStatus        string      `json:"paymentStatus"`
	PaidOn               string      `json:"paidOn"`
	CreatedOn            string      `json:"createdOn"`
	CompletedOn          string      `json:"completedOn"`
	CurrencyCode         string      `json:"currencyCode"`
}

func (c *Client) VerifyTransaction(ctx context.Context, transactionReference string) (VerifyTransactionResponse, error) {
	q := url.Values{}
	q.Set("transactionReference", strings.TrimSpace(transactionReference))
	var out VerifyTransactionResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/v2/merchant/transactions/query?"+q.Encode(), nil, &out)
	return out, err
}
