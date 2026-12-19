package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore is the production PostgreSQL implementation of PaySplitStore.
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// Ping verifies database connectivity for readiness checks.
func (s *PostgresStore) Ping(ctx context.Context) error {
	if s.pool == nil {
		return fmt.Errorf("database pool is nil")
	}
	return s.pool.Ping(ctx)
}

// WithTx executes fn inside a PostgreSQL transaction, rolling back on any error or panic.
func (s *PostgresStore) WithTx(ctx context.Context, fn func(tx TxStore) error) error {
	pgTx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.ReadCommitted,
	})
	if err != nil {
		return mapPGError(err)
	}

	committed := false
	defer func() {
		if !committed {
			_ = pgTx.Rollback(ctx)
		}
	}()

	storeTx := &postgresTx{tx: pgTx}
	if err := fn(storeTx); err != nil {
		return err
	}

	if err := pgTx.Commit(ctx); err != nil {
		return mapPGError(err)
	}
	committed = true
	return nil
}

type postgresTx struct {
	tx pgx.Tx
}

func (t *postgresTx) GetProfile(ctx context.Context, userID string) (domain.Profile, error) {
	var p domain.Profile
	var role, kycStatus string
	var salaryDay sql.NullInt32
	err := t.tx.QueryRow(ctx, `
		SELECT id, email, full_name, phone, role, country, expected_salary_day, kyc_status, created_at, updated_at
		FROM profiles
		WHERE id = $1
		FOR UPDATE
	`, userID).Scan(&p.ID, &p.Email, &p.FullName, &p.Phone, &role, &p.Country, &salaryDay, &kycStatus, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return domain.Profile{}, mapPGError(err)
	}
	p.Role = domain.UserRole(role)
	if salaryDay.Valid {
		v := int(salaryDay.Int32)
		p.ExpectedSalaryDay = &v
	}
	p.KYCStatus = domain.KYCStatus(kycStatus)
	return p, nil
}

func (t *postgresTx) GetOrCreateMainWallet(ctx context.Context, userID string) (domain.Wallet, error) {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO wallets (id, user_id, wallet_type, name, category, currency, available_kobo, reserved_kobo)
		VALUES ($1, $2, 'main', 'Main Salary Account', 'Salary', 'NGN', 0, 0)
		ON CONFLICT (user_id) WHERE wallet_type = 'main' DO NOTHING
	`, NewUUID(), userID)
	if err != nil {
		return domain.Wallet{}, mapPGError(err)
	}

	return t.scanWalletRow(t.tx.QueryRow(ctx, `
		SELECT id, user_id, wallet_type, name, category, target_amount_kobo, description, currency, available_kobo, reserved_kobo, created_at, updated_at
		FROM wallets
		WHERE user_id = $1 AND wallet_type = 'main'
		FOR UPDATE
	`, userID))
}

func (t *postgresTx) GetWalletByID(ctx context.Context, userID, walletID string) (domain.Wallet, error) {
	return t.scanWalletRow(t.tx.QueryRow(ctx, `
		SELECT id, user_id, wallet_type, name, category, target_amount_kobo, description, currency, available_kobo, reserved_kobo, created_at, updated_at
		FROM wallets
		WHERE id = $1 AND user_id = $2
		FOR UPDATE
	`, walletID, userID))
}

func (t *postgresTx) scanWalletRow(row pgx.Row) (domain.Wallet, error) {
	var w domain.Wallet
	var wt string
	var targetKobo sql.NullInt64
	var avail, res int64
	if err := row.Scan(&w.ID, &w.UserID, &wt, &w.Name, &w.Category, &targetKobo, &w.Description, &w.Currency, &avail, &res, &w.CreatedAt, &w.UpdatedAt); err != nil {
		return domain.Wallet{}, mapPGError(err)
	}
	w.WalletType = domain.WalletType(wt)
	if targetKobo.Valid {
		k := domain.Kobo(targetKobo.Int64)
		w.TargetAmountKobo = &k
	}
	w.AvailableKobo = domain.Kobo(avail)
	w.ReservedKobo = domain.Kobo(res)
	return w, nil
}

func (t *postgresTx) UpdateWalletBalances(ctx context.Context, wallet domain.Wallet) error {
	if wallet.AvailableKobo < 0 || wallet.ReservedKobo < 0 {
		return fmt.Errorf("%w: wallet balance cannot be negative", domain.ErrInsufficientFunds)
	}
	tag, err := t.tx.Exec(ctx, `
		UPDATE wallets
		SET available_kobo = $1, reserved_kobo = $2, updated_at = NOW()
		WHERE id = $3 AND user_id = $4
	`, int64(wallet.AvailableKobo), int64(wallet.ReservedKobo), wallet.ID, wallet.UserID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) ListActiveSplitRules(ctx context.Context, userID string) ([]domain.SplitRule, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, name, target_type, wallet_id, beneficiary_id, allocation_type,
		       fixed_amount_kobo, percentage_bps, priority, status, is_active, created_at, updated_at
		FROM split_rules
		WHERE user_id = $1 AND status = 'active' AND is_active = TRUE
		ORDER BY priority ASC, created_at ASC, id ASC
	`, userID)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var rules []domain.SplitRule
	for rows.Next() {
		var r domain.SplitRule
		var targetType, allocType, status string
		var walletID, benID sql.NullString
		var fixedKobo int64
		var pctBps int64
		if err := rows.Scan(
			&r.ID, &r.UserID, &r.Name, &targetType, &walletID, &benID, &allocType,
			&fixedKobo, &pctBps, &r.Priority, &status, &r.IsActive, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		r.TargetType = domain.TargetType(targetType)
		r.AllocationType = domain.AllocationType(allocType)
		r.WalletID = walletID.String
		r.BeneficiaryID = benID.String
		r.FixedAmountKobo = domain.Kobo(fixedKobo)
		r.PercentageBps = domain.BasisPoints(pctBps)
		r.Status = domain.RuleStatus(status)
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		return nil, mapPGError(err)
	}
	return rules, nil
}

func (t *postgresTx) GetIncomingPayment(ctx context.Context, userID, incomingPaymentID string) (domain.IncomingPayment, error) {
	var p domain.IncomingPayment
	var amountKobo, allocatedKobo int64
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, collection_account_id, provider, provider_reference,
		       amount_kobo, allocated_kobo, currency, status, confirmed_at, created_at
		FROM incoming_payments
		WHERE id = $1 AND user_id = $2
		FOR UPDATE
	`, incomingPaymentID, userID).Scan(
		&p.ID, &p.UserID, &p.CollectionAccountID, &p.Provider, &p.ProviderReference,
		&amountKobo, &allocatedKobo, &p.Currency, &p.Status, &p.ConfirmedAt, &p.CreatedAt,
	)
	if err != nil {
		return domain.IncomingPayment{}, mapPGError(err)
	}
	p.AmountKobo = domain.Kobo(amountKobo)
	p.AllocatedKobo = domain.Kobo(allocatedKobo)
	return p, nil
}

func (t *postgresTx) SaveIncomingPayment(ctx context.Context, payment domain.IncomingPayment) error {
	if payment.ID == "" {
		payment.ID = NewUUID()
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO incoming_payments (
			id, user_id, collection_account_id, provider, provider_reference,
			amount_kobo, fee_kobo, allocated_kobo, currency, status, confirmed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, payment.ID, payment.UserID, payment.CollectionAccountID, payment.Provider,
		payment.ProviderReference, int64(payment.AmountKobo), int64(payment.FeeKobo), int64(payment.AllocatedKobo), payment.Currency,
		payment.Status, payment.ConfirmedAt,
	)
	return mapPGError(err)
}

func (t *postgresTx) GetPayCycleByIncomingPayment(ctx context.Context, incomingPaymentID string) (domain.PayCycle, error) {
	return t.scanPayCycle(ctx, `
		SELECT id, user_id, incoming_payment_id, idempotency_key, trigger_type, status,
		       total_amount_kobo, allocated_kobo, unallocated_kobo, created_at, completed_at
		FROM pay_cycles
		WHERE incoming_payment_id = $1 AND trigger_type = 'automatic'
	`, incomingPaymentID)
}

func (t *postgresTx) GetPayCycleByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.PayCycle, error) {
	return t.scanPayCycle(ctx, `
		SELECT id, user_id, incoming_payment_id, idempotency_key, trigger_type, status,
		       total_amount_kobo, allocated_kobo, unallocated_kobo, created_at, completed_at
		FROM pay_cycles
		WHERE idempotency_key = $1
	`, idempotencyKey)
}

func (t *postgresTx) scanPayCycle(ctx context.Context, query string, arg ...any) (domain.PayCycle, error) {
	var c domain.PayCycle
	var incPaymentID sql.NullString
	var triggerType, status string
	var total, alloc, unalloc int64
	err := t.tx.QueryRow(ctx, query, arg...).Scan(
		&c.ID, &c.UserID, &incPaymentID, &c.IdempotencyKey, &triggerType, &status,
		&total, &alloc, &unalloc, &c.CreatedAt, &c.CompletedAt,
	)
	if err != nil {
		return domain.PayCycle{}, mapPGError(err)
	}
	c.IncomingPaymentID = incPaymentID.String
	c.TriggerType = domain.TriggerType(triggerType)
	c.Status = domain.PayCycleStatus(status)
	c.TotalAmountKobo = domain.Kobo(total)
	c.AllocatedKobo = domain.Kobo(alloc)
	c.UnallocatedKobo = domain.Kobo(unalloc)
	return c, nil
}

func (t *postgresTx) CreatePayCycle(ctx context.Context, cycle domain.PayCycle) error {
	if cycle.ID == "" {
		cycle.ID = NewUUID()
	}
	triggerType := string(cycle.TriggerType)
	if triggerType == "" {
		triggerType = string(domain.TriggerAutomatic)
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO pay_cycles (
			id, user_id, incoming_payment_id, idempotency_key, trigger_type, status,
			total_amount_kobo, allocated_kobo, unallocated_kobo, created_at, completed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, cycle.ID, cycle.UserID, nullableUUID(cycle.IncomingPaymentID), cycle.IdempotencyKey, triggerType,
		string(cycle.Status), int64(cycle.TotalAmountKobo), int64(cycle.AllocatedKobo),
		int64(cycle.UnallocatedKobo), cycle.CreatedAt, cycle.CompletedAt,
	)
	return mapPGError(err)
}

func (t *postgresTx) UpdatePayCycle(ctx context.Context, cycle domain.PayCycle) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE pay_cycles
		SET status = $1, allocated_kobo = $2, unallocated_kobo = $3, completed_at = $4
		WHERE id = $5 AND user_id = $6
	`, string(cycle.Status), int64(cycle.AllocatedKobo), int64(cycle.UnallocatedKobo),
		cycle.CompletedAt, cycle.ID, cycle.UserID,
	)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) GetOrCreateLedgerAccount(ctx context.Context, userID string, accountType domain.LedgerAccountType) (domain.LedgerAccount, error) {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO ledger_accounts (id, user_id, account_type, name, currency)
		VALUES ($1, $2, $3, $4, 'NGN')
		ON CONFLICT (user_id, account_type) WHERE user_id IS NOT NULL AND wallet_id IS NULL DO NOTHING
	`, NewUUID(), userID, string(accountType), string(accountType))
	if err != nil {
		return domain.LedgerAccount{}, mapPGError(err)
	}

	var acc domain.LedgerAccount
	var accType string
	err = t.tx.QueryRow(ctx, `
		SELECT id, user_id, account_type, name, currency, created_at
		FROM ledger_accounts
		WHERE user_id = $1 AND account_type = $2 AND wallet_id IS NULL
	`, userID, string(accountType)).Scan(&acc.ID, &acc.UserID, &accType, &acc.Name, &acc.Currency, &acc.CreatedAt)
	if err != nil {
		return domain.LedgerAccount{}, mapPGError(err)
	}
	acc.AccountType = domain.LedgerAccountType(accType)
	return acc, nil
}

func (t *postgresTx) GetOrCreateWalletLedgerAccount(ctx context.Context, userID, walletID string) (domain.LedgerAccount, error) {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO ledger_accounts (id, user_id, wallet_id, account_type, name, currency)
		VALUES ($1, $2, $3, 'user_savings', $4, 'NGN')
		ON CONFLICT (wallet_id) WHERE wallet_id IS NOT NULL DO NOTHING
	`, NewUUID(), userID, walletID, "wallet:"+walletID)
	if err != nil {
		return domain.LedgerAccount{}, mapPGError(err)
	}

	var acc domain.LedgerAccount
	var accType string
	err = t.tx.QueryRow(ctx, `
		SELECT id, user_id, wallet_id, account_type, name, currency, created_at
		FROM ledger_accounts
		WHERE wallet_id = $1 AND user_id = $2
	`, walletID, userID).Scan(&acc.ID, &acc.UserID, &acc.WalletID, &accType, &acc.Name, &acc.Currency, &acc.CreatedAt)
	if err != nil {
		return domain.LedgerAccount{}, mapPGError(err)
	}
	acc.AccountType = domain.LedgerAccountType(accType)
	return acc, nil
}

func (t *postgresTx) GetLedgerTransactionByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.LedgerTransaction, error) {
	var ltx domain.LedgerTransaction
	var payCycleID sql.NullString
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, pay_cycle_id, idempotency_key, description, reference, created_at
		FROM ledger_transactions
		WHERE idempotency_key = $1
	`, idempotencyKey).Scan(&ltx.ID, &ltx.UserID, &payCycleID, &ltx.IdempotencyKey, &ltx.Description, &ltx.Reference, &ltx.CreatedAt)
	if err != nil {
		return domain.LedgerTransaction{}, mapPGError(err)
	}
	ltx.PayCycleID = payCycleID.String
	return ltx, nil
}

func (t *postgresTx) PostLedgerTransaction(ctx context.Context, ltx domain.LedgerTransaction) error {
	if err := ltx.Validate(); err != nil {
		return err
	}
	if ltx.ID == "" {
		ltx.ID = NewUUID()
	}
	if ltx.CreatedAt.IsZero() {
		ltx.CreatedAt = time.Now().UTC()
	}

	_, err := t.tx.Exec(ctx, `
		INSERT INTO ledger_transactions (id, user_id, pay_cycle_id, idempotency_key, description, reference, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, ltx.ID, ltx.UserID, nullableUUID(ltx.PayCycleID), ltx.IdempotencyKey, ltx.Description, ltx.Reference, ltx.CreatedAt)
	if err != nil {
		return mapPGError(err)
	}

	for _, entry := range ltx.Entries {
		entryID := entry.ID
		if entryID == "" {
			entryID = NewUUID()
		}
		_, err := t.tx.Exec(ctx, `
			INSERT INTO ledger_entries (id, transaction_id, ledger_account_id, entry_type, amount_kobo, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, entryID, ltx.ID, entry.LedgerAccountID, string(entry.EntryType), int64(entry.AmountKobo), ltx.CreatedAt)
		if err != nil {
			return mapPGError(err)
		}
	}

	return nil
}

func (t *postgresTx) GetTransfer(ctx context.Context, transferID string) (domain.Transfer, error) {
	return t.scanTransfer(ctx, `
		SELECT id, user_id, pay_cycle_id, beneficiary_id, split_rule_id, amount_kobo,
		       idempotency_key, provider, provider_reference, fee_kobo, attempt_count, next_retry_at,
		       status, sub_status, failure_reason, initiated_at, completed_at, created_at, updated_at
		FROM transfers
		WHERE id = $1
		FOR UPDATE
	`, transferID)
}

func (t *postgresTx) GetTransferByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.Transfer, error) {
	return t.scanTransfer(ctx, `
		SELECT id, user_id, pay_cycle_id, beneficiary_id, split_rule_id, amount_kobo,
		       idempotency_key, provider, provider_reference, fee_kobo, attempt_count, next_retry_at,
		       status, sub_status, failure_reason, initiated_at, completed_at, created_at, updated_at
		FROM transfers
		WHERE idempotency_key = $1
	`, idempotencyKey)
}

func (t *postgresTx) scanTransfer(ctx context.Context, query string, arg any) (domain.Transfer, error) {
	var tr domain.Transfer
	var splitRuleID, providerRef sql.NullString
	var status string
	var amountKobo, feeKobo int64
	err := t.tx.QueryRow(ctx, query, arg).Scan(
		&tr.ID, &tr.UserID, &tr.PayCycleID, &tr.BeneficiaryID, &splitRuleID, &amountKobo,
		&tr.IdempotencyKey, &tr.Provider, &providerRef, &feeKobo, &tr.AttemptCount, &tr.NextRetryAt,
		&status, &tr.SubStatus, &tr.FailureReason, &tr.InitiatedAt, &tr.CompletedAt, &tr.CreatedAt, &tr.UpdatedAt,
	)
	if err != nil {
		return domain.Transfer{}, mapPGError(err)
	}
	tr.SplitRuleID = splitRuleID.String
	tr.ProviderReference = providerRef.String
	tr.Status = domain.TransferStatus(status)
	tr.AmountKobo = domain.Kobo(amountKobo)
	tr.FeeKobo = domain.Kobo(feeKobo)
	return tr, nil
}

func (t *postgresTx) CreateTransfer(ctx context.Context, transfer domain.Transfer) error {
	if transfer.ID == "" {
		transfer.ID = NewUUID()
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO transfers (
			id, user_id, pay_cycle_id, beneficiary_id, split_rule_id, amount_kobo,
			idempotency_key, provider, provider_reference, status, failure_reason,
			initiated_at, completed_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
	`, transfer.ID, transfer.UserID, transfer.PayCycleID, transfer.BeneficiaryID,
		nullableUUID(transfer.SplitRuleID), int64(transfer.AmountKobo), transfer.IdempotencyKey,
		transfer.Provider, nullableText(transfer.ProviderReference), string(transfer.Status),
		transfer.FailureReason, transfer.InitiatedAt, transfer.CompletedAt,
		transfer.CreatedAt, transfer.UpdatedAt,
	)
	return mapPGError(err)
}

func (t *postgresTx) UpdateTransfer(ctx context.Context, transfer domain.Transfer) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE transfers
		SET provider_reference = $1, fee_kobo = $2, attempt_count = $3, next_retry_at = $4,
		    status = $5, sub_status = $6, failure_reason = $7, initiated_at = $8, completed_at = $9, updated_at = NOW()
		WHERE id = $10 AND user_id = $11
	`, nullableText(transfer.ProviderReference), int64(transfer.FeeKobo), transfer.AttemptCount, transfer.NextRetryAt,
		string(transfer.Status), transfer.SubStatus, transfer.FailureReason, transfer.InitiatedAt, transfer.CompletedAt,
		transfer.ID, transfer.UserID,
	)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) CreateNotification(ctx context.Context, n domain.Notification) error {
	_, err := t.CreateNotificationReturningID(ctx, n)
	return err
}

func (t *postgresTx) CreateNotificationReturningID(ctx context.Context, n domain.Notification) (domain.Notification, error) {
	if n.ID == "" {
		n.ID = NewUUID()
	}
	if n.EmailStatus == "" {
		n.EmailStatus = "none"
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO notifications (id, user_id, type, title, message, channel, is_read, email_sent, email_status, dedupe_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, n.ID, n.UserID, n.Type, n.Title, n.Message, n.Channel, n.IsRead, n.EmailSent, n.EmailStatus, nullableText(n.DedupeKey))
	return n, mapPGError(err)
}

func (t *postgresTx) CreateEmailJob(ctx context.Context, job domain.EmailJob) (domain.EmailJob, error) {
	if job.ID == "" {
		job.ID = NewUUID()
	}
	if job.Status == "" {
		job.Status = "pending"
	}
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = 5
	}
	if job.NextAttemptAt.IsZero() {
		job.NextAttemptAt = time.Now().UTC()
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO email_jobs (
			id, notification_id, user_id, dedupe_key, to_email, to_name, subject, text_body, html_body,
			status, attempts, max_attempts, next_attempt_at, last_error
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`, job.ID, nullableUUID(job.NotificationID), job.UserID, job.DedupeKey, job.ToEmail, job.ToName, job.Subject, job.TextBody, job.HTMLBody,
		job.Status, job.Attempts, job.MaxAttempts, job.NextAttemptAt, job.LastError)
	return job, mapPGError(err)
}

func (t *postgresTx) ClaimDueEmailJobs(ctx context.Context, limit int) ([]domain.EmailJob, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := t.tx.Query(ctx, `
		WITH due AS (
			SELECT id FROM email_jobs
			WHERE status = 'pending' AND next_attempt_at <= NOW()
			ORDER BY next_attempt_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE email_jobs ej
		SET status = 'processing', updated_at = NOW()
		FROM due
		WHERE ej.id = due.id
		RETURNING ej.id, COALESCE(ej.notification_id::text, ''), ej.user_id, ej.dedupe_key, ej.to_email, ej.to_name,
		          ej.subject, ej.text_body, ej.html_body, ej.status, ej.attempts, ej.max_attempts,
		          ej.next_attempt_at, ej.last_error, ej.created_at, ej.updated_at
	`, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()
	out := make([]domain.EmailJob, 0)
	for rows.Next() {
		var j domain.EmailJob
		if err := rows.Scan(
			&j.ID, &j.NotificationID, &j.UserID, &j.DedupeKey, &j.ToEmail, &j.ToName,
			&j.Subject, &j.TextBody, &j.HTMLBody, &j.Status, &j.Attempts, &j.MaxAttempts,
			&j.NextAttemptAt, &j.LastError, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		out = append(out, j)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) MarkEmailJobSent(ctx context.Context, jobID string) error {
	var notifID string
	err := t.tx.QueryRow(ctx, `
		UPDATE email_jobs
		SET status = 'sent', attempts = attempts + 1, last_error = '', updated_at = NOW()
		WHERE id = $1
		RETURNING COALESCE(notification_id::text, '')
	`, jobID).Scan(&notifID)
	if err != nil {
		return mapPGError(err)
	}
	if notifID != "" {
		_, err = t.tx.Exec(ctx, `
			UPDATE notifications SET email_sent = TRUE, email_status = 'sent' WHERE id = $1
		`, notifID)
		if err != nil {
			return mapPGError(err)
		}
	}
	return nil
}

func (t *postgresTx) MarkEmailJobFailedOrRetry(ctx context.Context, jobID string, attempts int, nextAttemptAt *time.Time, lastErr string, finalFailed bool) error {
	nextStatus := "pending"
	if finalFailed {
		nextStatus = "failed"
	}
	nextAt := time.Now().UTC()
	if nextAttemptAt != nil {
		nextAt = *nextAttemptAt
	}
	var notifID string
	err := t.tx.QueryRow(ctx, `
		UPDATE email_jobs
		SET status = $2, attempts = $3, next_attempt_at = $4, last_error = $5, updated_at = NOW()
		WHERE id = $1
		RETURNING COALESCE(notification_id::text, '')
	`, jobID, nextStatus, attempts, nextAt, lastErr).Scan(&notifID)
	if err != nil {
		return mapPGError(err)
	}
	if finalFailed && notifID != "" {
		_, err = t.tx.Exec(ctx, `
			UPDATE notifications SET email_sent = FALSE, email_status = 'failed' WHERE id = $1
		`, notifID)
		if err != nil {
			return mapPGError(err)
		}
	}
	return nil
}

func (t *postgresTx) CreateAuditLog(ctx context.Context, log domain.AuditLog) error {
	if log.ID == "" {
		log.ID = NewUUID()
	}
	metaBytes, err := json.Marshal(log.Metadata)
	if err != nil || log.Metadata == nil {
		metaBytes = []byte("{}")
	}
	_, err = t.tx.Exec(ctx, `
		INSERT INTO audit_logs (id, user_id, actor_type, action, resource_type, resource_id, metadata, ip_address)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8)
	`, log.ID, nullableUUID(log.UserID), log.ActorType, log.Action, log.ResourceType, log.ResourceID, string(metaBytes), log.IPAddress)
	return mapPGError(err)
}

func nullableUUID(val string) any {
	if val == "" {
		return nil
	}
	return val
}

func nullableText(val string) any {
	if val == "" {
		return nil
	}
	return val
}
