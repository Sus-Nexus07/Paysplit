package hepaid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

// ServiceAdapter adapts *hepaid.Client to the vendor-neutral service ports.
type ServiceAdapter struct {
	Client *Client
}

func NewServiceAdapter(client *Client) *ServiceAdapter {
	return &ServiceAdapter{Client: client}
}

func (a *ServiceAdapter) ProvisionVirtualAccount(ctx context.Context, in service.ProvisionVirtualAccountInput) (service.ProvisionedVirtualAccount, error) {
	idType := "Bvn"
	if strings.EqualFold(in.IdentityType, "nin") {
		idType = "Nin"
	}
	va, err := a.Client.CreateVirtualAccount(ctx, CreateVirtualAccountInput{
		Reference:      in.Reference,
		Customer:       CustomerInput{Email: in.Email, Name: in.FullName, ExternalID: in.UserID},
		AccountName:    in.AccountName,
		Currency:       in.Currency,
		Identity:       IdentityInput{Type: idType, Number: in.IdentityNumber},
		IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		return service.ProvisionedVirtualAccount{}, mapToDomainError(err)
	}

	out := service.ProvisionedVirtualAccount{
		ProviderReference: va.Reference,
		Status:            normalizeVAStatus(va.Status),
		AccountName:       va.AccountName,
		FailureReason:     va.FailureReason,
	}
	if len(va.Accounts) > 0 {
		out.BankName = va.Accounts[0].BankName
		out.BankCode = va.Accounts[0].BankCode
		out.AccountNumber = va.Accounts[0].AccountNumber
		if va.Accounts[0].AccountName != "" {
			out.AccountName = va.Accounts[0].AccountName
		}
		out.Accounts = make([]domain.VirtualAccountBank, 0, len(va.Accounts))
		for _, a := range va.Accounts {
			out.Accounts = append(out.Accounts, domain.VirtualAccountBank{
				BankCode:      a.BankCode,
				BankName:      a.BankName,
				AccountNumber: a.AccountNumber,
				AccountName:   a.AccountName,
			})
		}
	}
	return out, nil
}

func (a *ServiceAdapter) ListVirtualAccountCredits(ctx context.Context, accountRef string, page, pageSize int) ([]service.ProviderCredit, int, error) {
	res, err := a.Client.ListVirtualAccountTransactions(ctx, accountRef, page, pageSize)
	if err != nil {
		return nil, 0, mapToDomainError(err)
	}
	credits := make([]service.ProviderCredit, 0, len(res.Items))
	for _, tx := range res.Items {
		paidAt := parseISO8601(tx.PaidAt)
		if paidAt.IsZero() {
			paidAt = parseISO8601(tx.CreatedAt)
		}
		amt := tx.AmountPaid
		if amt <= 0 {
			amt = tx.Amount
		}
		raw, _ := json.Marshal(tx)
		credits = append(credits, service.ProviderCredit{
			ProviderReference: tx.Reference,
			Status:            normalizeCreditStatus(tx.Status),
			AmountKobo:        domain.Kobo(amt),
			FeeKobo:           domain.Kobo(tx.Fee),
			PaidAt:            paidAt,
			RawPayload:        raw,
		})
	}
	return credits, res.TotalCount, nil
}

func (a *ServiceAdapter) CreateTransfer(ctx context.Context, in service.ProviderTransferInput) (service.ProviderTransferResult, error) {
	tr, err := a.Client.CreateTransfer(ctx, CreateTransferInput{
		Reference: in.Reference,
		Amount:    int64(in.AmountKobo),
		Currency:  in.Currency,
		Recipient: TransferRecipient{
			BankCode:      in.BankCode,
			AccountNumber: in.AccountNumber,
			AccountName:   in.AccountName,
		},
		Narration:      in.Narration,
		IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		return service.ProviderTransferResult{}, mapToDomainError(err)
	}
	return service.ProviderTransferResult{
		ProviderReference: tr.ID,
		Status:            normalizeTransferStatus(tr.Status),
		FeeKobo:           domain.Kobo(tr.Fee),
		FailureReason:     tr.FailureReason,
	}, nil
}

func (a *ServiceAdapter) GetTransfer(ctx context.Context, reference string) (service.ProviderTransferResult, error) {
	tr, err := a.Client.GetTransfer(ctx, reference)
	if err != nil {
		return service.ProviderTransferResult{}, mapToDomainError(err)
	}
	return service.ProviderTransferResult{
		ProviderReference: tr.ID,
		Status:            normalizeTransferStatus(tr.Status),
		FeeKobo:           domain.Kobo(tr.Fee),
		FailureReason:     tr.FailureReason,
	}, nil
}

func (a *ServiceAdapter) LookupAccountName(ctx context.Context, countryCode, bankCode, accountNumber string) (string, error) {
	if !strings.EqualFold(strings.TrimSpace(countryCode), "NG") && strings.TrimSpace(countryCode) != "" {
		return "", fmt.Errorf("%w: unsupported country %s", domain.ErrInvalidRule, countryCode)
	}
	res, err := a.Client.ResolveBankAccount(ctx, "NGN", bankCode, accountNumber)
	if err != nil {
		return "", mapToDomainError(err)
	}
	return res.AccountName, nil
}

func (a *ServiceAdapter) ListBanks(ctx context.Context, currency string) ([]service.BankInfo, error) {
	banks, err := a.Client.ListBanks(ctx, currency)
	if err != nil {
		return nil, mapToDomainError(err)
	}
	out := make([]service.BankInfo, 0, len(banks))
	for _, b := range banks {
		out = append(out, service.BankInfo{
			Code:    b.Code,
			Name:    b.Name,
			LogoURL: b.LogoURL,
		})
	}
	return out, nil
}

// ParseServiceWebhookEvent parses a raw HePaid webhook body into service.ParsedWebhookEvent.
func ParseServiceWebhookEvent(rawBody []byte) (service.ParsedWebhookEvent, error) {
	env, err := ParseWebhookEnvelope(rawBody)
	if err != nil {
		return service.ParsedWebhookEvent{}, err
	}
	out := service.ParsedWebhookEvent{
		EventID:    env.ID,
		EventType:  env.Type,
		RawPayload: rawBody,
	}

	switch env.Type {
	case "virtual_account.credited":
		var payload VirtualAccountCreditedData
		if err := json.Unmarshal(env.Data, &payload); err != nil {
			return service.ParsedWebhookEvent{}, fmt.Errorf("decode virtual_account.credited: %w", err)
		}
		amt := payload.Transaction.AmountPaid
		if amt <= 0 {
			amt = payload.Transaction.Amount
		}
		paidAt := parseISO8601(payload.Transaction.PaidAt)
		if paidAt.IsZero() {
			paidAt = parseISO8601(payload.Transaction.CreatedAt)
		}
		out.AccountRef = payload.VirtualAccount.Reference
		out.ProviderReference = payload.Transaction.Reference
		out.Status = normalizeCreditStatus(payload.Transaction.Status)
		out.AmountKobo = domain.Kobo(amt)
		out.FeeKobo = domain.Kobo(payload.Transaction.Fee)
		out.PaidAt = paidAt

	case "transfer.succeeded", "transfer.failed", "transfer.reversed":
		var tr Transfer
		if err := json.Unmarshal(env.Data, &tr); err != nil {
			return service.ParsedWebhookEvent{}, fmt.Errorf("decode %s: %w", env.Type, err)
		}
		out.TransferReference = tr.Reference
		out.ProviderReference = tr.ID
		out.Status = normalizeTransferStatus(tr.Status)
		out.AmountKobo = domain.Kobo(tr.Amount)
		out.FeeKobo = domain.Kobo(tr.Fee)
		out.FailureReason = tr.FailureReason
	}

	return out, nil
}

func normalizeVAStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "active":
		return "active"
	case "pending":
		return "pending"
	case "failed":
		return "failed"
	default:
		return "pending"
	}
}

func normalizeCreditStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "succeeded":
		return "confirmed"
	case "failed":
		return "failed"
	default:
		return "pending"
	}
}

func normalizeTransferStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "succeeded":
		return "success"
	case "failed":
		return "failed"
	case "reversed":
		return "reversed"
	case "processing":
		return "processing"
	default:
		return "pending"
	}
}

func mapToDomainError(err error) error {
	switch {
	case errors.Is(err, ErrIdentityRequired):
		return domain.ErrIdentityRequired
	case errors.Is(err, ErrGatewayRefused):
		return domain.ErrGatewayRefused
	case errors.Is(err, ErrInvalidRecipient):
		return domain.ErrInvalidRecipient
	case errors.Is(err, ErrInsufficientBal):
		return domain.ErrInsufficientFunds
	case errors.Is(err, ErrNotFound):
		return domain.ErrNotFound
	case errors.Is(err, ErrAmbiguousOutcome):
		return domain.ErrAmbiguousOutcome
	case errors.Is(err, ErrTemporaryFailure):
		return domain.ErrTemporaryFailure
	case errors.Is(err, ErrNotConfigured):
		return domain.ErrProviderNotConfigured
	case errors.Is(err, ErrValidationFailed):
		return fmt.Errorf("%w: %v", domain.ErrInvalidRule, err)
	default:
		return err
	}
}

func parseISO8601(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC()
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC()
	}
	return time.Time{}
}
