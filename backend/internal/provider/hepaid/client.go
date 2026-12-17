package hepaid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotConfigured      = errors.New("hepaid provider not configured")
	ErrAmbiguousOutcome   = errors.New("hepaid ambiguous outcome")
	ErrTemporaryFailure   = errors.New("hepaid temporary failure")
	ErrIdentityRequired   = errors.New("hepaid identity required")
	ErrGatewayRefused     = errors.New("hepaid gateway refused")
	ErrInvalidRecipient   = errors.New("hepaid invalid recipient")
	ErrInsufficientBal    = errors.New("hepaid insufficient balance")
	ErrDuplicateReference = errors.New("hepaid duplicate reference")
	ErrNotFound           = errors.New("hepaid resource not found")
	ErrValidationFailed   = errors.New("hepaid validation failed")
)

// APIError represents a structured error from HePaid's response envelope.
type APIError struct {
	HTTPStatus int
	Code       string
	Message    string
	Err        error
}

func (e *APIError) Error() string {
	return fmt.Sprintf("hepaid %s (http %d): %s", e.Code, e.HTTPStatus, e.Message)
}

func (e *APIError) Unwrap() error { return e.Err }

type Config struct {
	BaseURL       string
	SecretKey     string
	WebhookSecret string
	Timeout       time.Duration
}

type Client struct {
	baseURL    string
	secretKey  string
	httpClient *http.Client

	bankMu    sync.RWMutex
	bankCache map[string]cachedBanks
}

type cachedBanks struct {
	banks     []Bank
	expiresAt time.Time
}

func NewClient(cfg Config) (*Client, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	secretKey := strings.TrimSpace(cfg.SecretKey)
	if baseURL == "" || secretKey == "" {
		return nil, ErrNotConfigured
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Client{
		baseURL:    baseURL,
		secretKey:  secretKey,
		httpClient: &http.Client{Timeout: timeout},
		bankCache:  make(map[string]cachedBanks),
	}, nil
}

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *envelopeError  `json:"error"`
}

type envelopeError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type CustomerInput struct {
	Email      string `json:"email"`
	Name       string `json:"name,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
}

type IdentityInput struct {
	Type   string `json:"type"`   // "Bvn" or "Nin"
	Number string `json:"number"` // 11 digits; never logged or stored
}

type CreateVirtualAccountInput struct {
	Reference      string        `json:"reference"`
	Customer       CustomerInput `json:"customer"`
	AccountName    string        `json:"accountName"`
	Currency       string        `json:"currency"`
	Identity       IdentityInput `json:"identity"`
	IdempotencyKey string        `json:"-"`
}

type VirtualAccountNumber struct {
	BankCode      string `json:"bankCode"`
	BankName      string `json:"bankName"`
	AccountNumber string `json:"accountNumber"`
	AccountName   string `json:"accountName"`
}

type VirtualAccount struct {
	ID            string                 `json:"id"`
	Reference     string                 `json:"reference"`
	Mode          string                 `json:"mode"`
	Status        string                 `json:"status"` // Pending, Active, Deallocated, Failed
	Currency      string                 `json:"currency"`
	AccountName   string                 `json:"accountName"`
	Customer      CustomerInput          `json:"customer"`
	Accounts      []VirtualAccountNumber `json:"accounts"`
	IdentityType  string                 `json:"identityType"`
	Gateway       string                 `json:"gateway"`
	FailureReason string                 `json:"failureReason"`
	CreatedAt     string                 `json:"createdAt"`
}

type Bank struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	LogoURL string `json:"logoUrl"`
}

type ResolvedAccount struct {
	BankCode      string `json:"bankCode"`
	AccountNumber string `json:"accountNumber"`
	AccountName   string `json:"accountName"`
	BankName      string `json:"bankName"`
}

type TransactionSender struct {
	AccountName   string `json:"accountName"`
	AccountNumber string `json:"accountNumber"`
	BankCode      string `json:"bankCode"`
	SessionID     string `json:"sessionId"`
}

type Transaction struct {
	ID               string             `json:"id"`
	Reference        string             `json:"reference"`
	Mode             string             `json:"mode"`
	Status           string             `json:"status"` // Succeeded, Pending, Failed, etc.
	Amount           int64              `json:"amount"`
	Currency         string             `json:"currency"`
	AmountPaid       int64              `json:"amountPaid"`
	Fee              int64              `json:"fee"`
	Source           string             `json:"source"`
	VirtualAccountID string             `json:"virtualAccountId"`
	PaidAt           string             `json:"paidAt"`
	CreatedAt        string             `json:"createdAt"`
	Sender           *TransactionSender `json:"sender"`
}

type PagedTransactions struct {
	Items      []Transaction `json:"items"`
	Page       int           `json:"page"`
	PageSize   int           `json:"pageSize"`
	TotalCount int           `json:"totalCount"`
}

type TransferRecipient struct {
	BankCode      string `json:"bankCode"`
	BankName      string `json:"bankName,omitempty"`
	AccountNumber string `json:"accountNumber"`
	AccountName   string `json:"accountName"`
}

type CreateTransferInput struct {
	Reference      string            `json:"reference"`
	Amount         int64             `json:"amount"`
	Currency       string            `json:"currency"`
	Recipient      TransferRecipient `json:"recipient"`
	Narration      string            `json:"narration,omitempty"`
	IdempotencyKey string            `json:"-"`
}

type Transfer struct {
	ID            string            `json:"id"`
	Reference     string            `json:"reference"`
	Status        string            `json:"status"` // Pending, Processing, Succeeded, Failed, Reversed
	Amount        int64             `json:"amount"`
	Currency      string            `json:"currency"`
	Fee           int64             `json:"fee"`
	Recipient     TransferRecipient `json:"recipient"`
	Narration     string            `json:"narration"`
	Gateway       string            `json:"gateway"`
	FailureReason string            `json:"failureReason"`
	CreatedAt     string            `json:"createdAt"`
	CompletedAt   string            `json:"completedAt"`
}

func (c *Client) CreateVirtualAccount(ctx context.Context, in CreateVirtualAccountInput) (VirtualAccount, error) {
	var out VirtualAccount
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" {
		idemKey = in.Reference
	}
	if err := c.doJSON(ctx, http.MethodPost, "/virtual-accounts", idemKey, in, &out); err != nil {
		return VirtualAccount{}, err
	}
	return out, nil
}

func (c *Client) GetVirtualAccount(ctx context.Context, reference string) (VirtualAccount, error) {
	var out VirtualAccount
	path := "/virtual-accounts/" + url.PathEscape(reference)
	if err := c.doJSON(ctx, http.MethodGet, path, "", nil, &out); err != nil {
		return VirtualAccount{}, err
	}
	return out, nil
}

func (c *Client) ListVirtualAccountTransactions(ctx context.Context, reference string, page, pageSize int) (PagedTransactions, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 25
	}
	var out PagedTransactions
	path := fmt.Sprintf("/virtual-accounts/%s/transactions?page=%d&pageSize=%d",
		url.PathEscape(reference), page, pageSize)
	if err := c.doJSON(ctx, http.MethodGet, path, "", nil, &out); err != nil {
		return PagedTransactions{}, err
	}
	return out, nil
}

func (c *Client) ListBanks(ctx context.Context, currency string) ([]Bank, error) {
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		cur = "NGN"
	}

	c.bankMu.RLock()
	cached, ok := c.bankCache[cur]
	c.bankMu.RUnlock()
	if ok && time.Now().Before(cached.expiresAt) {
		out := make([]Bank, len(cached.banks))
		copy(out, cached.banks)
		return out, nil
	}

	var out []Bank
	path := "/banks?currency=" + url.QueryEscape(cur)
	if err := c.doJSON(ctx, http.MethodGet, path, "", nil, &out); err != nil {
		return nil, err
	}

	c.bankMu.Lock()
	c.bankCache[cur] = cachedBanks{
		banks:     append([]Bank(nil), out...),
		expiresAt: time.Now().Add(24 * time.Hour),
	}
	c.bankMu.Unlock()
	return out, nil
}

func (c *Client) ResolveBankAccount(ctx context.Context, currency, bankCode, accountNumber string) (ResolvedAccount, error) {
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		cur = "NGN"
	}
	q := url.Values{}
	q.Set("currency", cur)
	q.Set("bankCode", strings.TrimSpace(bankCode))
	q.Set("accountNumber", strings.TrimSpace(accountNumber))
	var out ResolvedAccount
	if err := c.doJSON(ctx, http.MethodGet, "/banks/resolve?"+q.Encode(), "", nil, &out); err != nil {
		return ResolvedAccount{}, err
	}
	return out, nil
}

func (c *Client) CreateTransfer(ctx context.Context, in CreateTransferInput) (Transfer, error) {
	var out Transfer
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" {
		idemKey = in.Reference
	}
	if err := c.doJSON(ctx, http.MethodPost, "/transfers", idemKey, in, &out); err != nil {
		return Transfer{}, err
	}
	return out, nil
}

func (c *Client) GetTransfer(ctx context.Context, reference string) (Transfer, error) {
	var out Transfer
	path := "/transfers/" + url.PathEscape(reference)
	if err := c.doJSON(ctx, http.MethodGet, path, "", nil, &out); err != nil {
		return Transfer{}, err
	}
	return out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path, idempotencyKey string, reqBody any, dst any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal hepaid request: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("build hepaid request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		if len(idempotencyKey) > 255 {
			idempotencyKey = idempotencyKey[:255]
		}
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// Network errors and timeouts are ambiguous outcomes: never mark transfers failed.
		return fmt.Errorf("%w: %v", ErrAmbiguousOutcome, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("%w: read response: %v", ErrAmbiguousOutcome, err)
	}

	if resp.StatusCode >= 500 {
		code := "server_error"
		msg := "HePaid server error (" + strconv.Itoa(resp.StatusCode) + ")"
		var env envelope
		if json.Unmarshal(raw, &env) == nil && env.Error != nil && env.Error.Code != "" {
			code = env.Error.Code
			msg = env.Error.Message
		}
		return &APIError{HTTPStatus: resp.StatusCode, Code: code, Message: msg, Err: ErrAmbiguousOutcome}
	}

	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return fmt.Errorf("%w: invalid json response", ErrAmbiguousOutcome)
		}
		return fmt.Errorf("hepaid http %d: invalid error json", resp.StatusCode)
	}

	if !env.Success || resp.StatusCode >= 400 {
		code := "unknown_error"
		msg := "HePaid request failed"
		if env.Error != nil {
			if env.Error.Code != "" {
				code = env.Error.Code
			}
			if env.Error.Message != "" {
				msg = env.Error.Message
			}
		}
		return &APIError{
			HTTPStatus: resp.StatusCode,
			Code:       code,
			Message:    msg,
			Err:        mapHePaidCode(resp.StatusCode, code),
		}
	}

	if dst != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, dst); err != nil {
			return fmt.Errorf("decode hepaid data: %w", err)
		}
	}
	return nil
}

func mapHePaidCode(status int, code string) error {
	switch code {
	case "identity_required":
		return ErrIdentityRequired
	case "gateway_refused":
		return ErrGatewayRefused
	case "invalid_recipient":
		return ErrInvalidRecipient
	case "insufficient_balance":
		return ErrInsufficientBal
	case "duplicate_reference":
		return ErrDuplicateReference
	case "not_found":
		return ErrNotFound
	case "validation_failed":
		return ErrValidationFailed
	case "rate_limited", "idempotency_in_progress", "gateway_unavailable", "internal_error":
		return ErrTemporaryFailure
	}
	if status == http.StatusTooManyRequests {
		return ErrTemporaryFailure
	}
	if status >= 500 {
		return ErrAmbiguousOutcome
	}
	return errors.New("hepaid error: " + code)
}
