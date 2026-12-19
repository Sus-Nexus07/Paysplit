package repository

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

func (t *memoryTx) UpdateProfileKYCStatus(_ context.Context, userID string, status domain.KYCStatus) error {
	p, ok := t.state.profiles[userID]
	if !ok {
		return domain.ErrNotFound
	}
	p.KYCStatus = status
	p.UpdatedAt = time.Now().UTC()
	t.state.profiles[userID] = p
	return nil
}

func (t *memoryTx) CreateKYCVerification(_ context.Context, v domain.KYCVerification) (domain.KYCVerification, error) {
	for _, existing := range t.state.kycVerifications {
		if existing.UserID == v.UserID && (existing.Status == domain.KYCPending || existing.Status == domain.KYCInReview) {
			return domain.KYCVerification{}, domain.ErrConflict
		}
	}
	if v.ID == "" {
		v.ID = newID("kyc")
	}
	now := time.Now().UTC()
	if v.CreatedAt.IsZero() {
		v.CreatedAt = now
	}
	v.UpdatedAt = now
	t.state.kycVerifications[v.ID] = v
	return v, nil
}

func (t *memoryTx) UpdateKYCVerification(_ context.Context, v domain.KYCVerification) error {
	existing, ok := t.state.kycVerifications[v.ID]
	if !ok || existing.UserID != v.UserID {
		return domain.ErrNotFound
	}
	v.UpdatedAt = time.Now().UTC()
	t.state.kycVerifications[v.ID] = v
	return nil
}

func (t *memoryTx) CountKYCVerifications(_ context.Context, userID string) (int, error) {
	n := 0
	for _, v := range t.state.kycVerifications {
		if v.UserID == userID && v.Metadata["provider_unavailable"] != true {
			n++
		}
	}
	return n, nil
}

func (t *memoryTx) GetLatestKYCVerification(_ context.Context, userID string) (domain.KYCVerification, error) {
	var latest domain.KYCVerification
	found := false
	for _, v := range t.state.kycVerifications {
		if v.UserID == userID && v.Metadata["provider_unavailable"] != true {
			if !found || v.CreatedAt.After(latest.CreatedAt) {
				latest = v
				found = true
			}
		}
	}
	if !found {
		return domain.KYCVerification{}, domain.ErrNotFound
	}
	return latest, nil
}

func (t *memoryTx) GetKYCVerificationByID(_ context.Context, id string) (domain.KYCVerification, error) {
	v, ok := t.state.kycVerifications[id]
	if !ok {
		return domain.KYCVerification{}, domain.ErrNotFound
	}
	return v, nil
}

func (t *memoryTx) ListPendingKYCVerifications(_ context.Context, limit, offset int) ([]domain.KYCVerification, int, error) {
	var all []domain.KYCVerification
	for _, v := range t.state.kycVerifications {
		if v.Status == domain.KYCInReview || v.Status == domain.KYCPending {
			all = append(all, v)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	total := len(all)
	if offset >= total {
		return nil, total, nil
	}
	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}
	return all[offset:end], total, nil
}

func (t *memoryTx) GetOrCreateProfile(_ context.Context, userID, email string) (domain.Profile, error) {
	if p, ok := t.state.profiles[userID]; ok {
		return p, nil
	}
	now := time.Now().UTC()
	p := domain.Profile{
		ID:        userID,
		Email:     email,
		Role:      domain.RoleUser,
		Country:   "NG",
		KYCStatus: domain.KYCUnverified,
		CreatedAt: now,
		UpdatedAt: now,
	}
	t.state.profiles[userID] = p
	return p, nil
}

func (t *memoryTx) UpdateProfileSettings(_ context.Context, userID, country, phone string, expectedSalaryDay *int) (domain.Profile, error) {
	p, ok := t.state.profiles[userID]
	if !ok {
		return domain.Profile{}, domain.ErrNotFound
	}
	p.Country = country
	p.Phone = phone
	p.ExpectedSalaryDay = expectedSalaryDay
	p.UpdatedAt = time.Now().UTC()
	t.state.profiles[userID] = p
	return p, nil
}

func (t *memoryTx) GetUserRole(_ context.Context, userID string) (domain.UserRole, error) {
	p, ok := t.state.profiles[userID]
	if !ok {
		return "", domain.ErrNotFound
	}
	return p.Role, nil
}

func (t *memoryTx) GetCollectionAccount(_ context.Context, userID string) (domain.CollectionAccount, error) {
	for _, ca := range t.state.collectionAccounts {
		if ca.UserID == userID {
			return ca, nil
		}
	}
	return domain.CollectionAccount{}, domain.ErrNotFound
}

func (t *memoryTx) CreateWallet(_ context.Context, w domain.Wallet) (domain.Wallet, error) {
	if w.ID == "" {
		w.ID = newID("wal")
	}
	now := time.Now().UTC()
	w.Currency = "NGN"
	w.CreatedAt = now
	w.UpdatedAt = now
	t.state.wallets[w.ID] = w
	return w, nil
}

func (t *memoryTx) ListWallets(_ context.Context, userID string) ([]domain.Wallet, error) {
	var out []domain.Wallet
	for _, w := range t.state.wallets {
		if w.UserID == userID {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].WalletType != out[j].WalletType {
			return out[i].WalletType == domain.WalletMain
		}
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (t *memoryTx) UpdateWalletDetails(_ context.Context, w domain.Wallet) (domain.Wallet, error) {
	existing, ok := t.state.wallets[w.ID]
	if !ok || existing.UserID != w.UserID || existing.WalletType == domain.WalletMain {
		return domain.Wallet{}, domain.ErrNotFound
	}
	existing.Name = w.Name
	existing.Category = w.Category
	existing.TargetAmountKobo = w.TargetAmountKobo
	existing.Description = w.Description
	existing.UpdatedAt = time.Now().UTC()
	t.state.wallets[w.ID] = existing
	return existing, nil
}

func (t *memoryTx) DeleteWallet(_ context.Context, userID, walletID string) error {
	w, ok := t.state.wallets[walletID]
	if !ok || w.UserID != userID {
		return domain.ErrNotFound
	}
	if w.WalletType == domain.WalletMain {
		return fmt.Errorf("%w: main salary wallet cannot be deleted", domain.ErrInvalidRule)
	}
	if w.AvailableKobo != 0 || w.ReservedKobo != 0 {
		return domain.ErrWalletNotEmpty
	}
	for _, a := range t.state.cycleAllocations {
		if a.WalletID == walletID && a.UserID == userID && a.Status == "pending" {
			return domain.ErrWalletNotEmpty
		}
	}
	delete(t.state.wallets, walletID)
	return nil
}

func (t *memoryTx) CreateBeneficiary(_ context.Context, b domain.Beneficiary) (domain.Beneficiary, error) {
	for _, existing := range t.state.beneficiaries {
		if existing.UserID == b.UserID && existing.BankCode == b.BankCode && existing.AccountNumber == b.AccountNumber {
			return domain.Beneficiary{}, domain.ErrDuplicateEvent
		}
	}
	if b.ID == "" {
		b.ID = newID("ben")
	}
	if b.Status == "" {
		b.Status = domain.BeneficiaryActive
	}
	now := time.Now().UTC()
	b.CreatedAt = now
	b.UpdatedAt = now
	t.state.beneficiaries[b.ID] = b
	return b, nil
}

func (t *memoryTx) ListBeneficiaries(_ context.Context, userID string) ([]domain.Beneficiary, error) {
	var out []domain.Beneficiary
	for _, b := range t.state.beneficiaries {
		if b.UserID == userID && b.Status != domain.BeneficiaryArchived {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (t *memoryTx) GetBeneficiaryByID(_ context.Context, userID, beneficiaryID string) (domain.Beneficiary, error) {
	b, ok := t.state.beneficiaries[beneficiaryID]
	if !ok || b.UserID != userID {
		return domain.Beneficiary{}, domain.ErrNotFound
	}
	return b, nil
}

func (t *memoryTx) UpdateBeneficiary(_ context.Context, b domain.Beneficiary) (domain.Beneficiary, error) {
	existing, ok := t.state.beneficiaries[b.ID]
	if !ok || existing.UserID != b.UserID {
		return domain.Beneficiary{}, domain.ErrNotFound
	}
	b.CreatedAt = existing.CreatedAt
	b.Status = existing.Status
	b.UpdatedAt = time.Now().UTC()
	t.state.beneficiaries[b.ID] = b
	return b, nil
}

func (t *memoryTx) DeleteBeneficiary(_ context.Context, userID, beneficiaryID string) error {
	existing, ok := t.state.beneficiaries[beneficiaryID]
	if !ok || existing.UserID != userID {
		return domain.ErrNotFound
	}
	existing.Status = domain.BeneficiaryArchived
	existing.UpdatedAt = time.Now().UTC()
	t.state.beneficiaries[beneficiaryID] = existing
	return nil
}

func (t *memoryTx) CreateSplitRule(_ context.Context, r domain.SplitRule) (domain.SplitRule, error) {
	for _, existing := range t.state.splitRules {
		if existing.UserID != r.UserID {
			continue
		}
		if r.WalletID != "" && existing.WalletID == r.WalletID {
			return domain.SplitRule{}, domain.ErrRuleAlreadyExists
		}
		if r.BeneficiaryID != "" && existing.BeneficiaryID == r.BeneficiaryID {
			return domain.SplitRule{}, domain.ErrRuleAlreadyExists
		}
	}
	if r.ID == "" {
		r.ID = newID("rule")
	}
	if r.Status == "" {
		r.Status = domain.RuleStatusDraft
	}
	r.IsActive = r.Status == domain.RuleStatusActive
	now := time.Now().UTC()
	r.CreatedAt = now
	r.UpdatedAt = now
	t.state.splitRules[r.ID] = r
	return r, nil
}

func (t *memoryTx) ListSplitRules(_ context.Context, userID string, statusFilter string) ([]domain.SplitRule, error) {
	var out []domain.SplitRule
	for _, r := range t.state.splitRules {
		if r.UserID != userID {
			continue
		}
		if statusFilter != "" && string(r.Status) != statusFilter {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (t *memoryTx) GetSplitRuleByID(_ context.Context, userID, ruleID string) (domain.SplitRule, error) {
	r, ok := t.state.splitRules[ruleID]
	if !ok || r.UserID != userID {
		return domain.SplitRule{}, domain.ErrNotFound
	}
	return r, nil
}

func (t *memoryTx) FindSplitRuleByDestination(_ context.Context, userID string, targetType domain.TargetType, walletID, beneficiaryID string) (domain.SplitRule, error) {
	for _, r := range t.state.splitRules {
		if r.UserID != userID {
			continue
		}
		if targetType == domain.TargetSavings && walletID != "" && r.WalletID == walletID {
			return r, nil
		}
		if targetType == domain.TargetBeneficiary && beneficiaryID != "" && r.BeneficiaryID == beneficiaryID {
			return r, nil
		}
	}
	return domain.SplitRule{}, domain.ErrNotFound
}

func (t *memoryTx) UpdateSplitRule(_ context.Context, r domain.SplitRule) (domain.SplitRule, error) {
	existing, ok := t.state.splitRules[r.ID]
	if !ok || existing.UserID != r.UserID {
		return domain.SplitRule{}, domain.ErrNotFound
	}
	r.IsActive = r.Status == domain.RuleStatusActive
	r.CreatedAt = existing.CreatedAt
	r.UpdatedAt = time.Now().UTC()
	t.state.splitRules[r.ID] = r
	return r, nil
}

func (t *memoryTx) DeleteSplitRule(_ context.Context, userID, ruleID string) error {
	existing, ok := t.state.splitRules[ruleID]
	if !ok || existing.UserID != userID {
		return domain.ErrNotFound
	}
	delete(t.state.splitRules, ruleID)
	return nil
}

func (t *memoryTx) ListConfirmedUnallocatedPayments(_ context.Context, userID string) ([]domain.IncomingPayment, error) {
	var out []domain.IncomingPayment
	for _, p := range t.state.incomingPayments {
		if p.UserID == userID && p.Status == "confirmed" && p.AllocatedKobo < p.AmountKobo {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (t *memoryTx) UpdateIncomingPaymentAllocated(_ context.Context, userID, paymentID string, allocatedKobo domain.Kobo) error {
	p, ok := t.state.incomingPayments[paymentID]
	if !ok || p.UserID != userID {
		return domain.ErrNotFound
	}
	p.AllocatedKobo = allocatedKobo
	t.state.incomingPayments[paymentID] = p
	return nil
}

func (t *memoryTx) SumConfirmedSalary(_ context.Context, userID string, from, to *time.Time) (domain.Kobo, error) {
	var sum domain.Kobo
	for _, p := range t.state.incomingPayments {
		if p.UserID != userID || p.Status != "confirmed" {
			continue
		}
		if from != nil && p.CreatedAt.Before(*from) {
			continue
		}
		if to != nil && p.CreatedAt.After(*to) {
			continue
		}
		sum += p.AmountKobo
	}
	return sum, nil
}

func (t *memoryTx) CreatePayCycleAllocations(_ context.Context, allocs []domain.PayCycleAllocation) error {
	now := time.Now().UTC()
	for _, a := range allocs {
		if a.ID == "" {
			a.ID = newID("pca")
		}
		a.CreatedAt = now
		t.state.cycleAllocations = append(t.state.cycleAllocations, a)
	}
	return nil
}

func (t *memoryTx) ListPayCycles(_ context.Context, userID string, limit, offset int) ([]domain.PayCycle, error) {
	var out []domain.PayCycle
	for _, c := range t.state.payCycles {
		if c.UserID == userID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if offset >= len(out) {
		return nil, nil
	}
	end := offset + limit
	if limit <= 0 || end > len(out) {
		end = len(out)
	}
	return out[offset:end], nil
}

func (t *memoryTx) GetPayCycleByID(_ context.Context, userID, cycleID string) (domain.PayCycle, error) {
	c, ok := t.state.payCycles[cycleID]
	if !ok || c.UserID != userID {
		return domain.PayCycle{}, domain.ErrNotFound
	}
	return c, nil
}

func (t *memoryTx) ListPayCycleAllocations(_ context.Context, userID, cycleID string) ([]domain.PayCycleAllocation, error) {
	var out []domain.PayCycleAllocation
	for _, a := range t.state.cycleAllocations {
		if a.PayCycleID == cycleID && a.UserID == userID {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Priority < out[j].Priority
	})
	return out, nil
}

func (t *memoryTx) ListTransactions(_ context.Context, userID string, filter TransactionFilter) ([]domain.TransactionRecord, int, error) {
	var all []domain.TransactionRecord
	for _, ltx := range t.state.ledgerTxs {
		if ltx.UserID != userID {
			continue
		}
		rec := ledgerTxToRecord(ltx)
		if filter.Type != "" && rec.Type != filter.Type {
			continue
		}
		if filter.Status != "" && rec.Status != filter.Status {
			continue
		}
		if filter.From != nil && rec.CreatedAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && rec.CreatedAt.After(*filter.To) {
			continue
		}
		if s := strings.ToLower(strings.TrimSpace(filter.Search)); s != "" {
			if !strings.Contains(strings.ToLower(rec.Reference), s) && !strings.Contains(strings.ToLower(rec.Description), s) {
				continue
			}
		}
		all = append(all, rec)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})
	total := len(all)
	if filter.Offset >= total {
		return nil, total, nil
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	end := filter.Offset + limit
	if end > total {
		end = total
	}
	return all[filter.Offset:end], total, nil
}

func (t *memoryTx) GetTransactionByID(_ context.Context, userID, txID string) (domain.TransactionRecord, error) {
	ltx, ok := t.state.ledgerTxs[txID]
	if !ok || ltx.UserID != userID {
		return domain.TransactionRecord{}, domain.ErrNotFound
	}
	return ledgerTxToRecord(ltx), nil
}

func ledgerTxToRecord(ltx domain.LedgerTransaction) domain.TransactionRecord {
	var amt domain.Kobo
	for _, e := range ltx.Entries {
		if e.EntryType == domain.EntryDebit {
			amt += e.AmountKobo
		}
	}
	txType := "ledger_transaction"
	switch {
	case strings.HasPrefix(ltx.IdempotencyKey, "salary_in:"):
		txType = "salary_received"
	case strings.HasPrefix(ltx.IdempotencyKey, "alloc_savings:"):
		txType = "wallet_allocation"
	case strings.HasPrefix(ltx.IdempotencyKey, "wallet_to_main:"):
		txType = "wallet_to_main"
	case strings.HasPrefix(ltx.IdempotencyKey, "transfer_complete:"):
		txType = "beneficiary_transfer"
	case strings.HasPrefix(ltx.IdempotencyKey, "transfer_fail_comp:"):
		txType = "transfer_failed_release"
	case strings.HasPrefix(ltx.IdempotencyKey, "transfer_reverse_comp:"):
		txType = "transfer_reversal"
	}
	isSim := strings.HasPrefix(ltx.Reference, "SIM-")
	source := ""
	if isSim {
		source = "Simulated (sandbox)"
	}
	return domain.TransactionRecord{
		ID:          ltx.ID,
		UserID:      ltx.UserID,
		PayCycleID:  ltx.PayCycleID,
		Reference:   ltx.Reference,
		Description: ltx.Description,
		Type:        txType,
		Status:      "completed",
		Source:      source,
		IsSimulated: isSim,
		AmountKobo:  amt,
		Currency:    "NGN",
		CreatedAt:   ltx.CreatedAt,
	}
}

func (t *memoryTx) ListNotifications(_ context.Context, userID string, limit, offset int) ([]domain.Notification, error) {
	var out []domain.Notification
	for _, n := range t.state.notifications {
		if n.UserID == userID {
			out = append(out, n)
		}
	}
	if offset >= len(out) {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	end := offset + limit
	if end > len(out) {
		end = len(out)
	}
	return out[offset:end], nil
}

func (t *memoryTx) MarkNotificationRead(_ context.Context, userID, notificationID string) error {
	for i, n := range t.state.notifications {
		if n.ID == notificationID && n.UserID == userID {
			t.state.notifications[i].IsRead = true
			return nil
		}
	}
	return domain.ErrNotFound
}

func (t *memoryTx) GetNotificationPreferences(_ context.Context, userID string) (domain.NotificationPreferences, error) {
	if p, ok := t.state.notifPrefs[userID]; ok {
		return p, nil
	}
	return domain.NotificationPreferences{
		UserID:                   userID,
		EmailEnabled:             true,
		SalaryReceivedEmail:      true,
		DisbursementReceiptEmail: true,
		FailedTransferEmail:      true,
		MonthlySummaryEmail:      true,
		InAppEnabled:             true,
	}, nil
}

func (t *memoryTx) UpsertNotificationPreferences(_ context.Context, prefs domain.NotificationPreferences) (domain.NotificationPreferences, error) {
	prefs.UpdatedAt = time.Now().UTC()
	t.state.notifPrefs[prefs.UserID] = prefs
	return prefs, nil
}

func (t *memoryTx) AdminGetPlatformStats(_ context.Context) (domain.AdminPlatformStats, error) {
	var stats domain.AdminPlatformStats
	stats.TotalUsers = len(t.state.profiles)
	for _, p := range t.state.profiles {
		if p.KYCStatus.IsApproved() {
			stats.VerifiedUsers++
		} else {
			stats.UnverifiedUsers++
		}
	}
	for _, ip := range t.state.incomingPayments {
		if ip.Status == "confirmed" {
			stats.TotalConfirmedSalaryKobo += ip.AmountKobo
		}
	}
	return stats, nil
}

func (t *memoryTx) AdminListUsers(_ context.Context, filter AdminUserFilter) ([]domain.AdminUserSummary, int, error) {
	var out []domain.AdminUserSummary
	for _, p := range t.state.profiles {
		if filter.KYCStatus != "" && string(p.KYCStatus) != filter.KYCStatus {
			continue
		}
		if s := strings.ToLower(strings.TrimSpace(filter.Search)); s != "" {
			if !strings.Contains(strings.ToLower(p.Email), s) && !strings.Contains(strings.ToLower(p.FullName), s) {
				continue
			}
		}
		hasAcct := false
		for _, ca := range t.state.collectionAccounts {
			if ca.UserID == p.ID && ca.Status == "active" {
				hasAcct = true
				break
			}
		}
		out = append(out, domain.AdminUserSummary{
			ID:               p.ID,
			Email:            p.Email,
			FullName:         p.FullName,
			Role:             p.Role,
			Country:          p.Country,
			KYCStatus:        p.KYCStatus,
			HasSalaryAccount: hasAcct,
			EligibleForPayIn: p.KYCStatus.IsApproved() && hasAcct,
			CreatedAt:        p.CreatedAt,
		})
	}
	total := len(out)
	if filter.Offset >= total {
		return nil, total, nil
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	end := filter.Offset + limit
	if end > total {
		end = total
	}
	return out[filter.Offset:end], total, nil
}

func (t *memoryTx) AdminListSalaryTransactions(_ context.Context, filter AdminSalaryFilter) ([]domain.IncomingPayment, int, error) {
	var out []domain.IncomingPayment
	for _, p := range t.state.incomingPayments {
		if filter.UserID != "" && p.UserID != filter.UserID {
			continue
		}
		if filter.Provider != "" && p.Provider != filter.Provider {
			continue
		}
		if filter.Status != "" && p.Status != filter.Status {
			continue
		}
		if filter.From != nil && p.CreatedAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && p.CreatedAt.After(*filter.To) {
			continue
		}
		out = append(out, p)
	}
	total := len(out)
	if filter.Offset >= total {
		return nil, total, nil
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	end := filter.Offset + limit
	if end > total {
		end = total
	}
	return out[filter.Offset:end], total, nil
}

func (t *memoryTx) CreatePayCyclePayments(_ context.Context, links []domain.PayCyclePayment) error {
	for _, l := range links {
		if l.ID == "" {
			l.ID = newID("pcp")
		}
		if l.CreatedAt.IsZero() {
			l.CreatedAt = time.Now().UTC()
		}
		t.state.payCyclePayments = append(t.state.payCyclePayments, l)
	}
	return nil
}

func (t *memoryTx) ListPayCyclePayments(_ context.Context, userID, cycleID string) ([]domain.PayCyclePayment, error) {
	var out []domain.PayCyclePayment
	for _, l := range t.state.payCyclePayments {
		if l.UserID == userID && l.PayCycleID == cycleID {
			out = append(out, l)
		}
	}
	return out, nil
}

func (t *memoryTx) AcquireIdempotencyLock(_ context.Context, _, _, _ string) error {
	return nil
}

func (t *memoryTx) GetIdempotencyRecord(_ context.Context, userID, endpoint, key string) (domain.IdempotencyRecord, error) {
	rec, ok := t.state.idempotencyRecords[userID+":"+endpoint+":"+key]
	if !ok {
		return domain.IdempotencyRecord{}, domain.ErrNotFound
	}
	return rec, nil
}

func (t *memoryTx) SaveIdempotencyRecord(_ context.Context, rec domain.IdempotencyRecord) error {
	k := rec.UserID + ":" + rec.Endpoint + ":" + rec.Key
	if _, exists := t.state.idempotencyRecords[k]; exists {
		return domain.ErrConflict
	}
	if rec.ID == "" {
		rec.ID = newID("idem")
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	t.state.idempotencyRecords[k] = rec
	return nil
}

func (t *memoryTx) ReconcileLedger(_ context.Context) (domain.ReconciliationReport, error) {
	balances := make(map[string]domain.Kobo)
	unbalanced := 0
	for _, ltx := range t.state.ledgerTxs {
		var debits, credits domain.Kobo
		for _, e := range ltx.Entries {
			if e.EntryType == domain.EntryDebit {
				debits += e.AmountKobo
				balances[e.LedgerAccountID] -= e.AmountKobo
			} else {
				credits += e.AmountKobo
				balances[e.LedgerAccountID] += e.AmountKobo
			}
		}
		if debits != credits {
			unbalanced++
		}
	}

	report := domain.ReconciliationReport{
		CheckedUsers:      len(t.state.profiles),
		CheckedWallets:    len(t.state.wallets),
		UnbalancedTxCount: unbalanced,
	}
	for _, w := range t.state.wallets {
		if w.WalletType == domain.WalletMain {
			availAcc, hasAvail := t.state.ledgerAccounts[w.UserID+":"+string(domain.LedgerUserMainAvailable)]
			var ledgerAvail domain.Kobo
			if hasAvail {
				ledgerAvail = balances[availAcc.ID]
			}
			if ledgerAvail != w.AvailableKobo {
				report.Findings = append(report.Findings, domain.ReconciliationFinding{
					UserID:         w.UserID,
					WalletID:       w.ID,
					WalletType:     string(w.WalletType),
					Field:          "available_kobo",
					LedgerKobo:     ledgerAvail,
					ProjectedKobo:  w.AvailableKobo,
					DifferenceKobo: ledgerAvail - w.AvailableKobo,
				})
			}

			resAcc, hasRes := t.state.ledgerAccounts[w.UserID+":"+string(domain.LedgerUserMainReserved)]
			var ledgerRes domain.Kobo
			if hasRes {
				ledgerRes = balances[resAcc.ID]
			}
			if ledgerRes != w.ReservedKobo {
				report.Findings = append(report.Findings, domain.ReconciliationFinding{
					UserID:         w.UserID,
					WalletID:       w.ID,
					WalletType:     string(w.WalletType),
					Field:          "reserved_kobo",
					LedgerKobo:     ledgerRes,
					ProjectedKobo:  w.ReservedKobo,
					DifferenceKobo: ledgerRes - w.ReservedKobo,
				})
			}
			continue
		}

		var ledgerAvail domain.Kobo
		if acc, ok := t.state.ledgerAccounts["wallet:"+w.ID]; ok {
			ledgerAvail = balances[acc.ID]
		}
		if ledgerAvail != w.AvailableKobo {
			report.Findings = append(report.Findings, domain.ReconciliationFinding{
				UserID:         w.UserID,
				WalletID:       w.ID,
				WalletType:     string(w.WalletType),
				Field:          "available_kobo",
				LedgerKobo:     ledgerAvail,
				ProjectedKobo:  w.AvailableKobo,
				DifferenceKobo: ledgerAvail - w.AvailableKobo,
			})
		}
	}
	var expectedFees, ledgerFees domain.Kobo
	for _, p := range t.state.incomingPayments {
		if p.Status == "confirmed" && p.Provider != "monnify-sandbox-simulated" {
			expectedFees += p.FeeKobo
		}
	}
	for _, tr := range t.state.transfers {
		if tr.Status == domain.TransferSuccess || tr.Status == domain.TransferReversed {
			expectedFees += tr.FeeKobo
		}
	}
	for _, ltx := range t.state.ledgerTxs {
		for _, e := range ltx.Entries {
			for _, acc := range t.state.ledgerAccounts {
				if acc.ID == e.LedgerAccountID && acc.AccountType == domain.LedgerProviderFeeExpense {
					if e.EntryType == domain.EntryDebit {
						ledgerFees += e.AmountKobo
					} else {
						ledgerFees -= e.AmountKobo
					}
				}
			}
		}
	}
	report.TotalProviderFeesKobo = expectedFees
	report.LedgerProviderFeesKobo = ledgerFees
	if expectedFees != ledgerFees {
		report.Findings = append(report.Findings, domain.ReconciliationFinding{
			WalletType:     "platform",
			Field:          "provider_fee_expense_kobo",
			LedgerKobo:     ledgerFees,
			ProjectedKobo:  expectedFees,
			DifferenceKobo: ledgerFees - expectedFees,
		})
	}

	report.MismatchCount = len(report.Findings)
	for _, tr := range t.state.transfers {
		if tr.Status == domain.TransferPending && tr.SubStatus == "awaiting_authorization" {
			report.Findings = append(report.Findings, domain.ReconciliationFinding{
				UserID:        tr.UserID,
				TransferID:    tr.ID,
				WalletType:    "transfer",
				Field:         "awaiting_authorization",
				LedgerKobo:    tr.AmountKobo,
				ProjectedKobo: tr.AmountKobo,
				Note:          tr.FailureReason,
			})
		}
	}
	return report, nil
}

func (t *memoryTx) UpsertCollectionAccount(_ context.Context, ca domain.CollectionAccount) (domain.CollectionAccount, error) {
	now := time.Now().UTC()
	for id, existing := range t.state.collectionAccounts {
		if existing.UserID == ca.UserID && existing.Provider == ca.Provider {
			existing.AccountNumber = ca.AccountNumber
			existing.BankName = ca.BankName
			existing.BankCode = ca.BankCode
			existing.AccountName = ca.AccountName
			existing.ProviderReference = ca.ProviderReference
			existing.Status = ca.Status
			existing.UpdatedAt = now
			t.state.collectionAccounts[id] = existing
			return existing, nil
		}
	}
	if ca.ID == "" {
		ca.ID = newID("ca")
	}
	ca.CreatedAt = now
	ca.UpdatedAt = now
	t.state.collectionAccounts[ca.ID] = ca
	return ca, nil
}

func (t *memoryTx) GetCollectionAccountByProviderRef(_ context.Context, provider, providerRef string) (domain.CollectionAccount, error) {
	for _, ca := range t.state.collectionAccounts {
		if ca.Provider == provider && ca.ProviderReference == providerRef {
			return ca, nil
		}
	}
	return domain.CollectionAccount{}, domain.ErrNotFound
}

func (t *memoryTx) ListActiveCollectionAccounts(_ context.Context, provider string, limit, offset int) ([]domain.CollectionAccount, error) {
	var out []domain.CollectionAccount
	for _, ca := range t.state.collectionAccounts {
		if ca.Provider == provider && ca.Status == "active" {
			out = append(out, ca)
		}
	}
	if offset >= len(out) {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	end := offset + limit
	if end > len(out) {
		end = len(out)
	}
	return out[offset:end], nil
}

func (t *memoryTx) GetIncomingPaymentByProviderRef(_ context.Context, provider, providerRef string) (domain.IncomingPayment, error) {
	for _, p := range t.state.incomingPayments {
		if p.Provider == provider && p.ProviderReference == providerRef {
			return p, nil
		}
	}
	return domain.IncomingPayment{}, domain.ErrNotFound
}

func (t *memoryTx) ConfirmPendingIncomingPayment(_ context.Context, paymentID string, confirmedAt time.Time, _ []byte) error {
	p, ok := t.state.incomingPayments[paymentID]
	if !ok {
		return domain.ErrNotFound
	}
	p.Status = "confirmed"
	p.ConfirmedAt = &confirmedAt
	t.state.incomingPayments[paymentID] = p
	return nil
}

func (t *memoryTx) GetTransferByProviderRef(_ context.Context, provider, providerRef string) (domain.Transfer, error) {
	for _, tr := range t.state.transfers {
		if tr.Provider == provider && tr.ProviderReference == providerRef {
			return tr, nil
		}
	}
	return domain.Transfer{}, domain.ErrNotFound
}

func (t *memoryTx) ClaimPendingTransfers(_ context.Context, limit int) ([]domain.Transfer, error) {
	now := time.Now().UTC()
	var out []domain.Transfer
	for _, tr := range t.state.transfers {
		if tr.Status != domain.TransferPending || tr.SubStatus == "awaiting_authorization" {
			continue
		}
		if tr.NextRetryAt != nil && tr.NextRetryAt.After(now) {
			continue
		}
		out = append(out, tr)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (t *memoryTx) ListProcessingTransfers(_ context.Context, limit int) ([]domain.Transfer, error) {
	var out []domain.Transfer
	for _, tr := range t.state.transfers {
		if tr.Status == domain.TransferProcessing {
			out = append(out, tr)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (t *memoryTx) CreateTransferAttempt(_ context.Context, attempt domain.TransferAttempt) error {
	if attempt.ID == "" {
		attempt.ID = newID("tra")
	}
	if attempt.CreatedAt.IsZero() {
		attempt.CreatedAt = time.Now().UTC()
	}
	t.state.transferAttempts = append(t.state.transferAttempts, attempt)
	return nil
}

func (t *memoryTx) InsertWebhookEvent(_ context.Context, ev domain.WebhookEvent) (bool, error) {
	key := ev.Provider + ":" + ev.EventID
	if _, exists := t.state.webhookEvents[key]; exists {
		return false, nil
	}
	if ev.ID == "" {
		ev.ID = newID("whe")
	}
	if ev.Status == "" {
		ev.Status = "received"
	}
	if ev.CreatedAt.IsZero() {
		ev.CreatedAt = time.Now().UTC()
	}
	t.state.webhookEvents[key] = ev
	return true, nil
}

func (t *memoryTx) UpdateWebhookEventStatus(_ context.Context, provider, eventID, status, errMsg string) error {
	key := provider + ":" + eventID
	ev, ok := t.state.webhookEvents[key]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	ev.Status = status
	ev.ErrorMessage = errMsg
	ev.ProcessedAt = &now
	t.state.webhookEvents[key] = ev
	return nil
}

func (t *memoryTx) ListUnprocessedWebhookEvents(_ context.Context, provider string, limit int) ([]domain.WebhookEvent, error) {
	var out []domain.WebhookEvent
	for _, ev := range t.state.webhookEvents {
		if ev.Provider == provider && ev.Status == "received" {
			out = append(out, ev)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (t *memoryTx) RecordSweepRun(_ context.Context, run domain.SweepRun) error {
	if run.ID == "" {
		run.ID = newID("swp")
	}
	t.state.sweepRuns = append(t.state.sweepRuns, run)
	return nil
}

func (t *memoryTx) GetLastSuccessfulSweepAt(_ context.Context) (*time.Time, error) {
	var latest *time.Time
	for _, r := range t.state.sweepRuns {
		if r.Status == "succeeded" && r.CompletedAt != nil {
			if latest == nil || r.CompletedAt.After(*latest) {
				ts := *r.CompletedAt
				latest = &ts
			}
		}
	}
	return latest, nil
}
