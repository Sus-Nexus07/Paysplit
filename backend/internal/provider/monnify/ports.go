package monnify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

const bankCacheTTL = 15 * time.Minute

// ServiceAdapter adapts *monnify.Client to the vendor-neutral service ports.
type ServiceAdapter struct {
	Client *Client

	bankMu       sync.RWMutex
	cachedBanks  []service.BankInfo
	banksFetched time.Time
}

func NewServiceAdapter(client *Client) *ServiceAdapter {
	return &ServiceAdapter{Client: client}
}

func (a *ServiceAdapter) ProvisionVirtualAccount(ctx context.Context, in service.ProvisionVirtualAccountInput) (service.ProvisionedVirtualAccount, error) {
	req := CreateReservedAccountRequest{
		AccountReference:     in.Reference,
		AccountName:          in.AccountName,
		CurrencyCode:         in.Currency,
		CustomerEmail:        in.Email,
		CustomerName:         in.FullName,
		GetAllAvailableBanks: true,
	}
	if strings.EqualFold(in.IdentityType, "nin") {
		req.NIN = in.IdentityNumber
	} else {
		req.BVN = in.IdentityNumber
	}

	res, err := a.Client.CreateReservedAccount(ctx, req)
	if err != nil {
		return service.ProvisionedVirtualAccount{}, mapToDomainError(err)
	}

	out := service.ProvisionedVirtualAccount{
		ProviderReference: res.AccountReference,
		Status:            normalizeReservedAccountStatus(res.Status),
		AccountName:       res.AccountName,
	}
	if len(res.Accounts) > 0 {
		out.BankName = res.Accounts[0].BankName
		out.BankCode = res.Accounts[0].BankCode
		out.AccountNumber = res.Accounts[0].AccountNumber
		if res.Accounts[0].AccountName != "" {
			out.AccountName = res.Accounts[0].AccountName
		}
		out.Accounts = make([]domain.VirtualAccountBank, 0, len(res.Accounts))
		for _, acc := range res.Accounts {
			out.Accounts = append(out.Accounts, domain.VirtualAccountBank{
				BankCode:      acc.BankCode,
				BankName:      acc.BankName,
				AccountNumber: acc.AccountNumber,
				AccountName:   acc.AccountName,
			})
		}
	}
	return out, nil
}

func (a *ServiceAdapter) ListVirtualAccountCredits(ctx context.Context, accountRef string, page, pageSize int) ([]service.ProviderCredit, int, error) {
	// Service passes 1-based page; Monnify's reserved-accounts/transactions uses 0-based page.
	zeroBased := page - 1
	if zeroBased < 0 {
		zeroBased = 0
	}
	res, err := a.Client.ListReservedAccountTransactions(ctx, accountRef, zeroBased, pageSize)
	if err != nil {
		return nil, 0, mapToDomainError(err)
	}

	credits := make([]service.ProviderCredit, 0, len(res.Content))
	for _, tx := range res.Content {
		amtNum := tx.AmountPaid
		if strings.TrimSpace(amtNum.String()) == "" {
			amtNum = tx.Amount
		}
		amtKobo, err := ParseNairaNumberToKobo(amtNum)
		if err != nil || amtKobo <= 0 {
			continue
		}
		feeKobo, _ := ParseNairaNumberToKobo(tx.Fee)
		paidAt := parseMonnifyTime(tx.PaidOn)
		if paidAt.IsZero() {
			paidAt = parseMonnifyTime(tx.CompletedOn)
		}
		if paidAt.IsZero() {
			paidAt = parseMonnifyTime(tx.CreatedOn)
		}
		raw, _ := json.Marshal(tx)
		ref := tx.TransactionReference
		if ref == "" {
			ref = tx.PaymentReference
		}
		credits = append(credits, service.ProviderCredit{
			ProviderReference: ref,
			Status:            normalizeCreditStatus(tx.PaymentStatus),
			AmountKobo:        amtKobo,
			FeeKobo:           feeKobo,
			PaidAt:            paidAt,
			RawPayload:        raw,
		})
	}
	return credits, res.TotalElements, nil
}

func (a *ServiceAdapter) CreateTransfer(ctx context.Context, in service.ProviderTransferInput) (service.ProviderTransferResult, error) {
	amtJSON, err := FormatKoboToNairaJSON(in.AmountKobo)
	if err != nil {
		return service.ProviderTransferResult{}, fmt.Errorf("%w: %v", domain.ErrInvalidAmount, err)
	}
	ref := in.Reference
	if ref == "" {
		ref = in.TransferID
	}

	res, err := a.Client.InitiateSingleTransfer(ctx, SingleTransferRequest{
		Amount:                   amtJSON,
		Reference:                ref,
		Narration:                in.Narration,
		DestinationBankCode:      in.BankCode,
		DestinationAccountNumber: in.AccountNumber,
		DestinationAccountName:   in.AccountName,
		Currency:                 in.Currency,
	})
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			// D07 (duplicate destination+amount within 2m), D05 (duplicate reference), or 99 (requery):
			// Never retry blindly; treat as ambiguous so orchestrator queries GetTransfer first.
			if apiErr.ResponseCode == "D07" || apiErr.ResponseCode == "D05" || apiErr.ResponseCode == "99" || apiErr.Ambiguous {
				return service.ProviderTransferResult{}, fmt.Errorf("%w: %v", domain.ErrAmbiguousOutcome, apiErr)
			}
		}
		return service.ProviderTransferResult{}, mapToDomainError(err)
	}
	return mapTransferResponse(res), nil
}

func (a *ServiceAdapter) GetTransfer(ctx context.Context, reference string) (service.ProviderTransferResult, error) {
	res, err := a.Client.GetSingleTransferSummary(ctx, reference)
	if err != nil {
		return service.ProviderTransferResult{}, mapToDomainError(err)
	}
	return mapTransferResponse(res), nil
}

func (a *ServiceAdapter) ListBanks(ctx context.Context, _ string) ([]service.BankInfo, error) {
	a.bankMu.RLock()
	if len(a.cachedBanks) > 0 && time.Since(a.banksFetched) < bankCacheTTL {
		out := make([]service.BankInfo, len(a.cachedBanks))
		copy(out, a.cachedBanks)
		a.bankMu.RUnlock()
		return out, nil
	}
	a.bankMu.RUnlock()

	banks, err := a.Client.ListBanks(ctx)
	if err != nil {
		return nil, mapToDomainError(err)
	}
	out := make([]service.BankInfo, 0, len(banks))
	for _, b := range banks {
		out = append(out, service.BankInfo{Code: b.Code, Name: b.Name})
	}
	a.bankMu.Lock()
	a.cachedBanks = make([]service.BankInfo, len(out))
	copy(a.cachedBanks, out)
	a.banksFetched = time.Now()
	a.bankMu.Unlock()
	return out, nil
}

func (a *ServiceAdapter) LookupAccountName(ctx context.Context, _, bankCode, accountNumber string) (string, error) {
	res, err := a.Client.ValidateBankAccount(ctx, accountNumber, bankCode)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			msg := strings.ToLower(apiErr.ResponseMessage)
			if !apiErr.Ambiguous && !apiErr.Temporary &&
				(apiErr.HTTPStatus == 404 || apiErr.ResponseCode == "D03" ||
					(apiErr.HTTPStatus == 400 && (strings.Contains(msg, "account") || strings.Contains(msg, "bank") || strings.Contains(msg, "invalid")))) {
				return "", fmt.Errorf("%w: invalid recipient bank account", domain.ErrInvalidRecipient)
			}
		}
		mapped := mapToDomainError(err)
		if errors.Is(mapped, domain.ErrInvalidRecipient) {
			return "", mapped
		}
		return "", fmt.Errorf("%w: %v", domain.ErrBeneficiaryLookupUnavailable, err)
	}
	if strings.TrimSpace(res.AccountName) == "" {
		return "", fmt.Errorf("%w: could not resolve recipient account name", domain.ErrInvalidRecipient)
	}
	return res.AccountName, nil
}

func mapTransferResponse(res SingleTransferResponse) service.ProviderTransferResult {
	feeNum := res.Fee
	if strings.TrimSpace(feeNum.String()) == "" {
		feeNum = res.TotalFee
	}
	feeKobo, _ := ParseNairaNumberToKobo(feeNum)
	normStatus, subStatus, reason := normalizeTransferStatus(res.Status, res.TransactionDescription)
	return service.ProviderTransferResult{
		ProviderReference: res.TransactionReference,
		Status:            normStatus,
		SubStatus:         subStatus,
		FeeKobo:           feeKobo,
		FailureReason:     reason,
	}
}

func normalizeReservedAccountStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "ACTIVE":
		return "active"
	case "FAILED", "INACTIVE", "SUSPENDED":
		return "failed"
	default:
		return "pending"
	}
}

func normalizeCreditStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "PAID", "OVERPAID":
		return "confirmed"
	case "FAILED", "REVERSED", "EXPIRED":
		return "failed"
	default:
		return "pending"
	}
}

func normalizeTransferStatus(raw, desc string) (status, subStatus, reason string) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "SUCCESS", "COMPLETED":
		return "success", "", ""
	case "FAILED", "EXPIRED":
		return "failed", "", desc
	case "REVERSED":
		return "reversed", "", desc
	case "PENDING_AUTHORIZATION":
		r := desc
		if r == "" {
			r = "Transfer requires OTP authorization in Monnify"
		}
		return "pending", "awaiting_authorization", r
	case "OTP_EMAIL_DISPATCH_FAILED":
		r := desc
		if r == "" {
			r = "OTP email dispatch failed in Monnify; awaiting authorization"
		}
		return "pending", "awaiting_authorization", r
	default:
		return "processing", "", desc
	}
}

func mapToDomainError(err error) error {
	if err == nil {
		return nil
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	if apiErr.Ambiguous {
		return fmt.Errorf("%w: %v", domain.ErrAmbiguousOutcome, apiErr)
	}
	if apiErr.Temporary {
		return fmt.Errorf("%w: %v", domain.ErrTemporaryFailure, apiErr)
	}
	msg := strings.ToLower(apiErr.ResponseMessage)
	switch {
	case strings.Contains(msg, "11 digits") || strings.Contains(msg, "bvn") || strings.Contains(msg, "nin"):
		return fmt.Errorf("%w: invalid identity details", domain.ErrIdentityRequired)
	case apiErr.ResponseCode == "R42" || strings.Contains(msg, "contract code") || strings.Contains(msg, "reserve"):
		return fmt.Errorf("%w: provider refused virtual account creation", domain.ErrGatewayRefused)
	case apiErr.ResponseCode == "D03" || apiErr.HTTPStatus == 404 || strings.Contains(msg, "account number"):
		return fmt.Errorf("%w: invalid recipient bank account", domain.ErrInvalidRecipient)
	case apiErr.ResponseCode == "D01" || apiErr.ResponseCode == "D04":
		return fmt.Errorf("%w: %s", domain.ErrGatewayRefused, apiErr.ResponseMessage)
	default:
		return apiErr
	}
}

func parseMonnifyTime(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000-0700",
		"2006-01-02T15:04:05.000+0000",
		"02/01/2006 3:04:05 PM",
		"2006-01-02 15:04:05.0",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
