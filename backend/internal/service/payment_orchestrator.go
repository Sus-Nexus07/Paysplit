package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

type PaymentOrchestrator struct {
	store         repository.PaySplitStore
	payCycleSvc   *PayCycleService
	limits        TierLimitsConfig
	providerName  string
	provisioner   SalaryAccountProvisionPort
	creditPoller  CreditPollingPort
	transferExec  TransferExecutionPort
	accountLookup AccountLookupPort
	bankDir       BankDirectoryPort
	emailSender   EmailSenderPort
	logger        *slog.Logger
	webhookParser func(rawBody []byte) (ParsedWebhookEvent, error)
}

type PaymentOrchestratorDeps struct {
	Store         repository.PaySplitStore
	PayCycleSvc   *PayCycleService
	Limits        TierLimitsConfig
	ProviderName  string
	Provisioner   SalaryAccountProvisionPort
	CreditPoller  CreditPollingPort
	TransferExec  TransferExecutionPort
	AccountLookup AccountLookupPort
	BankDir       BankDirectoryPort
	EmailSender   EmailSenderPort
	Logger        *slog.Logger
	WebhookParser func(rawBody []byte) (ParsedWebhookEvent, error)
}

func NewPaymentOrchestrator(deps PaymentOrchestratorDeps) *PaymentOrchestrator {
	name := strings.TrimSpace(deps.ProviderName)
	if name == "" {
		name = "gateway"
	}
	return &PaymentOrchestrator{
		store:         deps.Store,
		payCycleSvc:   deps.PayCycleSvc,
		limits:        deps.Limits,
		providerName:  name,
		provisioner:   deps.Provisioner,
		creditPoller:  deps.CreditPoller,
		transferExec:  deps.TransferExec,
		accountLookup: deps.AccountLookup,
		bankDir:       deps.BankDir,
		emailSender:   deps.EmailSender,
		logger:        deps.Logger,
		webhookParser: deps.WebhookParser,
	}
}

func (o *PaymentOrchestrator) ProvisionSalaryAccount(ctx context.Context, userID, idType, idNumber string) (domain.CollectionAccount, error) {
	idType = strings.ToLower(strings.TrimSpace(idType))
	idNumber = strings.TrimSpace(idNumber)
	if idType != "bvn" && idType != "nin" {
		return domain.CollectionAccount{}, fmt.Errorf("%w: identity_type must be 'bvn' or 'nin'", domain.ErrInvalidRule)
	}
	if !isElevenDigits(idNumber) {
		return domain.CollectionAccount{}, fmt.Errorf("%w: identity_number must be exactly 11 digits", domain.ErrInvalidRule)
	}
	if o.provisioner == nil {
		return domain.CollectionAccount{}, domain.ErrProviderNotConfigured
	}

	var profile domain.Profile
	var existing *domain.CollectionAccount
	err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
		p, err := tx.GetProfile(ctx, userID)
		if err != nil {
			return err
		}
		if err := CheckFinancialEligibility(p, ActionSalaryAccount, 0, o.limits); err != nil {
			return err
		}
		profile = p
		if ca, err := tx.GetCollectionAccount(ctx, userID); err == nil {
			if ca.Status == "active" || ca.Status == "pending" {
				existing = &ca
			}
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return nil
	})
	if err != nil {
		return domain.CollectionAccount{}, err
	}
	if existing != nil {
		return *existing, nil
	}

	ref := "va_" + userID
	acctName := strings.TrimSpace(profile.FullName)
	if acctName == "" {
		acctName = profile.Email
	}
	acctName = "PaySplit - " + acctName

	// Call provider OUTSIDE any DB transaction; idNumber stays in memory only.
	res, err := o.provisioner.ProvisionVirtualAccount(ctx, ProvisionVirtualAccountInput{
		UserID:         userID,
		Email:          profile.Email,
		FullName:       profile.FullName,
		Reference:      ref,
		AccountName:    acctName,
		Currency:       "NGN",
		IdentityType:   idType,
		IdentityNumber: idNumber,
		IdempotencyKey: "va:" + userID,
	})
	if err != nil {
		return domain.CollectionAccount{}, err
	}

	status := res.Status
	if status == "" {
		status = "active"
	}
	provRef := res.ProviderReference
	if provRef == "" {
		provRef = ref
	}

	var saved domain.CollectionAccount
	err = o.store.WithTx(ctx, func(tx repository.TxStore) error {
		ca, err := tx.UpsertCollectionAccount(ctx, domain.CollectionAccount{
			UserID:            userID,
			Provider:          o.providerName,
			AccountNumber:     res.AccountNumber,
			BankName:          res.BankName,
			BankCode:          res.BankCode,
			AccountName:       res.AccountName,
			ProviderReference: provRef,
			Status:            status,
			Accounts:          res.Accounts,
		})
		if err != nil {
			return err
		}
		saved = ca
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       userID,
			ActorType:    "user",
			Action:       "salary_account_provisioned",
			ResourceType: "collection_account",
			ResourceID:   ca.ID,
			Metadata:     map[string]any{"status": ca.Status, "bank_name": ca.BankName},
		})
	})
	return saved, err
}

func (o *PaymentOrchestrator) GetMySalaryAccount(ctx context.Context, userID string) (domain.CollectionAccount, error) {
	var ca domain.CollectionAccount
	err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
		c, err := tx.GetCollectionAccount(ctx, userID)
		if err != nil {
			return err
		}
		ca = c
		return nil
	})
	return ca, err
}

func (o *PaymentOrchestrator) ListBanks(ctx context.Context, currency string) ([]BankInfo, error) {
	if o.bankDir == nil {
		return nil, domain.ErrProviderNotConfigured
	}
	return o.bankDir.ListBanks(ctx, currency)
}

func (o *PaymentOrchestrator) RecordIncomingCredit(
	ctx context.Context,
	provider, accountRef, providerRef string,
	amountKobo domain.Kobo,
	feeKobo domain.Kobo,
	status string,
	paidAt time.Time,
	rawPayload []byte,
) error {
	if strings.TrimSpace(providerRef) == "" || amountKobo <= 0 {
		return nil
	}
	if paidAt.IsZero() {
		paidAt = time.Now().UTC()
	}

	var paymentID string
	var userID string
	var effectiveFee domain.Kobo
	var shouldSplit bool

	err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
		ca, err := tx.GetCollectionAccountByProviderRef(ctx, provider, accountRef)
		if err != nil {
			return err
		}
		userID = ca.UserID

		existing, err := tx.GetIncomingPaymentByProviderRef(ctx, provider, providerRef)
		if err == nil {
			paymentID = existing.ID
			effectiveFee = existing.FeeKobo
			if effectiveFee == 0 && feeKobo > 0 {
				effectiveFee = feeKobo
			}
			if existing.Status == "pending" && status == "confirmed" {
				if err := tx.ConfirmPendingIncomingPayment(ctx, existing.ID, paidAt, rawPayload); err != nil {
					return err
				}
				shouldSplit = true
			}
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		paymentID = generateServiceID("inc")
		effectiveFee = feeKobo
		var confirmedAt *time.Time
		if status == "confirmed" {
			t := paidAt
			confirmedAt = &t
			shouldSplit = true
		} else if status == "" {
			status = "pending"
		}

		return tx.SaveIncomingPayment(ctx, domain.IncomingPayment{
			ID:                  paymentID,
			UserID:              ca.UserID,
			CollectionAccountID: ca.ID,
			Provider:            provider,
			ProviderReference:   providerRef,
			AmountKobo:          amountKobo,
			FeeKobo:             feeKobo,
			Currency:            "NGN",
			Status:              status,
			ConfirmedAt:         confirmedAt,
			CreatedAt:           time.Now().UTC(),
		})
	})
	if err != nil {
		return err
	}

	if shouldSplit {
		if _, err := o.payCycleSvc.ProcessIncomingSalary(ctx, ProcessSalaryInput{
			UserID:            userID,
			IncomingPaymentID: paymentID,
			IdempotencyKey:    "auto:" + paymentID,
			TriggerType:       domain.TriggerAutomatic,
		}); err != nil {
			return err
		}
		if effectiveFee > 0 {
			if err := o.bookProviderFee(ctx, userID, "credit_fee:"+paymentID, providerRef, "Organization provider fee for incoming credit", domain.LedgerExternalClearing, effectiveFee); err != nil {
				return err
			}
		}
		DispatchEmail(ctx, o.store, o.emailSender, o.logger, userID,
			"salary:"+paymentID, "salary_received",
			"PaySplit: Salary deposit confirmed",
			"Your salary deposit has been confirmed",
			[]string{
				"Amount: NGN " + FormatKoboAsNaira(amountKobo),
				"Reference: " + providerRef,
			},
			false,
		)
	}
	return nil
}

func (o *PaymentOrchestrator) ApplyTransferOutcome(
	ctx context.Context,
	provider, transferRef, outcomeStatus, providerRef string,
	feeKobo domain.Kobo,
	failureReason string,
) error {
	return o.ApplyTransferOutcomeWithSubStatus(ctx, provider, transferRef, outcomeStatus, "", providerRef, feeKobo, failureReason)
}

func (o *PaymentOrchestrator) ApplyTransferOutcomeWithSubStatus(
	ctx context.Context,
	provider, transferRef, outcomeStatus, subStatus, providerRef string,
	feeKobo domain.Kobo,
	failureReason string,
) error {
	var tr domain.Transfer
	err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
		t, err := tx.GetTransfer(ctx, transferRef)
		if err == nil {
			tr = t
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) || providerRef == "" {
			return err
		}
		t2, err := tx.GetTransferByProviderRef(ctx, provider, providerRef)
		if err != nil {
			return err
		}
		tr = t2
		return nil
	})
	if err != nil {
		return err
	}

	// Never regress final states.
	switch tr.Status {
	case domain.TransferFailed, domain.TransferReversed:
		return nil
	case domain.TransferSuccess:
		if outcomeStatus == "reversed" {
			return o.payCycleSvc.ReverseTransfer(ctx, tr.ID, failureReason)
		}
		return nil
	}

	if providerRef != "" || feeKobo > 0 {
		_ = o.store.WithTx(ctx, func(tx repository.TxStore) error {
			cur, err := tx.GetTransfer(ctx, tr.ID)
			if err != nil {
				return err
			}
			if providerRef != "" {
				cur.ProviderReference = providerRef
			}
			if feeKobo > 0 {
				cur.FeeKobo = feeKobo
			}
			return tx.UpdateTransfer(ctx, cur)
		})
	}

	switch outcomeStatus {
	case "success":
		if err := o.payCycleSvc.CompleteTransfer(ctx, tr.ID, providerRef); err != nil {
			return err
		}
		effectiveFee := feeKobo
		if effectiveFee == 0 {
			effectiveFee = tr.FeeKobo
		}
		if effectiveFee > 0 {
			if err := o.bookProviderFee(ctx, tr.UserID, "transfer_fee:"+tr.ID, tr.ID, "Organization provider fee for transfer", domain.LedgerExternalPayout, effectiveFee); err != nil {
				return err
			}
		}
		DispatchEmail(ctx, o.store, o.emailSender, o.logger, tr.UserID,
			"transfer_success:"+tr.ID, "disbursement_receipt",
			"PaySplit: Disbursement receipt",
			"Your scheduled disbursement succeeded",
			[]string{
				"Amount: NGN " + FormatKoboAsNaira(tr.AmountKobo),
				"Reference: " + tr.ID,
			},
			false,
		)
		return nil
	case "failed":
		if err := o.payCycleSvc.FailTransfer(ctx, tr.ID, failureReason); err != nil {
			return err
		}
		DispatchEmail(ctx, o.store, o.emailSender, o.logger, tr.UserID,
			"transfer_failed:"+tr.ID, "failed_transfer_alert",
			"PaySplit: Transfer failed — funds released",
			"A scheduled transfer failed and funds were returned to your main account",
			[]string{
				"Amount: NGN " + FormatKoboAsNaira(tr.AmountKobo),
				"Reference: " + tr.ID,
				"Reason: " + failureReason,
			},
			true,
		)
		return nil
	case "reversed":
		// If we never saw success before reversed arrived, mark success first then reverse so ledger stays consistent.
		if err := o.payCycleSvc.CompleteTransfer(ctx, tr.ID, providerRef); err != nil {
			return err
		}
		if err := o.payCycleSvc.ReverseTransfer(ctx, tr.ID, failureReason); err != nil {
			return err
		}
		DispatchEmail(ctx, o.store, o.emailSender, o.logger, tr.UserID,
			"transfer_reversed:"+tr.ID, "failed_transfer_alert",
			"PaySplit: Transfer reversed — funds returned",
			"A transfer was reversed by the receiving bank and funds were returned to your main account",
			[]string{
				"Amount: NGN " + FormatKoboAsNaira(tr.AmountKobo),
				"Reference: " + tr.ID,
			},
			true,
		)
		return nil
	case "pending":
		if subStatus == "awaiting_authorization" {
			return o.store.WithTx(ctx, func(tx repository.TxStore) error {
				cur, err := tx.GetTransfer(ctx, tr.ID)
				if err != nil {
					return err
				}
				if cur.Status == domain.TransferSuccess || cur.Status == domain.TransferFailed || cur.Status == domain.TransferReversed {
					return nil
				}
				cur.Status = domain.TransferPending
				cur.SubStatus = "awaiting_authorization"
				cur.NextRetryAt = nil
				if failureReason != "" {
					cur.FailureReason = failureReason
				}
				return tx.UpdateTransfer(ctx, cur)
			})
		}
	case "processing":
		return o.store.WithTx(ctx, func(tx repository.TxStore) error {
			cur, err := tx.GetTransfer(ctx, tr.ID)
			if err != nil {
				return err
			}
			if cur.Status == domain.TransferPending {
				cur.Status = domain.TransferProcessing
				return tx.UpdateTransfer(ctx, cur)
			}
			return nil
		})
	}
	return nil
}

func (o *PaymentOrchestrator) IngestAndProcessWebhookEvent(
	ctx context.Context,
	provider, eventID, eventType string,
	sigValid bool,
	rawPayload []byte,
	parsed ParsedWebhookEvent,
) (duplicate bool, err error) {
	var inserted bool
	err = o.store.WithTx(ctx, func(tx repository.TxStore) error {
		ins, err := tx.InsertWebhookEvent(ctx, domain.WebhookEvent{
			Provider:       provider,
			EventID:        eventID,
			EventType:      eventType,
			SignatureValid: sigValid,
			Payload:        rawPayload,
			Status:         "received",
		})
		if err != nil {
			return err
		}
		inserted = ins
		return nil
	})
	if err != nil {
		return false, err
	}
	if !inserted {
		return true, nil
	}

	return false, o.processParsedWebhookEvent(ctx, provider, parsed)
}

func (o *PaymentOrchestrator) processParsedWebhookEvent(ctx context.Context, provider string, ev ParsedWebhookEvent) error {
	var procErr error
	status := "processed"

	switch ev.EventType {
	case "virtual_account.credited":
		procErr = o.RecordIncomingCredit(ctx, provider, ev.AccountRef, ev.ProviderReference, ev.AmountKobo, ev.FeeKobo, ev.Status, ev.PaidAt, ev.RawPayload)
	case "transfer.succeeded":
		procErr = o.ApplyTransferOutcome(ctx, provider, ev.TransferReference, "success", ev.ProviderReference, ev.FeeKobo, "")
	case "transfer.failed":
		procErr = o.ApplyTransferOutcome(ctx, provider, ev.TransferReference, "failed", ev.ProviderReference, ev.FeeKobo, ev.FailureReason)
	case "transfer.reversed":
		procErr = o.ApplyTransferOutcome(ctx, provider, ev.TransferReference, "reversed", ev.ProviderReference, ev.FeeKobo, ev.FailureReason)
	default:
		status = "ignored"
	}

	errMsg := ""
	if procErr != nil {
		status = "failed"
		errMsg = procErr.Error()
	}
	_ = o.store.WithTx(ctx, func(tx repository.TxStore) error {
		return tx.UpdateWebhookEventStatus(ctx, provider, ev.EventID, status, errMsg)
	})
	return procErr
}

func (o *PaymentOrchestrator) ProcessPendingTransfers(ctx context.Context, limit int) (int, error) {
	if o.transferExec == nil {
		return 0, nil
	}

	var claimed []domain.Transfer
	err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
		rows, err := tx.ClaimPendingTransfers(ctx, limit)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, tr := range rows {
			tr.Status = domain.TransferProcessing
			tr.AttemptCount++
			if tr.InitiatedAt == nil {
				tr.InitiatedAt = &now
			}
			if err := tx.UpdateTransfer(ctx, tr); err != nil {
				return err
			}
			claimed = append(claimed, tr)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	submitted := 0
	for _, tr := range claimed {
		submitted++
		var profile domain.Profile
		var ben domain.Beneficiary
		if err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
			p, err := tx.GetProfile(ctx, tr.UserID)
			if err != nil {
				return err
			}
			b, err := tx.GetBeneficiaryByID(ctx, tr.UserID, tr.BeneficiaryID)
			if err != nil {
				return err
			}
			profile = p
			ben = b
			return nil
		}); err != nil {
			o.recordAttempt(ctx, tr, "failed", "", 0, "lookup_failed", err.Error())
			continue
		}

		if err := CheckFinancialEligibility(profile, ActionTransfer, tr.AmountKobo, o.limits); err != nil {
			o.recordAttempt(ctx, tr, "failed", "", 0, "kyc_ineligible", err.Error())
			_ = o.payCycleSvc.FailTransfer(ctx, tr.ID, err.Error())
			continue
		}

		accountName := strings.TrimSpace(ben.AccountName)
		if o.accountLookup != nil {
			resolvedName, err := o.accountLookup.LookupAccountName(ctx, profile.Country, ben.BankCode, ben.AccountNumber)
			if err != nil {
				if errors.Is(err, domain.ErrInvalidRecipient) {
					o.recordAttempt(ctx, tr, "failed", "", 0, "invalid_recipient", err.Error())
					_ = o.payCycleSvc.FailTransfer(ctx, tr.ID, "invalid recipient account")
					continue
				}
				o.scheduleRetry(ctx, tr, "name_enquiry_error", err.Error())
				continue
			}
			accountName = resolvedName
		}

		res, err := o.transferExec.CreateTransfer(ctx, ProviderTransferInput{
			TransferID:     tr.ID,
			Reference:      tr.ID,
			IdempotencyKey: tr.ID,
			AmountKobo:     tr.AmountKobo,
			Currency:       "NGN",
			BankCode:       ben.BankCode,
			AccountNumber:  ben.AccountNumber,
			AccountName:    accountName,
			Narration:      ben.Narration,
		})
		if err != nil {
			switch {
			case errors.Is(err, domain.ErrAmbiguousOutcome):
				// Reconcile via GET transfer before any new attempt; never mark failed on timeout/5xx.
				pollRes, pollErr := o.transferExec.GetTransfer(ctx, tr.ID)
				if pollErr == nil {
					o.recordAttempt(ctx, tr, pollRes.Status, pollRes.ProviderReference, pollRes.FeeKobo, "", pollRes.FailureReason)
					_ = o.ApplyTransferOutcomeWithSubStatus(ctx, o.providerName, tr.ID, pollRes.Status, pollRes.SubStatus, pollRes.ProviderReference, pollRes.FeeKobo, pollRes.FailureReason)
				} else {
					o.recordAttempt(ctx, tr, "uncertain", "", 0, "ambiguous_outcome", err.Error())
				}
			case errors.Is(err, domain.ErrTemporaryFailure):
				o.scheduleRetry(ctx, tr, "temporary_failure", err.Error())
			default:
				o.recordAttempt(ctx, tr, "failed", "", 0, "provider_rejected", err.Error())
				_ = o.payCycleSvc.FailTransfer(ctx, tr.ID, err.Error())
			}
			continue
		}

		o.recordAttempt(ctx, tr, res.Status, res.ProviderReference, res.FeeKobo, "", res.FailureReason)
		_ = o.ApplyTransferOutcomeWithSubStatus(ctx, o.providerName, tr.ID, res.Status, res.SubStatus, res.ProviderReference, res.FeeKobo, res.FailureReason)
	}
	return submitted, nil
}

func (o *PaymentOrchestrator) scheduleRetry(ctx context.Context, tr domain.Transfer, code, msg string) {
	backoff := 30 * time.Second
	for i := 1; i < tr.AttemptCount && i < 6; i++ {
		backoff *= 2
	}
	next := time.Now().UTC().Add(backoff)
	_ = o.store.WithTx(ctx, func(tx repository.TxStore) error {
		cur, err := tx.GetTransfer(ctx, tr.ID)
		if err != nil {
			return err
		}
		if cur.Status != domain.TransferProcessing {
			return nil
		}
		cur.Status = domain.TransferPending
		cur.NextRetryAt = &next
		if err := tx.UpdateTransfer(ctx, cur); err != nil {
			return err
		}
		return tx.CreateTransferAttempt(ctx, domain.TransferAttempt{
			TransferID:    tr.ID,
			UserID:        tr.UserID,
			AttemptNumber: tr.AttemptCount,
			Status:        "retry_scheduled",
			ErrorCode:     code,
			ErrorMessage:  msg,
		})
	})
}

func (o *PaymentOrchestrator) recordAttempt(ctx context.Context, tr domain.Transfer, status, provRef string, fee domain.Kobo, code, msg string) {
	_ = o.store.WithTx(ctx, func(tx repository.TxStore) error {
		return tx.CreateTransferAttempt(ctx, domain.TransferAttempt{
			TransferID:        tr.ID,
			UserID:            tr.UserID,
			AttemptNumber:     tr.AttemptCount,
			Status:            status,
			ProviderReference: provRef,
			FeeKobo:           fee,
			ErrorCode:         code,
			ErrorMessage:      msg,
		})
	})
}

type SweepResult struct {
	EventsProcessed    int                         `json:"events_processed"`
	TransfersSubmitted int                         `json:"transfers_submitted"`
	TransfersPolled    int                         `json:"transfers_polled"`
	CreditsPolled      int                         `json:"credits_polled"`
	Reconciliation     domain.ReconciliationReport `json:"reconciliation"`
}

func (o *PaymentOrchestrator) RunSweep(ctx context.Context) (SweepResult, error) {
	startedAt := time.Now().UTC()
	var res SweepResult

	// (a) Process stored-but-unprocessed webhook events.
	if o.webhookParser != nil {
		var unprocessed []domain.WebhookEvent
		if err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
			evs, err := tx.ListUnprocessedWebhookEvents(ctx, o.providerName, 50)
			if err != nil {
				return err
			}
			unprocessed = evs
			return nil
		}); err != nil {
			o.recordSweep(ctx, "failed", res, startedAt, err.Error())
			return res, err
		}
		for _, ev := range unprocessed {
			parsed, err := o.webhookParser(ev.Payload)
			if err != nil {
				_ = o.store.WithTx(ctx, func(tx repository.TxStore) error {
					return tx.UpdateWebhookEventStatus(ctx, o.providerName, ev.EventID, "failed", err.Error())
				})
				continue
			}
			if err := o.processParsedWebhookEvent(ctx, o.providerName, parsed); err == nil {
				res.EventsProcessed++
			}
		}
	}

	// (b) Submit pending transfers.
	submitted, err := o.ProcessPendingTransfers(ctx, 20)
	if err != nil {
		o.recordSweep(ctx, "failed", res, startedAt, err.Error())
		return res, err
	}
	res.TransfersSubmitted = submitted

	// (c) Poll stuck processing transfers.
	if o.transferExec != nil {
		var stuck []domain.Transfer
		if err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
			rows, err := tx.ListProcessingTransfers(ctx, 50)
			if err != nil {
				return err
			}
			stuck = rows
			return nil
		}); err == nil {
			for _, tr := range stuck {
				pollRes, err := o.transferExec.GetTransfer(ctx, tr.ID)
				if err != nil {
					continue
				}
				res.TransfersPolled++
				_ = o.ApplyTransferOutcomeWithSubStatus(ctx, o.providerName, tr.ID, pollRes.Status, pollRes.SubStatus, pollRes.ProviderReference, pollRes.FeeKobo, pollRes.FailureReason)
			}
		}
	}

	// (d) Poll recent virtual-account credits for active collection accounts.
	if o.creditPoller != nil {
		offset := 0
		for {
			var accounts []domain.CollectionAccount
			if err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
				cas, err := tx.ListActiveCollectionAccounts(ctx, o.providerName, 50, offset)
				if err != nil {
					return err
				}
				accounts = cas
				return nil
			}); err != nil || len(accounts) == 0 {
				break
			}
			for _, ca := range accounts {
				page := 1
				for {
					credits, total, err := o.creditPoller.ListVirtualAccountCredits(ctx, ca.ProviderReference, page, 25)
					if err != nil || len(credits) == 0 {
						break
					}
					for _, c := range credits {
						res.CreditsPolled++
						_ = o.RecordIncomingCredit(ctx, o.providerName, ca.ProviderReference, c.ProviderReference, c.AmountKobo, c.FeeKobo, c.Status, c.PaidAt, c.RawPayload)
					}
					if page*25 >= total {
						break
					}
					page++
				}
			}
			offset += len(accounts)
		}
	}

	// (d.5) Drain due email jobs off the request path.
	if o.emailSender != nil {
		ProcessDueEmails(ctx, o.store, o.emailSender, o.logger, 25, 30*time.Second)
	}

	// (e) Reconcile ledger and record sweep run.
	if err := o.store.WithTx(ctx, func(tx repository.TxStore) error {
		rep, err := tx.ReconcileLedger(ctx)
		if err != nil {
			return err
		}
		res.Reconciliation = rep
		return nil
	}); err != nil {
		o.recordSweep(ctx, "failed", res, startedAt, err.Error())
		return res, err
	}

	o.recordSweep(ctx, "succeeded", res, startedAt, "")
	return res, nil
}

func (o *PaymentOrchestrator) recordSweep(ctx context.Context, status string, res SweepResult, startedAt time.Time, errMsg string) {
	completedAt := time.Now().UTC()
	_ = o.store.WithTx(ctx, func(tx repository.TxStore) error {
		return tx.RecordSweepRun(ctx, domain.SweepRun{
			Status:             status,
			EventsProcessed:    res.EventsProcessed,
			TransfersSubmitted: res.TransfersSubmitted,
			TransfersPolled:    res.TransfersPolled,
			CreditsPolled:      res.CreditsPolled,
			MismatchCount:      res.Reconciliation.MismatchCount,
			ErrorMessage:       errMsg,
			StartedAt:          startedAt,
			CompletedAt:        &completedAt,
		})
	})
}

func (o *PaymentOrchestrator) bookProviderFee(ctx context.Context, userID, idemKey, reference, description string, counterAccount domain.LedgerAccountType, feeKobo domain.Kobo) error {
	if feeKobo <= 0 {
		return nil
	}
	return o.store.WithTx(ctx, func(tx repository.TxStore) error {
		if _, err := tx.GetLedgerTransactionByIdempotencyKey(ctx, idemKey); err == nil {
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		feeAcc, err := tx.GetOrCreateLedgerAccount(ctx, userID, domain.LedgerProviderFeeExpense)
		if err != nil {
			return err
		}
		counterAcc, err := tx.GetOrCreateLedgerAccount(ctx, userID, counterAccount)
		if err != nil {
			return err
		}
		return tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
			UserID:         userID,
			IdempotencyKey: idemKey,
			Description:    description,
			Reference:      reference,
			Entries: []domain.LedgerEntry{
				{LedgerAccountID: feeAcc.ID, EntryType: domain.EntryDebit, AmountKobo: feeKobo},
				{LedgerAccountID: counterAcc.ID, EntryType: domain.EntryCredit, AmountKobo: feeKobo},
			},
			CreatedAt: time.Now().UTC(),
		})
	})
}

func isElevenDigits(s string) bool {
	if len(s) != 11 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
