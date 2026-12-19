package repository

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

// MemoryStore is a concurrency-safe, transactional in-memory PaySplitStore for unit and concurrency tests.
// On transaction error, all mutations within WithTx are rolled back atomically.
type MemoryStore struct {
	mu    sync.Mutex
	state memoryState
}

type memoryState struct {
	profiles           map[string]domain.Profile
	collectionAccounts map[string]domain.CollectionAccount
	wallets            map[string]domain.Wallet
	beneficiaries      map[string]domain.Beneficiary
	splitRules         map[string]domain.SplitRule
	incomingPayments   map[string]domain.IncomingPayment
	payCycles          map[string]domain.PayCycle
	payCyclePayments   []domain.PayCyclePayment
	cycleAllocations   []domain.PayCycleAllocation
	ledgerAccounts     map[string]domain.LedgerAccount
	ledgerTxs          map[string]domain.LedgerTransaction
	idempotencyRecords map[string]domain.IdempotencyRecord
	transfers          map[string]domain.Transfer
	transferAttempts   []domain.TransferAttempt
	webhookEvents      map[string]domain.WebhookEvent
	sweepRuns          []domain.SweepRun
	kycVerifications   map[string]domain.KYCVerification
	notifications      []domain.Notification
	emailJobs          map[string]domain.EmailJob
	notifPrefs         map[string]domain.NotificationPreferences
	auditLogs          []domain.AuditLog
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		state: newMemoryState(),
	}
}

func newMemoryState() memoryState {
	return memoryState{
		profiles:           make(map[string]domain.Profile),
		collectionAccounts: make(map[string]domain.CollectionAccount),
		wallets:            make(map[string]domain.Wallet),
		beneficiaries:      make(map[string]domain.Beneficiary),
		splitRules:         make(map[string]domain.SplitRule),
		incomingPayments:   make(map[string]domain.IncomingPayment),
		payCycles:          make(map[string]domain.PayCycle),
		ledgerAccounts:     make(map[string]domain.LedgerAccount),
		ledgerTxs:          make(map[string]domain.LedgerTransaction),
		idempotencyRecords: make(map[string]domain.IdempotencyRecord),
		transfers:          make(map[string]domain.Transfer),
		webhookEvents:      make(map[string]domain.WebhookEvent),
		notifPrefs:         make(map[string]domain.NotificationPreferences),
		kycVerifications:   make(map[string]domain.KYCVerification),
		emailJobs:          make(map[string]domain.EmailJob),
	}
}

func (s memoryState) clone() memoryState {
	c := newMemoryState()
	for k, v := range s.profiles {
		c.profiles[k] = v
	}
	for k, v := range s.kycVerifications {
		c.kycVerifications[k] = v
	}
	for k, v := range s.emailJobs {
		c.emailJobs[k] = v
	}
	for k, v := range s.collectionAccounts {
		c.collectionAccounts[k] = v
	}
	for k, v := range s.wallets {
		c.wallets[k] = v
	}
	for k, v := range s.beneficiaries {
		c.beneficiaries[k] = v
	}
	for k, v := range s.splitRules {
		c.splitRules[k] = v
	}
	for k, v := range s.incomingPayments {
		c.incomingPayments[k] = v
	}
	for k, v := range s.payCycles {
		c.payCycles[k] = v
	}
	for k, v := range s.ledgerAccounts {
		c.ledgerAccounts[k] = v
	}
	for k, v := range s.ledgerTxs {
		entriesCopy := make([]domain.LedgerEntry, len(v.Entries))
		copy(entriesCopy, v.Entries)
		v.Entries = entriesCopy
		c.ledgerTxs[k] = v
	}
	for k, v := range s.transfers {
		c.transfers[k] = v
	}
	for k, v := range s.notifPrefs {
		c.notifPrefs[k] = v
	}
	for k, v := range s.idempotencyRecords {
		bodyCopy := append([]byte(nil), v.ResponseBody...)
		v.ResponseBody = bodyCopy
		c.idempotencyRecords[k] = v
	}
	for k, v := range s.webhookEvents {
		pCopy := append([]byte(nil), v.Payload...)
		v.Payload = pCopy
		c.webhookEvents[k] = v
	}
	c.transferAttempts = append([]domain.TransferAttempt(nil), s.transferAttempts...)
	c.sweepRuns = append([]domain.SweepRun(nil), s.sweepRuns...)
	c.payCyclePayments = append([]domain.PayCyclePayment(nil), s.payCyclePayments...)
	c.cycleAllocations = append([]domain.PayCycleAllocation(nil), s.cycleAllocations...)
	c.notifications = append([]domain.Notification(nil), s.notifications...)
	c.auditLogs = append([]domain.AuditLog(nil), s.auditLogs...)
	return c
}

func (m *MemoryStore) SeedCollectionAccount(ca domain.CollectionAccount) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.collectionAccounts[ca.ID] = ca
}

func (m *MemoryStore) SnapshotAuditLogs() []domain.AuditLog {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.AuditLog(nil), m.state.auditLogs...)
}

func (m *MemoryStore) SeedProfile(p domain.Profile) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.profiles[p.ID] = p
}

func (m *MemoryStore) SeedBeneficiary(b domain.Beneficiary) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.beneficiaries[b.ID] = b
}

func (m *MemoryStore) SeedSplitRule(r domain.SplitRule) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.splitRules[r.ID] = r
}

func (m *MemoryStore) SeedWallet(w domain.Wallet) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w.ID == "" {
		w.ID = newID("wal")
	}
	if w.Currency == "" {
		w.Currency = "NGN"
	}
	m.state.wallets[w.ID] = w
}

func (m *MemoryStore) SeedIncomingPayment(p domain.IncomingPayment) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.incomingPayments[p.ID] = p
}

func (m *MemoryStore) SnapshotLedgerTransactions() []domain.LedgerTransaction {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.LedgerTransaction, 0, len(m.state.ledgerTxs))
	for _, tx := range m.state.ledgerTxs {
		out = append(out, tx)
	}
	return out
}

func (m *MemoryStore) SnapshotTransfers() []domain.Transfer {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Transfer, 0, len(m.state.transfers))
	for _, tr := range m.state.transfers {
		out = append(out, tr)
	}
	return out
}

func (m *MemoryStore) SnapshotWallets(userID string) map[domain.WalletType]domain.Wallet {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[domain.WalletType]domain.Wallet)
	for _, w := range m.state.wallets {
		if w.UserID == userID {
			out[w.WalletType] = w
		}
	}
	return out
}

func (m *MemoryStore) SnapshotWalletByID(walletID string) (domain.Wallet, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.state.wallets[walletID]
	return w, ok
}

func (m *MemoryStore) SnapshotNotifications(userID string) []domain.Notification {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Notification
	for _, n := range m.state.notifications {
		if n.UserID == userID {
			out = append(out, n)
		}
	}
	return out
}

// WithTx executes fn against a cloned state snapshot and commits only if fn returns nil.
func (m *MemoryStore) WithTx(_ context.Context, fn func(tx TxStore) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tx := &memoryTx{state: m.state.clone()}
	if err := fn(tx); err != nil {
		return err
	}
	m.state = tx.state
	return nil
}

type memoryTx struct {
	state memoryState
}

func (t *memoryTx) GetProfile(_ context.Context, userID string) (domain.Profile, error) {
	p, ok := t.state.profiles[userID]
	if !ok {
		return domain.Profile{}, domain.ErrNotFound
	}
	return p, nil
}

func (t *memoryTx) GetOrCreateMainWallet(_ context.Context, userID string) (domain.Wallet, error) {
	for _, w := range t.state.wallets {
		if w.UserID == userID && w.WalletType == domain.WalletMain {
			return w, nil
		}
	}
	now := time.Now().UTC()
	w := domain.Wallet{
		ID:         newID("wal"),
		UserID:     userID,
		WalletType: domain.WalletMain,
		Currency:   "NGN",
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	t.state.wallets[w.ID] = w
	return w, nil
}

func (t *memoryTx) GetWalletByID(_ context.Context, userID, walletID string) (domain.Wallet, error) {
	w, ok := t.state.wallets[walletID]
	if !ok || w.UserID != userID {
		return domain.Wallet{}, domain.ErrNotFound
	}
	return w, nil
}

func (t *memoryTx) UpdateWalletBalances(_ context.Context, wallet domain.Wallet) error {
	if wallet.AvailableKobo < 0 || wallet.ReservedKobo < 0 {
		return fmt.Errorf("%w: wallet balance cannot be negative", domain.ErrInsufficientFunds)
	}
	existing, ok := t.state.wallets[wallet.ID]
	if !ok || existing.UserID != wallet.UserID {
		return domain.ErrNotFound
	}
	wallet.UpdatedAt = time.Now().UTC()
	t.state.wallets[wallet.ID] = wallet
	return nil
}

func (t *memoryTx) ListActiveSplitRules(_ context.Context, userID string) ([]domain.SplitRule, error) {
	var rules []domain.SplitRule
	for _, r := range t.state.splitRules {
		if r.UserID == userID && r.IsRuleActive() {
			rules = append(rules, r)
		}
	}
	return rules, nil
}

func (t *memoryTx) GetIncomingPayment(_ context.Context, userID, incomingPaymentID string) (domain.IncomingPayment, error) {
	p, ok := t.state.incomingPayments[incomingPaymentID]
	if !ok || p.UserID != userID {
		return domain.IncomingPayment{}, domain.ErrNotFound
	}
	return p, nil
}

func (t *memoryTx) SaveIncomingPayment(_ context.Context, payment domain.IncomingPayment) error {
	for _, existing := range t.state.incomingPayments {
		if existing.ID != payment.ID && existing.Provider == payment.Provider && existing.ProviderReference == payment.ProviderReference {
			return fmt.Errorf("%w: duplicate provider_reference %s", domain.ErrDuplicateEvent, payment.ProviderReference)
		}
	}
	t.state.incomingPayments[payment.ID] = payment
	return nil
}

func (t *memoryTx) GetPayCycleByIncomingPayment(_ context.Context, incomingPaymentID string) (domain.PayCycle, error) {
	for _, c := range t.state.payCycles {
		if c.IncomingPaymentID == incomingPaymentID && (c.TriggerType == "" || c.TriggerType == domain.TriggerAutomatic) {
			return c, nil
		}
	}
	return domain.PayCycle{}, domain.ErrNotFound
}

func (t *memoryTx) GetPayCycleByIdempotencyKey(_ context.Context, idempotencyKey string) (domain.PayCycle, error) {
	for _, c := range t.state.payCycles {
		if c.IdempotencyKey == idempotencyKey {
			return c, nil
		}
	}
	return domain.PayCycle{}, domain.ErrNotFound
}

func (t *memoryTx) CreatePayCycle(_ context.Context, cycle domain.PayCycle) error {
	for _, existing := range t.state.payCycles {
		if existing.IdempotencyKey == cycle.IdempotencyKey {
			return fmt.Errorf("%w: duplicate pay cycle", domain.ErrDuplicatePayCycle)
		}
		if (cycle.TriggerType == "" || cycle.TriggerType == domain.TriggerAutomatic) &&
			existing.IncomingPaymentID == cycle.IncomingPaymentID &&
			(existing.TriggerType == "" || existing.TriggerType == domain.TriggerAutomatic) {
			return fmt.Errorf("%w: duplicate automatic pay cycle", domain.ErrDuplicatePayCycle)
		}
	}
	t.state.payCycles[cycle.ID] = cycle
	return nil
}

func (t *memoryTx) UpdatePayCycle(_ context.Context, cycle domain.PayCycle) error {
	if _, ok := t.state.payCycles[cycle.ID]; !ok {
		return domain.ErrNotFound
	}
	t.state.payCycles[cycle.ID] = cycle
	return nil
}

func (t *memoryTx) GetOrCreateLedgerAccount(_ context.Context, userID string, accountType domain.LedgerAccountType) (domain.LedgerAccount, error) {
	key := userID + ":" + string(accountType)
	if acc, ok := t.state.ledgerAccounts[key]; ok {
		return acc, nil
	}
	acc := domain.LedgerAccount{
		ID:          newID("lacc"),
		UserID:      userID,
		AccountType: accountType,
		Name:        string(accountType),
		Currency:    "NGN",
		CreatedAt:   time.Now().UTC(),
	}
	t.state.ledgerAccounts[key] = acc
	return acc, nil
}

func (t *memoryTx) GetOrCreateWalletLedgerAccount(_ context.Context, userID, walletID string) (domain.LedgerAccount, error) {
	key := "wallet:" + walletID
	if acc, ok := t.state.ledgerAccounts[key]; ok {
		return acc, nil
	}
	acc := domain.LedgerAccount{
		ID:          newID("lacc"),
		UserID:      userID,
		WalletID:    walletID,
		AccountType: domain.LedgerUserSavings,
		Name:        "wallet:" + walletID,
		Currency:    "NGN",
		CreatedAt:   time.Now().UTC(),
	}
	t.state.ledgerAccounts[key] = acc
	return acc, nil
}

func (t *memoryTx) GetLedgerTransactionByIdempotencyKey(_ context.Context, idempotencyKey string) (domain.LedgerTransaction, error) {
	for _, tx := range t.state.ledgerTxs {
		if tx.IdempotencyKey == idempotencyKey {
			return tx, nil
		}
	}
	return domain.LedgerTransaction{}, domain.ErrNotFound
}

func (t *memoryTx) PostLedgerTransaction(_ context.Context, tx domain.LedgerTransaction) error {
	if err := tx.Validate(); err != nil {
		return err
	}
	for _, existing := range t.state.ledgerTxs {
		if existing.IdempotencyKey == tx.IdempotencyKey {
			return fmt.Errorf("%w: duplicate ledger idempotency_key", domain.ErrDuplicateEvent)
		}
	}
	if tx.ID == "" {
		tx.ID = newID("ltx")
	}
	if tx.CreatedAt.IsZero() {
		tx.CreatedAt = time.Now().UTC()
	}
	for i := range tx.Entries {
		if tx.Entries[i].ID == "" {
			tx.Entries[i].ID = newID("le")
		}
		tx.Entries[i].TransactionID = tx.ID
		if tx.Entries[i].CreatedAt.IsZero() {
			tx.Entries[i].CreatedAt = tx.CreatedAt
		}
	}
	t.state.ledgerTxs[tx.ID] = tx
	return nil
}

func (t *memoryTx) GetTransfer(_ context.Context, transferID string) (domain.Transfer, error) {
	tr, ok := t.state.transfers[transferID]
	if !ok {
		return domain.Transfer{}, domain.ErrNotFound
	}
	return tr, nil
}

func (t *memoryTx) GetTransferByIdempotencyKey(_ context.Context, idempotencyKey string) (domain.Transfer, error) {
	for _, tr := range t.state.transfers {
		if tr.IdempotencyKey == idempotencyKey {
			return tr, nil
		}
	}
	return domain.Transfer{}, domain.ErrNotFound
}

func (t *memoryTx) CreateTransfer(_ context.Context, transfer domain.Transfer) error {
	for _, existing := range t.state.transfers {
		if existing.IdempotencyKey == transfer.IdempotencyKey {
			return fmt.Errorf("%w: duplicate transfer idempotency_key", domain.ErrDuplicateEvent)
		}
		if existing.PayCycleID == transfer.PayCycleID && existing.BeneficiaryID == transfer.BeneficiaryID && existing.SplitRuleID == transfer.SplitRuleID {
			return fmt.Errorf("%w: duplicate transfer for pay_cycle/beneficiary/rule", domain.ErrDuplicateEvent)
		}
	}
	t.state.transfers[transfer.ID] = transfer
	return nil
}

func (t *memoryTx) UpdateTransfer(_ context.Context, transfer domain.Transfer) error {
	if _, ok := t.state.transfers[transfer.ID]; !ok {
		return domain.ErrNotFound
	}
	transfer.UpdatedAt = time.Now().UTC()
	t.state.transfers[transfer.ID] = transfer
	return nil
}

func (t *memoryTx) CreateNotification(ctx context.Context, n domain.Notification) error {
	_, err := t.CreateNotificationReturningID(ctx, n)
	return err
}

func (t *memoryTx) CreateNotificationReturningID(_ context.Context, n domain.Notification) (domain.Notification, error) {
	if n.DedupeKey != "" {
		for _, existing := range t.state.notifications {
			if existing.DedupeKey == n.DedupeKey {
				return domain.Notification{}, domain.ErrDuplicateEvent
			}
		}
	}
	if n.ID == "" {
		n.ID = newID("notif")
	}
	if n.EmailStatus == "" {
		n.EmailStatus = "none"
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	t.state.notifications = append(t.state.notifications, n)
	return n, nil
}

func (t *memoryTx) CreateEmailJob(_ context.Context, job domain.EmailJob) (domain.EmailJob, error) {
	for _, existing := range t.state.emailJobs {
		if existing.DedupeKey == job.DedupeKey {
			return domain.EmailJob{}, domain.ErrDuplicateEvent
		}
	}
	if job.ID == "" {
		job.ID = newID("ejob")
	}
	if job.Status == "" {
		job.Status = "pending"
	}
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = 5
	}
	now := time.Now().UTC()
	if job.NextAttemptAt.IsZero() {
		job.NextAttemptAt = now
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = now
	}
	job.UpdatedAt = now
	t.state.emailJobs[job.ID] = job
	return job, nil
}

func (t *memoryTx) ClaimDueEmailJobs(_ context.Context, limit int) ([]domain.EmailJob, error) {
	if limit <= 0 {
		limit = 20
	}
	now := time.Now().UTC()
	out := make([]domain.EmailJob, 0)
	for id, j := range t.state.emailJobs {
		if j.Status == "pending" && !j.NextAttemptAt.After(now) {
			j.Status = "processing"
			j.UpdatedAt = now
			t.state.emailJobs[id] = j
			out = append(out, j)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (t *memoryTx) MarkEmailJobSent(_ context.Context, jobID string) error {
	j, ok := t.state.emailJobs[jobID]
	if !ok {
		return domain.ErrNotFound
	}
	j.Status = "sent"
	j.Attempts++
	j.LastError = ""
	j.UpdatedAt = time.Now().UTC()
	t.state.emailJobs[jobID] = j
	if j.NotificationID != "" {
		for i := range t.state.notifications {
			if t.state.notifications[i].ID == j.NotificationID {
				t.state.notifications[i].EmailSent = true
				t.state.notifications[i].EmailStatus = "sent"
			}
		}
	}
	return nil
}

func (t *memoryTx) MarkEmailJobFailedOrRetry(_ context.Context, jobID string, attempts int, nextAttemptAt *time.Time, lastErr string, finalFailed bool) error {
	j, ok := t.state.emailJobs[jobID]
	if !ok {
		return domain.ErrNotFound
	}
	if finalFailed {
		j.Status = "failed"
	} else {
		j.Status = "pending"
	}
	j.Attempts = attempts
	if nextAttemptAt != nil {
		j.NextAttemptAt = *nextAttemptAt
	}
	j.LastError = lastErr
	j.UpdatedAt = time.Now().UTC()
	t.state.emailJobs[jobID] = j
	if finalFailed && j.NotificationID != "" {
		for i := range t.state.notifications {
			if t.state.notifications[i].ID == j.NotificationID {
				t.state.notifications[i].EmailSent = false
				t.state.notifications[i].EmailStatus = "failed"
			}
		}
	}
	return nil
}

func (t *memoryTx) CreateAuditLog(_ context.Context, log domain.AuditLog) error {
	if log.ID == "" {
		log.ID = newID("audit")
	}
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now().UTC()
	}
	t.state.auditLogs = append(t.state.auditLogs, log)
	return nil
}

func newID(_ string) string {
	return NewUUID()
}
