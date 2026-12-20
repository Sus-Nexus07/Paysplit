package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

// GetOrCreateProfile idempotently creates a customer profile on first authenticated request.
// Role is always initialized to 'user' and never taken from client-controlled claims.
func (t *postgresTx) GetOrCreateProfile(ctx context.Context, userID, email string) (domain.Profile, error) {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO profiles (id, email, role, country, kyc_status)
		VALUES ($1, $2, 'user', 'NG', 'unverified')
		ON CONFLICT (id) DO NOTHING
	`, userID, email)
	if err != nil {
		return domain.Profile{}, mapPGError(err)
	}
	return t.GetProfile(ctx, userID)
}

func (t *postgresTx) UpdateProfileSettings(ctx context.Context, userID, country, phone string, expectedSalaryDay *int) (domain.Profile, error) {
	var salaryDay any
	if expectedSalaryDay != nil {
		salaryDay = *expectedSalaryDay
	}
	tag, err := t.tx.Exec(ctx, `
		UPDATE profiles
		SET country = $1, phone = $2, expected_salary_day = $3, updated_at = NOW()
		WHERE id = $4
	`, country, phone, salaryDay, userID)
	if err != nil {
		return domain.Profile{}, mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.Profile{}, domain.ErrNotFound
	}
	return t.GetProfile(ctx, userID)
}

func (t *postgresTx) GetUserRole(ctx context.Context, userID string) (domain.UserRole, error) {
	var role string
	err := t.tx.QueryRow(ctx, `SELECT role FROM profiles WHERE id = $1`, userID).Scan(&role)
	if err != nil {
		return "", mapPGError(err)
	}
	return domain.UserRole(role), nil
}

func (t *postgresTx) GetCollectionAccount(ctx context.Context, userID string) (domain.CollectionAccount, error) {
	var ca domain.CollectionAccount
	var accountsRaw []byte
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, provider, account_number, bank_name, bank_code, account_name,
		       provider_reference, status, accounts, created_at, updated_at
		FROM collection_accounts
		WHERE user_id = $1
		ORDER BY created_at ASC
		LIMIT 1
	`, userID).Scan(
		&ca.ID, &ca.UserID, &ca.Provider, &ca.AccountNumber, &ca.BankName, &ca.BankCode,
		&ca.AccountName, &ca.ProviderReference, &ca.Status, &accountsRaw, &ca.CreatedAt, &ca.UpdatedAt,
	)
	if err != nil {
		return domain.CollectionAccount{}, mapPGError(err)
	}
	if len(accountsRaw) > 0 {
		_ = json.Unmarshal(accountsRaw, &ca.Accounts)
	}
	return ca, nil
}

func (t *postgresTx) CreateWallet(ctx context.Context, w domain.Wallet) (domain.Wallet, error) {
	if w.ID == "" {
		w.ID = NewUUID()
	}
	var target any
	if w.TargetAmountKobo != nil {
		target = int64(*w.TargetAmountKobo)
	}
	return t.scanWalletRow(t.tx.QueryRow(ctx, `
		INSERT INTO wallets (id, user_id, wallet_type, name, category, target_amount_kobo, description, currency, available_kobo, reserved_kobo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'NGN', 0, 0)
		RETURNING id, user_id, wallet_type, name, category, target_amount_kobo, description, currency, available_kobo, reserved_kobo, created_at, updated_at
	`, w.ID, w.UserID, string(w.WalletType), w.Name, w.Category, target, w.Description))
}

func (t *postgresTx) UpdateProfileKYCStatus(ctx context.Context, userID string, status domain.KYCStatus) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE profiles
		SET kyc_status = $1, updated_at = NOW()
		WHERE id = $2
	`, string(status), userID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) CreateKYCVerification(ctx context.Context, v domain.KYCVerification) (domain.KYCVerification, error) {
	if v.ID == "" {
		v.ID = NewUUID()
	}
	if v.Provider == "" {
		v.Provider = "dojah"
	}
	metaBytes, err := json.Marshal(v.Metadata)
	if err != nil {
		metaBytes = []byte("{}")
	}
	var status string
	err = t.tx.QueryRow(ctx, `
		INSERT INTO kyc_verifications (
			id, user_id, provider, verification_type, status, provider_reference,
			masked_id_number, failure_reason, metadata, verified_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10)
		RETURNING id, user_id, provider, verification_type, status, COALESCE(provider_reference, ''),
		          masked_id_number, failure_reason, verified_at, created_at, updated_at
	`, v.ID, v.UserID, v.Provider, v.VerificationType, string(v.Status),
		nullableText(v.ProviderReference), v.MaskedIDNumber, v.FailureReason, string(metaBytes), v.VerifiedAt,
	).Scan(
		&v.ID, &v.UserID, &v.Provider, &v.VerificationType, &status, &v.ProviderReference,
		&v.MaskedIDNumber, &v.FailureReason, &v.VerifiedAt, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return domain.KYCVerification{}, mapPGError(err)
	}
	v.Status = domain.KYCStatus(status)
	return v, nil
}

func (t *postgresTx) UpdateKYCVerification(ctx context.Context, v domain.KYCVerification) error {
	metaBytes, err := json.Marshal(v.Metadata)
	if err != nil {
		metaBytes = []byte("{}")
	}
	tag, err := t.tx.Exec(ctx, `
		UPDATE kyc_verifications
		SET status = $1, provider_reference = $2, failure_reason = $3,
		    metadata = $4::jsonb, verified_at = $5, updated_at = NOW()
		WHERE id = $6 AND user_id = $7
	`, string(v.Status), nullableText(v.ProviderReference), v.FailureReason, string(metaBytes), v.VerifiedAt, v.ID, v.UserID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) CountKYCVerifications(ctx context.Context, userID string) (int, error) {
	var cnt int
	err := t.tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM kyc_verifications
		WHERE user_id = $1 AND COALESCE(metadata->>'provider_unavailable', '') <> 'true'
	`, userID).Scan(&cnt)
	return cnt, mapPGError(err)
}

func (t *postgresTx) GetLatestKYCVerification(ctx context.Context, userID string) (domain.KYCVerification, error) {
	var v domain.KYCVerification
	var status string
	var metaRaw []byte
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, provider, verification_type, status, COALESCE(provider_reference, ''),
		       masked_id_number, failure_reason, metadata, verified_at, created_at, updated_at
		FROM kyc_verifications
		WHERE user_id = $1
		  AND COALESCE(metadata->>'provider_unavailable', '') <> 'true'
		ORDER BY created_at DESC
		LIMIT 1
	`, userID).Scan(
		&v.ID, &v.UserID, &v.Provider, &v.VerificationType, &status, &v.ProviderReference,
		&v.MaskedIDNumber, &v.FailureReason, &metaRaw, &v.VerifiedAt, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return domain.KYCVerification{}, mapPGError(err)
	}
	v.Status = domain.KYCStatus(status)
	if len(metaRaw) > 0 {
		_ = json.Unmarshal(metaRaw, &v.Metadata)
	}
	return v, nil
}

func (t *postgresTx) GetKYCVerificationByID(ctx context.Context, id string) (domain.KYCVerification, error) {
	var v domain.KYCVerification
	var status string
	var metaRaw []byte
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, provider, verification_type, status, COALESCE(provider_reference, ''),
		       masked_id_number, failure_reason, metadata, verified_at, created_at, updated_at
		FROM kyc_verifications
		WHERE id = $1
		FOR UPDATE
	`, id).Scan(
		&v.ID, &v.UserID, &v.Provider, &v.VerificationType, &status, &v.ProviderReference,
		&v.MaskedIDNumber, &v.FailureReason, &metaRaw, &v.VerifiedAt, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return domain.KYCVerification{}, mapPGError(err)
	}
	v.Status = domain.KYCStatus(status)
	if len(metaRaw) > 0 {
		_ = json.Unmarshal(metaRaw, &v.Metadata)
	}
	return v, nil
}

func (t *postgresTx) ListPendingKYCVerifications(ctx context.Context, limit, offset int) ([]domain.KYCVerification, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var total int
	if err := t.tx.QueryRow(ctx, `SELECT COUNT(*) FROM kyc_verifications WHERE status IN ('in_review', 'pending')`).Scan(&total); err != nil {
		return nil, 0, mapPGError(err)
	}
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, provider, verification_type, status, COALESCE(provider_reference, ''),
		       masked_id_number, failure_reason, metadata, verified_at, created_at, updated_at
		FROM kyc_verifications
		WHERE status IN ('in_review', 'pending')
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()
	var out []domain.KYCVerification
	for rows.Next() {
		var v domain.KYCVerification
		var status string
		var metaRaw []byte
		if err := rows.Scan(
			&v.ID, &v.UserID, &v.Provider, &v.VerificationType, &status, &v.ProviderReference,
			&v.MaskedIDNumber, &v.FailureReason, &metaRaw, &v.VerifiedAt, &v.CreatedAt, &v.UpdatedAt,
		); err != nil {
			return nil, 0, mapPGError(err)
		}
		v.Status = domain.KYCStatus(status)
		if len(metaRaw) > 0 {
			_ = json.Unmarshal(metaRaw, &v.Metadata)
		}
		out = append(out, v)
	}
	return out, total, mapPGError(rows.Err())
}

func (t *postgresTx) ListWallets(ctx context.Context, userID string) ([]domain.Wallet, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, wallet_type, name, category, target_amount_kobo, description, currency, available_kobo, reserved_kobo, created_at, updated_at
		FROM wallets
		WHERE user_id = $1
		ORDER BY CASE WHEN wallet_type = 'main' THEN 0 ELSE 1 END, created_at ASC, id ASC
	`, userID)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.Wallet
	for rows.Next() {
		w, err := t.scanWalletRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) UpdateWalletDetails(ctx context.Context, w domain.Wallet) (domain.Wallet, error) {
	var target any
	if w.TargetAmountKobo != nil {
		target = int64(*w.TargetAmountKobo)
	}
	return t.scanWalletRow(t.tx.QueryRow(ctx, `
		UPDATE wallets
		SET name = $1, category = $2, target_amount_kobo = $3, description = $4, updated_at = NOW()
		WHERE id = $5 AND user_id = $6 AND wallet_type <> 'main'
		RETURNING id, user_id, wallet_type, name, category, target_amount_kobo, description, currency, available_kobo, reserved_kobo, created_at, updated_at
	`, w.Name, w.Category, target, w.Description, w.ID, w.UserID))
}

func (t *postgresTx) DeleteWallet(ctx context.Context, userID, walletID string) error {
	w, err := t.GetWalletByID(ctx, userID, walletID)
	if err != nil {
		return err
	}
	if w.WalletType == domain.WalletMain {
		return fmt.Errorf("%w: main salary wallet cannot be deleted", domain.ErrInvalidRule)
	}
	if w.AvailableKobo != 0 || w.ReservedKobo != 0 {
		return domain.ErrWalletNotEmpty
	}
	var pendingCount int
	if err := t.tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM pay_cycle_allocations
		WHERE wallet_id = $1 AND user_id = $2 AND status = 'pending'
	`, walletID, userID).Scan(&pendingCount); err != nil {
		return mapPGError(err)
	}
	if pendingCount > 0 {
		return domain.ErrWalletNotEmpty
	}

	tag, err := t.tx.Exec(ctx, `DELETE FROM wallets WHERE id = $1 AND user_id = $2 AND wallet_type <> 'main'`, walletID, userID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) CreateBeneficiary(ctx context.Context, b domain.Beneficiary) (domain.Beneficiary, error) {
	if b.ID == "" {
		b.ID = NewUUID()
	}
	if b.Status == "" {
		b.Status = domain.BeneficiaryActive
	}
	var out domain.Beneficiary
	var status string
	err := t.tx.QueryRow(ctx, `
		INSERT INTO beneficiaries (id, user_id, name, category, bank_name, bank_code, account_number, account_name, name_verified, narration, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, user_id, name, category, bank_name, bank_code, account_number, account_name, name_verified, narration, status, created_at, updated_at
	`, b.ID, b.UserID, b.Name, b.Category, b.BankName, b.BankCode, b.AccountNumber, b.AccountName, b.NameVerified, b.Narration, string(b.Status)).Scan(
		&out.ID, &out.UserID, &out.Name, &out.Category, &out.BankName, &out.BankCode,
		&out.AccountNumber, &out.AccountName, &out.NameVerified, &out.Narration, &status, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.Beneficiary{}, mapPGError(err)
	}
	out.Status = domain.BeneficiaryStatus(status)
	return out, nil
}

func (t *postgresTx) ListBeneficiaries(ctx context.Context, userID string) ([]domain.Beneficiary, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, name, category, bank_name, bank_code, account_number, account_name, name_verified, narration, status, created_at, updated_at
		FROM beneficiaries
		WHERE user_id = $1 AND status <> 'archived'
		ORDER BY created_at DESC, id ASC
	`, userID)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.Beneficiary
	for rows.Next() {
		var b domain.Beneficiary
		var status string
		if err := rows.Scan(
			&b.ID, &b.UserID, &b.Name, &b.Category, &b.BankName, &b.BankCode,
			&b.AccountNumber, &b.AccountName, &b.NameVerified, &b.Narration, &status, &b.CreatedAt, &b.UpdatedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		b.Status = domain.BeneficiaryStatus(status)
		out = append(out, b)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) GetBeneficiaryByID(ctx context.Context, userID, beneficiaryID string) (domain.Beneficiary, error) {
	var b domain.Beneficiary
	var status string
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, name, category, bank_name, bank_code, account_number, account_name, name_verified, narration, status, created_at, updated_at
		FROM beneficiaries
		WHERE id = $1 AND user_id = $2
	`, beneficiaryID, userID).Scan(
		&b.ID, &b.UserID, &b.Name, &b.Category, &b.BankName, &b.BankCode,
		&b.AccountNumber, &b.AccountName, &b.NameVerified, &b.Narration, &status, &b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		return domain.Beneficiary{}, mapPGError(err)
	}
	b.Status = domain.BeneficiaryStatus(status)
	return b, nil
}

func (t *postgresTx) UpdateBeneficiary(ctx context.Context, b domain.Beneficiary) (domain.Beneficiary, error) {
	var out domain.Beneficiary
	var status string
	err := t.tx.QueryRow(ctx, `
		UPDATE beneficiaries
		SET name = $1, category = $2, bank_name = $3, bank_code = $4, account_number = $5,
		    account_name = $6, name_verified = $7, narration = $8, updated_at = NOW()
		WHERE id = $9 AND user_id = $10
		RETURNING id, user_id, name, category, bank_name, bank_code, account_number, account_name, name_verified, narration, status, created_at, updated_at
	`, b.Name, b.Category, b.BankName, b.BankCode, b.AccountNumber, b.AccountName, b.NameVerified, b.Narration, b.ID, b.UserID).Scan(
		&out.ID, &out.UserID, &out.Name, &out.Category, &out.BankName, &out.BankCode,
		&out.AccountNumber, &out.AccountName, &out.NameVerified, &out.Narration, &status, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.Beneficiary{}, mapPGError(err)
	}
	out.Status = domain.BeneficiaryStatus(status)
	return out, nil
}

func (t *postgresTx) DeleteBeneficiary(ctx context.Context, userID, beneficiaryID string) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE beneficiaries SET status = 'archived', updated_at = NOW()
		WHERE id = $1 AND user_id = $2
	`, beneficiaryID, userID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) CreateSplitRule(ctx context.Context, r domain.SplitRule) (domain.SplitRule, error) {
	if r.ID == "" {
		r.ID = NewUUID()
	}
	if r.Status == "" {
		r.Status = domain.RuleStatusDraft
	}
	isActive := r.Status == domain.RuleStatusActive
	var out domain.SplitRule
	var targetType, allocType, status string
	var walletID, benID sql.NullString
	var fixedKobo, pctBps int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO split_rules (
			id, user_id, name, target_type, wallet_id, beneficiary_id, allocation_type,
			fixed_amount_kobo, percentage_bps, priority, status, is_active
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, user_id, name, target_type, wallet_id, beneficiary_id, allocation_type,
		          fixed_amount_kobo, percentage_bps, priority, status, is_active, created_at, updated_at
	`, r.ID, r.UserID, r.Name, string(r.TargetType), nullableUUID(r.WalletID), nullableUUID(r.BeneficiaryID),
		string(r.AllocationType), int64(r.FixedAmountKobo), int64(r.PercentageBps), r.Priority, string(r.Status), isActive,
	).Scan(
		&out.ID, &out.UserID, &out.Name, &targetType, &walletID, &benID, &allocType,
		&fixedKobo, &pctBps, &out.Priority, &status, &out.IsActive, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.SplitRule{}, mapPGError(err)
	}
	out.TargetType = domain.TargetType(targetType)
	out.AllocationType = domain.AllocationType(allocType)
	out.WalletID = walletID.String
	out.BeneficiaryID = benID.String
	out.FixedAmountKobo = domain.Kobo(fixedKobo)
	out.PercentageBps = domain.BasisPoints(pctBps)
	out.Status = domain.RuleStatus(status)
	return out, nil
}

func (t *postgresTx) ListSplitRules(ctx context.Context, userID string, statusFilter string) ([]domain.SplitRule, error) {
	query := `
		SELECT id, user_id, name, target_type, wallet_id, beneficiary_id, allocation_type,
		       fixed_amount_kobo, percentage_bps, priority, status, is_active, created_at, updated_at
		FROM split_rules
		WHERE user_id = $1
	`
	args := []any{userID}
	if statusFilter != "" {
		query += ` AND status = $2`
		args = append(args, statusFilter)
	}
	query += ` ORDER BY priority ASC, created_at ASC, id ASC`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var rules []domain.SplitRule
	for rows.Next() {
		r, err := scanSplitRuleRow(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, mapPGError(rows.Err())
}

func (t *postgresTx) GetSplitRuleByID(ctx context.Context, userID, ruleID string) (domain.SplitRule, error) {
	return scanSplitRuleRow(t.tx.QueryRow(ctx, `
		SELECT id, user_id, name, target_type, wallet_id, beneficiary_id, allocation_type,
		       fixed_amount_kobo, percentage_bps, priority, status, is_active, created_at, updated_at
		FROM split_rules
		WHERE id = $1 AND user_id = $2
	`, ruleID, userID))
}

func (t *postgresTx) FindSplitRuleByDestination(ctx context.Context, userID string, targetType domain.TargetType, walletID, beneficiaryID string) (domain.SplitRule, error) {
	if targetType == domain.TargetSavings {
		return scanSplitRuleRow(t.tx.QueryRow(ctx, `
			SELECT id, user_id, name, target_type, wallet_id, beneficiary_id, allocation_type,
			       fixed_amount_kobo, percentage_bps, priority, status, is_active, created_at, updated_at
			FROM split_rules
			WHERE user_id = $1 AND wallet_id = $2
			LIMIT 1
		`, userID, walletID))
	}
	return scanSplitRuleRow(t.tx.QueryRow(ctx, `
		SELECT id, user_id, name, target_type, wallet_id, beneficiary_id, allocation_type,
		       fixed_amount_kobo, percentage_bps, priority, status, is_active, created_at, updated_at
		FROM split_rules
		WHERE user_id = $1 AND beneficiary_id = $2
		LIMIT 1
	`, userID, beneficiaryID))
}

func (t *postgresTx) UpdateSplitRule(ctx context.Context, r domain.SplitRule) (domain.SplitRule, error) {
	isActive := r.Status == domain.RuleStatusActive
	return scanSplitRuleRow(t.tx.QueryRow(ctx, `
		UPDATE split_rules
		SET name = $1, allocation_type = $2, fixed_amount_kobo = $3, percentage_bps = $4,
		    priority = $5, status = $6, is_active = $7, updated_at = NOW()
		WHERE id = $8 AND user_id = $9
		RETURNING id, user_id, name, target_type, wallet_id, beneficiary_id, allocation_type,
		          fixed_amount_kobo, percentage_bps, priority, status, is_active, created_at, updated_at
	`, r.Name, string(r.AllocationType), int64(r.FixedAmountKobo), int64(r.PercentageBps),
		r.Priority, string(r.Status), isActive, r.ID, r.UserID))
}

func (t *postgresTx) DeleteSplitRule(ctx context.Context, userID, ruleID string) error {
	tag, err := t.tx.Exec(ctx, `DELETE FROM split_rules WHERE id = $1 AND user_id = $2`, ruleID, userID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanSplitRuleRow(row interface{ Scan(dest ...any) error }) (domain.SplitRule, error) {
	var r domain.SplitRule
	var targetType, allocType, status string
	var walletID, benID sql.NullString
	var fixedKobo, pctBps int64
	if err := row.Scan(
		&r.ID, &r.UserID, &r.Name, &targetType, &walletID, &benID, &allocType,
		&fixedKobo, &pctBps, &r.Priority, &status, &r.IsActive, &r.CreatedAt, &r.UpdatedAt,
	); err != nil {
		return domain.SplitRule{}, mapPGError(err)
	}
	r.TargetType = domain.TargetType(targetType)
	r.AllocationType = domain.AllocationType(allocType)
	r.WalletID = walletID.String
	r.BeneficiaryID = benID.String
	r.FixedAmountKobo = domain.Kobo(fixedKobo)
	r.PercentageBps = domain.BasisPoints(pctBps)
	r.Status = domain.RuleStatus(status)
	return r, nil
}

func (t *postgresTx) ListConfirmedUnallocatedPayments(ctx context.Context, userID string) ([]domain.IncomingPayment, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, collection_account_id, provider, provider_reference,
		       amount_kobo, allocated_kobo, currency, status, confirmed_at, created_at
		FROM incoming_payments
		WHERE user_id = $1 AND status = 'confirmed' AND allocated_kobo < amount_kobo
		ORDER BY created_at ASC, id ASC
		FOR UPDATE
	`, userID)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.IncomingPayment
	for rows.Next() {
		var p domain.IncomingPayment
		var amt, alloc int64
		if err := rows.Scan(
			&p.ID, &p.UserID, &p.CollectionAccountID, &p.Provider, &p.ProviderReference,
			&amt, &alloc, &p.Currency, &p.Status, &p.ConfirmedAt, &p.CreatedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		p.AmountKobo = domain.Kobo(amt)
		p.AllocatedKobo = domain.Kobo(alloc)
		out = append(out, p)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) UpdateIncomingPaymentAllocated(ctx context.Context, userID, paymentID string, allocatedKobo domain.Kobo) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE incoming_payments
		SET allocated_kobo = $1
		WHERE id = $2 AND user_id = $3
	`, int64(allocatedKobo), paymentID, userID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) SumConfirmedSalary(ctx context.Context, userID string, from, to *time.Time) (domain.Kobo, error) {
	query := `SELECT COALESCE(SUM(amount_kobo), 0) FROM incoming_payments WHERE user_id = $1 AND status = 'confirmed'`
	args := []any{userID}
	if from != nil {
		args = append(args, *from)
		query += fmt.Sprintf(` AND created_at >= $%d`, len(args))
	}
	if to != nil {
		args = append(args, *to)
		query += fmt.Sprintf(` AND created_at <= $%d`, len(args))
	}
	var sum int64
	if err := t.tx.QueryRow(ctx, query, args...).Scan(&sum); err != nil {
		return 0, mapPGError(err)
	}
	return domain.Kobo(sum), nil
}

func (t *postgresTx) CreatePayCycleAllocations(ctx context.Context, allocs []domain.PayCycleAllocation) error {
	for _, a := range allocs {
		id := a.ID
		if id == "" {
			id = NewUUID()
		}
		_, err := t.tx.Exec(ctx, `
			INSERT INTO pay_cycle_allocations (
				id, pay_cycle_id, user_id, split_rule_id, rule_name, target_type,
				wallet_id, beneficiary_id, allocation_type, requested_kobo, actual_kobo,
				priority, status, skip_reason, transfer_id
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		`, id, a.PayCycleID, a.UserID, nullableUUID(a.SplitRuleID), a.RuleName, string(a.TargetType),
			nullableUUID(a.WalletID), nullableUUID(a.BeneficiaryID), string(a.AllocationType),
			int64(a.RequestedKobo), int64(a.ActualKobo), a.Priority, a.Status, a.SkipReason, nullableUUID(a.TransferID),
		)
		if err != nil {
			return mapPGError(err)
		}
	}
	return nil
}

func (t *postgresTx) ListPayCycles(ctx context.Context, userID string, limit, offset int) ([]domain.PayCycle, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, incoming_payment_id, idempotency_key, trigger_type, status,
		       total_amount_kobo, allocated_kobo, unallocated_kobo, created_at, completed_at
		FROM pay_cycles
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`, userID, limit, offset)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.PayCycle
	for rows.Next() {
		var c domain.PayCycle
		var incID sql.NullString
		var triggerType, status string
		var total, alloc, unalloc int64
		if err := rows.Scan(
			&c.ID, &c.UserID, &incID, &c.IdempotencyKey, &triggerType, &status,
			&total, &alloc, &unalloc, &c.CreatedAt, &c.CompletedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		c.IncomingPaymentID = incID.String
		c.TriggerType = domain.TriggerType(triggerType)
		c.Status = domain.PayCycleStatus(status)
		c.TotalAmountKobo = domain.Kobo(total)
		c.AllocatedKobo = domain.Kobo(alloc)
		c.UnallocatedKobo = domain.Kobo(unalloc)
		out = append(out, c)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) GetPayCycleByID(ctx context.Context, userID, cycleID string) (domain.PayCycle, error) {
	return t.scanPayCycle(ctx, `
		SELECT id, user_id, incoming_payment_id, idempotency_key, trigger_type, status,
		       total_amount_kobo, allocated_kobo, unallocated_kobo, created_at, completed_at
		FROM pay_cycles
		WHERE id = $1 AND user_id = $2
	`, cycleID, userID)
}

func (t *postgresTx) ListPayCycleAllocations(ctx context.Context, userID, cycleID string) ([]domain.PayCycleAllocation, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT id, pay_cycle_id, user_id, split_rule_id, rule_name, target_type,
		       wallet_id, beneficiary_id, allocation_type, requested_kobo, actual_kobo,
		       priority, status, skip_reason, transfer_id, created_at
		FROM pay_cycle_allocations
		WHERE pay_cycle_id = $1 AND user_id = $2
		ORDER BY priority ASC, created_at ASC, id ASC
	`, cycleID, userID)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.PayCycleAllocation
	for rows.Next() {
		var a domain.PayCycleAllocation
		var ruleID, walletID, benID, trID sql.NullString
		var targetType, allocType string
		var reqKobo, actKobo int64
		if err := rows.Scan(
			&a.ID, &a.PayCycleID, &a.UserID, &ruleID, &a.RuleName, &targetType,
			&walletID, &benID, &allocType, &reqKobo, &actKobo,
			&a.Priority, &a.Status, &a.SkipReason, &trID, &a.CreatedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		a.SplitRuleID = ruleID.String
		a.WalletID = walletID.String
		a.BeneficiaryID = benID.String
		a.TransferID = trID.String
		a.TargetType = domain.TargetType(targetType)
		a.AllocationType = domain.AllocationType(allocType)
		a.RequestedKobo = domain.Kobo(reqKobo)
		a.ActualKobo = domain.Kobo(actKobo)
		out = append(out, a)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) ListTransactions(ctx context.Context, userID string, filter TransactionFilter) ([]domain.TransactionRecord, int, error) {
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 20
	}
	baseSQL := `
		SELECT id, user_id, pay_cycle_id, reference, description,
		       CASE
		           WHEN idempotency_key LIKE 'salary_in:%' THEN 'salary_received'
		           WHEN idempotency_key LIKE 'alloc_savings:%' THEN 'wallet_allocation'
		           WHEN idempotency_key LIKE 'wallet_to_main:%' THEN 'wallet_to_main'
		           WHEN idempotency_key LIKE 'transfer_complete:%' THEN 'beneficiary_transfer'
		           WHEN idempotency_key LIKE 'transfer_fail_comp:%' THEN 'transfer_failed_release'
		           WHEN idempotency_key LIKE 'transfer_reverse_comp:%' THEN 'transfer_reversal'
		           ELSE 'ledger_transaction'
		       END AS tx_type,
		       'completed' AS status,
		       COALESCE((SELECT SUM(amount_kobo) FROM ledger_entries le WHERE le.transaction_id = lt.id AND le.entry_type = 'debit'), 0) AS amount_kobo,
		       created_at
		FROM ledger_transactions lt
		WHERE user_id = $1
	`
	args := []any{userID}
	var conds []string
	if filter.From != nil {
		args = append(args, *filter.From)
		conds = append(conds, fmt.Sprintf("created_at >= $%d", len(args)))
	}
	if filter.To != nil {
		args = append(args, *filter.To)
		conds = append(conds, fmt.Sprintf("created_at <= $%d", len(args)))
	}
	if strings.TrimSpace(filter.Search) != "" {
		args = append(args, "%"+strings.TrimSpace(filter.Search)+"%")
		conds = append(conds, fmt.Sprintf("(reference ILIKE $%d OR description ILIKE $%d)", len(args), len(args)))
	}
	if len(conds) > 0 {
		baseSQL += " AND " + strings.Join(conds, " AND ")
	}
	wrapped := "SELECT * FROM (" + baseSQL + ") sub WHERE 1=1"
	if filter.Type != "" {
		args = append(args, filter.Type)
		wrapped += fmt.Sprintf(" AND tx_type = $%d", len(args))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		wrapped += fmt.Sprintf(" AND status = $%d", len(args))
	}

	var total int
	if err := t.tx.QueryRow(ctx, "SELECT COUNT(*) FROM ("+wrapped+") cnt", args...).Scan(&total); err != nil {
		return nil, 0, mapPGError(err)
	}

	args = append(args, filter.Limit, filter.Offset)
	rows, err := t.tx.Query(ctx, wrapped+fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.TransactionRecord
	for rows.Next() {
		var rec domain.TransactionRecord
		var pcID sql.NullString
		var amt int64
		if err := rows.Scan(&rec.ID, &rec.UserID, &pcID, &rec.Reference, &rec.Description, &rec.Type, &rec.Status, &amt, &rec.CreatedAt); err != nil {
			return nil, 0, mapPGError(err)
		}
		rec.PayCycleID = pcID.String
		rec.AmountKobo = domain.Kobo(amt)
		rec.Currency = "NGN"
		if strings.HasPrefix(rec.Reference, "SIM-") {
			rec.IsSimulated = true
			rec.Source = "Simulated (sandbox)"
		}
		out = append(out, rec)
	}
	return out, total, mapPGError(rows.Err())
}

func (t *postgresTx) GetTransactionByID(ctx context.Context, userID, txID string) (domain.TransactionRecord, error) {
	var rec domain.TransactionRecord
	var pcID sql.NullString
	var amt int64
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, pay_cycle_id, reference, description,
		       CASE
		           WHEN idempotency_key LIKE 'salary_in:%' THEN 'salary_received'
		           WHEN idempotency_key LIKE 'alloc_savings:%' THEN 'wallet_allocation'
		           WHEN idempotency_key LIKE 'wallet_to_main:%' THEN 'wallet_to_main'
		           WHEN idempotency_key LIKE 'transfer_complete:%' THEN 'beneficiary_transfer'
		           WHEN idempotency_key LIKE 'transfer_fail_comp:%' THEN 'transfer_failed_release'
		           WHEN idempotency_key LIKE 'transfer_reverse_comp:%' THEN 'transfer_reversal'
		           ELSE 'ledger_transaction'
		       END AS tx_type,
		       'completed' AS status,
		       COALESCE((SELECT SUM(amount_kobo) FROM ledger_entries le WHERE le.transaction_id = lt.id AND le.entry_type = 'debit'), 0) AS amount_kobo,
		       created_at
		FROM ledger_transactions lt
		WHERE id = $1 AND user_id = $2
	`, txID, userID).Scan(&rec.ID, &rec.UserID, &pcID, &rec.Reference, &rec.Description, &rec.Type, &rec.Status, &amt, &rec.CreatedAt)
	if err != nil {
		return domain.TransactionRecord{}, mapPGError(err)
	}
	rec.PayCycleID = pcID.String
	rec.AmountKobo = domain.Kobo(amt)
	rec.Currency = "NGN"
	if strings.HasPrefix(rec.Reference, "SIM-") {
		rec.IsSimulated = true
		rec.Source = "Simulated (sandbox)"
	}
	return rec, nil
}

func (t *postgresTx) ListNotifications(ctx context.Context, userID string, limit, offset int) ([]domain.Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, type, title, message, channel, is_read, email_sent, created_at
		FROM notifications
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`, userID, limit, offset)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.Notification
	for rows.Next() {
		var n domain.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.Type, &n.Title, &n.Message, &n.Channel, &n.IsRead, &n.EmailSent, &n.CreatedAt); err != nil {
			return nil, mapPGError(err)
		}
		out = append(out, n)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) MarkNotificationRead(ctx context.Context, userID, notificationID string) error {
	tag, err := t.tx.Exec(ctx, `UPDATE notifications SET is_read = TRUE WHERE id = $1 AND user_id = $2`, notificationID, userID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) GetNotificationPreferences(ctx context.Context, userID string) (domain.NotificationPreferences, error) {
	var p domain.NotificationPreferences
	err := t.tx.QueryRow(ctx, `
		SELECT user_id, email_enabled, salary_received_email, disbursement_receipt_email,
		       failed_transfer_email, monthly_summary_email, in_app_enabled, updated_at
		FROM notification_preferences
		WHERE user_id = $1
	`, userID).Scan(
		&p.UserID, &p.EmailEnabled, &p.SalaryReceivedEmail, &p.DisbursementReceiptEmail,
		&p.FailedTransferEmail, &p.MonthlySummaryEmail, &p.InAppEnabled, &p.UpdatedAt,
	)
	if err != nil {
		if mapPGError(err) == domain.ErrNotFound {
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
		return domain.NotificationPreferences{}, mapPGError(err)
	}
	return p, nil
}

func (t *postgresTx) UpsertNotificationPreferences(ctx context.Context, p domain.NotificationPreferences) (domain.NotificationPreferences, error) {
	var out domain.NotificationPreferences
	err := t.tx.QueryRow(ctx, `
		INSERT INTO notification_preferences (
			user_id, email_enabled, salary_received_email, disbursement_receipt_email,
			failed_transfer_email, monthly_summary_email, in_app_enabled, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			email_enabled = EXCLUDED.email_enabled,
			salary_received_email = EXCLUDED.salary_received_email,
			disbursement_receipt_email = EXCLUDED.disbursement_receipt_email,
			failed_transfer_email = EXCLUDED.failed_transfer_email,
			monthly_summary_email = EXCLUDED.monthly_summary_email,
			in_app_enabled = EXCLUDED.in_app_enabled,
			updated_at = NOW()
		RETURNING user_id, email_enabled, salary_received_email, disbursement_receipt_email,
		          failed_transfer_email, monthly_summary_email, in_app_enabled, updated_at
	`, p.UserID, p.EmailEnabled, p.SalaryReceivedEmail, p.DisbursementReceiptEmail,
		p.FailedTransferEmail, p.MonthlySummaryEmail, p.InAppEnabled).Scan(
		&out.UserID, &out.EmailEnabled, &out.SalaryReceivedEmail, &out.DisbursementReceiptEmail,
		&out.FailedTransferEmail, &out.MonthlySummaryEmail, &out.InAppEnabled, &out.UpdatedAt,
	)
	if err != nil {
		return domain.NotificationPreferences{}, mapPGError(err)
	}
	return out, nil
}

func (t *postgresTx) AdminGetPlatformStats(ctx context.Context) (domain.AdminPlatformStats, error) {
	var stats domain.AdminPlatformStats
	var totalSalary int64
	err := t.tx.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM profiles),
			(SELECT COUNT(*) FROM profiles WHERE kyc_status IN ('approved', 'verified')),
			(SELECT COUNT(*) FROM profiles WHERE kyc_status NOT IN ('approved', 'verified')),
			(SELECT COALESCE(SUM(amount_kobo), 0) FROM incoming_payments WHERE status = 'confirmed')
	`).Scan(&stats.TotalUsers, &stats.VerifiedUsers, &stats.UnverifiedUsers, &totalSalary)
	if err != nil {
		return domain.AdminPlatformStats{}, mapPGError(err)
	}
	stats.TotalConfirmedSalaryKobo = domain.Kobo(totalSalary)
	return stats, nil
}

func (t *postgresTx) AdminListUsers(ctx context.Context, filter AdminUserFilter) ([]domain.AdminUserSummary, int, error) {
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 20
	}
	base := `
		FROM profiles p
		WHERE 1=1
	`
	var args []any
	if strings.TrimSpace(filter.Search) != "" {
		args = append(args, "%"+strings.TrimSpace(filter.Search)+"%")
		base += fmt.Sprintf(" AND (p.email ILIKE $%d OR p.full_name ILIKE $%d)", len(args), len(args))
	}
	if filter.KYCStatus != "" {
		args = append(args, filter.KYCStatus)
		base += fmt.Sprintf(" AND p.kyc_status = $%d", len(args))
	}

	var total int
	if err := t.tx.QueryRow(ctx, "SELECT COUNT(*) "+base, args...).Scan(&total); err != nil {
		return nil, 0, mapPGError(err)
	}

	args = append(args, filter.Limit, filter.Offset)
	rows, err := t.tx.Query(ctx, `
		SELECT p.id, p.email, p.full_name, p.role, p.country, p.kyc_status,
		       EXISTS(SELECT 1 FROM collection_accounts ca WHERE ca.user_id = p.id AND ca.status = 'active') AS has_salary_account,
		       p.created_at
	`+base+fmt.Sprintf(" ORDER BY p.created_at DESC, p.id ASC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.AdminUserSummary
	for rows.Next() {
		var u domain.AdminUserSummary
		var role, kyc string
		if err := rows.Scan(&u.ID, &u.Email, &u.FullName, &role, &u.Country, &kyc, &u.HasSalaryAccount, &u.CreatedAt); err != nil {
			return nil, 0, mapPGError(err)
		}
		u.Role = domain.UserRole(role)
		u.KYCStatus = domain.KYCStatus(kyc)
		u.EligibleForPayIn = u.KYCStatus.IsApproved() && u.HasSalaryAccount
		out = append(out, u)
	}
	return out, total, mapPGError(rows.Err())
}

func (t *postgresTx) AdminListSalaryTransactions(ctx context.Context, filter AdminSalaryFilter) ([]domain.IncomingPayment, int, error) {
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 20
	}
	base := `FROM incoming_payments WHERE 1=1`
	var args []any
	if filter.UserID != "" {
		args = append(args, filter.UserID)
		base += fmt.Sprintf(" AND user_id = $%d", len(args))
	}
	if filter.Provider != "" {
		args = append(args, filter.Provider)
		base += fmt.Sprintf(" AND provider = $%d", len(args))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		base += fmt.Sprintf(" AND status = $%d", len(args))
	}
	if filter.From != nil {
		args = append(args, *filter.From)
		base += fmt.Sprintf(" AND created_at >= $%d", len(args))
	}
	if filter.To != nil {
		args = append(args, *filter.To)
		base += fmt.Sprintf(" AND created_at <= $%d", len(args))
	}

	var total int
	if err := t.tx.QueryRow(ctx, "SELECT COUNT(*) "+base, args...).Scan(&total); err != nil {
		return nil, 0, mapPGError(err)
	}

	args = append(args, filter.Limit, filter.Offset)
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, collection_account_id, provider, provider_reference,
		       amount_kobo, allocated_kobo, currency, status, confirmed_at, created_at
	`+base+fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.IncomingPayment
	for rows.Next() {
		var p domain.IncomingPayment
		var amt, alloc int64
		if err := rows.Scan(
			&p.ID, &p.UserID, &p.CollectionAccountID, &p.Provider, &p.ProviderReference,
			&amt, &alloc, &p.Currency, &p.Status, &p.ConfirmedAt, &p.CreatedAt,
		); err != nil {
			return nil, 0, mapPGError(err)
		}
		p.AmountKobo = domain.Kobo(amt)
		p.AllocatedKobo = domain.Kobo(alloc)
		out = append(out, p)
	}
	return out, total, mapPGError(rows.Err())
}

func (t *postgresTx) CreatePayCyclePayments(ctx context.Context, links []domain.PayCyclePayment) error {
	for _, l := range links {
		id := l.ID
		if id == "" {
			id = NewUUID()
		}
		_, err := t.tx.Exec(ctx, `
			INSERT INTO pay_cycle_payments (id, pay_cycle_id, incoming_payment_id, user_id, amount_kobo)
			VALUES ($1, $2, $3, $4, $5)
		`, id, l.PayCycleID, l.IncomingPaymentID, l.UserID, int64(l.AmountKobo))
		if err != nil {
			return mapPGError(err)
		}
	}
	return nil
}

func (t *postgresTx) ListPayCyclePayments(ctx context.Context, userID, cycleID string) ([]domain.PayCyclePayment, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT id, pay_cycle_id, incoming_payment_id, user_id, amount_kobo, created_at
		FROM pay_cycle_payments
		WHERE user_id = $1 AND pay_cycle_id = $2
		ORDER BY created_at ASC, id ASC
	`, userID, cycleID)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.PayCyclePayment
	for rows.Next() {
		var l domain.PayCyclePayment
		var amt int64
		if err := rows.Scan(&l.ID, &l.PayCycleID, &l.IncomingPaymentID, &l.UserID, &amt, &l.CreatedAt); err != nil {
			return nil, mapPGError(err)
		}
		l.AmountKobo = domain.Kobo(amt)
		out = append(out, l)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) AcquireIdempotencyLock(ctx context.Context, userID, endpoint, key string) error {
	_, err := t.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, userID+":"+endpoint+":"+key)
	return mapPGError(err)
}

func (t *postgresTx) GetIdempotencyRecord(ctx context.Context, userID, endpoint, key string) (domain.IdempotencyRecord, error) {
	var rec domain.IdempotencyRecord
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, endpoint, idempotency_key, request_hash, status_code, response_body, created_at
		FROM idempotency_keys
		WHERE user_id = $1 AND endpoint = $2 AND idempotency_key = $3
	`, userID, endpoint, key).Scan(
		&rec.ID, &rec.UserID, &rec.Endpoint, &rec.Key, &rec.RequestHash,
		&rec.StatusCode, &rec.ResponseBody, &rec.CreatedAt,
	)
	if err != nil {
		return domain.IdempotencyRecord{}, mapPGError(err)
	}
	return rec, nil
}

func (t *postgresTx) SaveIdempotencyRecord(ctx context.Context, rec domain.IdempotencyRecord) error {
	id := rec.ID
	if id == "" {
		id = NewUUID()
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO idempotency_keys (id, user_id, endpoint, idempotency_key, request_hash, status_code, response_body)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
	`, id, rec.UserID, rec.Endpoint, rec.Key, rec.RequestHash, rec.StatusCode, string(rec.ResponseBody))
	return mapPGError(err)
}

func (t *postgresTx) ReconcileLedger(ctx context.Context) (domain.ReconciliationReport, error) {
	var report domain.ReconciliationReport
	if err := t.tx.QueryRow(ctx, `SELECT COUNT(*) FROM profiles`).Scan(&report.CheckedUsers); err != nil {
		return report, mapPGError(err)
	}
	if err := t.tx.QueryRow(ctx, `SELECT COUNT(*) FROM wallets`).Scan(&report.CheckedWallets); err != nil {
		return report, mapPGError(err)
	}
	if err := t.tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT transaction_id
			FROM ledger_entries
			GROUP BY transaction_id
			HAVING COALESCE(SUM(CASE WHEN entry_type = 'debit' THEN amount_kobo ELSE 0 END), 0)
			    <> COALESCE(SUM(CASE WHEN entry_type = 'credit' THEN amount_kobo ELSE 0 END), 0)
		) t
	`).Scan(&report.UnbalancedTxCount); err != nil {
		return report, mapPGError(err)
	}

	rows, err := t.tx.Query(ctx, `
		WITH account_balances AS (
			SELECT la.id, la.user_id, la.account_type, la.wallet_id,
			       COALESCE(SUM(CASE WHEN le.entry_type = 'credit' THEN le.amount_kobo ELSE -le.amount_kobo END), 0) AS net_kobo
			FROM ledger_accounts la
			LEFT JOIN ledger_entries le ON le.ledger_account_id = la.id
			GROUP BY la.id, la.user_id, la.account_type, la.wallet_id
		)
		SELECT w.user_id, w.id, w.wallet_type, w.available_kobo, w.reserved_kobo,
		       COALESCE(
		           CASE WHEN w.wallet_type = 'main'
		                THEN (SELECT net_kobo FROM account_balances ab WHERE ab.user_id = w.user_id AND ab.account_type = 'user_main_available' AND ab.wallet_id IS NULL)
		                ELSE (SELECT net_kobo FROM account_balances ab WHERE ab.wallet_id = w.id)
		           END,
		           0
		       ) AS ledger_available_kobo,
		       COALESCE(
		           CASE WHEN w.wallet_type = 'main'
		                THEN (SELECT net_kobo FROM account_balances ab WHERE ab.user_id = w.user_id AND ab.account_type = 'user_main_reserved' AND ab.wallet_id IS NULL)
		                ELSE 0
		           END,
		           0
		       ) AS ledger_reserved_kobo
		FROM wallets w
		ORDER BY w.user_id, w.created_at, w.id
	`)
	if err != nil {
		return report, mapPGError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var userID, walletID, walletType string
		var projAvail, projRes, ledgerAvail, ledgerRes int64
		if err := rows.Scan(&userID, &walletID, &walletType, &projAvail, &projRes, &ledgerAvail, &ledgerRes); err != nil {
			return report, mapPGError(err)
		}
		if ledgerAvail != projAvail {
			report.Findings = append(report.Findings, domain.ReconciliationFinding{
				UserID:         userID,
				WalletID:       walletID,
				WalletType:     walletType,
				Field:          "available_kobo",
				LedgerKobo:     domain.Kobo(ledgerAvail),
				ProjectedKobo:  domain.Kobo(projAvail),
				DifferenceKobo: domain.Kobo(ledgerAvail - projAvail),
			})
		}
		if walletType == string(domain.WalletMain) && ledgerRes != projRes {
			report.Findings = append(report.Findings, domain.ReconciliationFinding{
				UserID:         userID,
				WalletID:       walletID,
				WalletType:     walletType,
				Field:          "reserved_kobo",
				LedgerKobo:     domain.Kobo(ledgerRes),
				ProjectedKobo:  domain.Kobo(projRes),
				DifferenceKobo: domain.Kobo(ledgerRes - projRes),
			})
		}
	}
	if err := rows.Err(); err != nil {
		return report, mapPGError(err)
	}

	var creditFees, transferFees, ledgerFees int64
	if err := t.tx.QueryRow(ctx, `SELECT COALESCE(SUM(fee_kobo), 0) FROM incoming_payments WHERE status = 'confirmed' AND provider <> 'monnify-sandbox-simulated'`).Scan(&creditFees); err != nil {
		return report, mapPGError(err)
	}
	if err := t.tx.QueryRow(ctx, `SELECT COALESCE(SUM(fee_kobo), 0) FROM transfers WHERE status IN ('success', 'reversed')`).Scan(&transferFees); err != nil {
		return report, mapPGError(err)
	}
	if err := t.tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN le.entry_type = 'debit' THEN le.amount_kobo ELSE -le.amount_kobo END), 0)
		FROM ledger_entries le
		JOIN ledger_accounts la ON la.id = le.ledger_account_id
		WHERE la.account_type = 'provider_fee_expense'
	`).Scan(&ledgerFees); err != nil {
		return report, mapPGError(err)
	}
	report.TotalProviderFeesKobo = domain.Kobo(creditFees + transferFees)
	report.LedgerProviderFeesKobo = domain.Kobo(ledgerFees)
	if report.TotalProviderFeesKobo != report.LedgerProviderFeesKobo {
		report.Findings = append(report.Findings, domain.ReconciliationFinding{
			WalletType:     "platform",
			Field:          "provider_fee_expense_kobo",
			LedgerKobo:     report.LedgerProviderFeesKobo,
			ProjectedKobo:  report.TotalProviderFeesKobo,
			DifferenceKobo: report.LedgerProviderFeesKobo - report.TotalProviderFeesKobo,
		})
	}

	report.MismatchCount = len(report.Findings)

	// Surface any transfers awaiting OTP authorization as informational reconciliation findings.
	authRows, err := t.tx.Query(ctx, `
		SELECT id, user_id, amount_kobo, failure_reason
		FROM transfers
		WHERE status = 'pending' AND sub_status = 'awaiting_authorization'
		ORDER BY created_at ASC
	`)
	if err != nil {
		return report, mapPGError(err)
	}
	defer authRows.Close()
	for authRows.Next() {
		var trID, uID, note string
		var amt int64
		if err := authRows.Scan(&trID, &uID, &amt, &note); err != nil {
			return report, mapPGError(err)
		}
		report.Findings = append(report.Findings, domain.ReconciliationFinding{
			UserID:        uID,
			TransferID:    trID,
			WalletType:    "transfer",
			Field:         "awaiting_authorization",
			LedgerKobo:    domain.Kobo(amt),
			ProjectedKobo: domain.Kobo(amt),
			Note:          note,
		})
	}
	if err := authRows.Err(); err != nil {
		return report, mapPGError(err)
	}
	return report, nil
}

func (t *postgresTx) UpsertCollectionAccount(ctx context.Context, ca domain.CollectionAccount) (domain.CollectionAccount, error) {
	if ca.ID == "" {
		ca.ID = NewUUID()
	}
	if ca.Provider == "" {
		ca.Provider = "hepaid"
	}
	if ca.Status == "" {
		ca.Status = "active"
	}
	accountsBytes, err := json.Marshal(ca.Accounts)
	if err != nil || ca.Accounts == nil {
		accountsBytes = []byte("[]")
	}
	var out domain.CollectionAccount
	var accountsRaw []byte
	err = t.tx.QueryRow(ctx, `
		INSERT INTO collection_accounts (
			id, user_id, provider, account_number, bank_name, bank_code, account_name, provider_reference, status, accounts
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb)
		ON CONFLICT (user_id, provider) DO UPDATE SET
			account_number = EXCLUDED.account_number,
			bank_name = EXCLUDED.bank_name,
			bank_code = EXCLUDED.bank_code,
			account_name = EXCLUDED.account_name,
			provider_reference = EXCLUDED.provider_reference,
			status = EXCLUDED.status,
			accounts = EXCLUDED.accounts,
			updated_at = NOW()
		RETURNING id, user_id, provider, account_number, bank_name, bank_code, account_name, provider_reference, status, accounts, created_at, updated_at
	`, ca.ID, ca.UserID, ca.Provider, ca.AccountNumber, ca.BankName, ca.BankCode, ca.AccountName, ca.ProviderReference, ca.Status, string(accountsBytes)).Scan(
		&out.ID, &out.UserID, &out.Provider, &out.AccountNumber, &out.BankName, &out.BankCode,
		&out.AccountName, &out.ProviderReference, &out.Status, &accountsRaw, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.CollectionAccount{}, mapPGError(err)
	}
	if len(accountsRaw) > 0 {
		_ = json.Unmarshal(accountsRaw, &out.Accounts)
	}
	return out, nil
}

func (t *postgresTx) GetCollectionAccountByProviderRef(ctx context.Context, provider, providerRef string) (domain.CollectionAccount, error) {
	var ca domain.CollectionAccount
	var accountsRaw []byte
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, provider, account_number, bank_name, bank_code, account_name,
		       provider_reference, status, accounts, created_at, updated_at
		FROM collection_accounts
		WHERE provider = $1 AND provider_reference = $2
		LIMIT 1
	`, provider, providerRef).Scan(
		&ca.ID, &ca.UserID, &ca.Provider, &ca.AccountNumber, &ca.BankName, &ca.BankCode,
		&ca.AccountName, &ca.ProviderReference, &ca.Status, &accountsRaw, &ca.CreatedAt, &ca.UpdatedAt,
	)
	if err != nil {
		return domain.CollectionAccount{}, mapPGError(err)
	}
	if len(accountsRaw) > 0 {
		_ = json.Unmarshal(accountsRaw, &ca.Accounts)
	}
	return ca, nil
}

func (t *postgresTx) ListActiveCollectionAccounts(ctx context.Context, provider string, limit, offset int) ([]domain.CollectionAccount, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, provider, account_number, bank_name, bank_code, account_name,
		       provider_reference, status, accounts, created_at, updated_at
		FROM collection_accounts
		WHERE provider = $1 AND status = 'active'
		ORDER BY created_at ASC, id ASC
		LIMIT $2 OFFSET $3
	`, provider, limit, offset)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.CollectionAccount
	for rows.Next() {
		var ca domain.CollectionAccount
		var accountsRaw []byte
		if err := rows.Scan(
			&ca.ID, &ca.UserID, &ca.Provider, &ca.AccountNumber, &ca.BankName, &ca.BankCode,
			&ca.AccountName, &ca.ProviderReference, &ca.Status, &accountsRaw, &ca.CreatedAt, &ca.UpdatedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		if len(accountsRaw) > 0 {
			_ = json.Unmarshal(accountsRaw, &ca.Accounts)
		}
		out = append(out, ca)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) GetIncomingPaymentByProviderRef(ctx context.Context, provider, providerRef string) (domain.IncomingPayment, error) {
	var p domain.IncomingPayment
	var amt, alloc int64
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, collection_account_id, provider, provider_reference,
		       amount_kobo, allocated_kobo, currency, status, confirmed_at, created_at
		FROM incoming_payments
		WHERE provider = $1 AND provider_reference = $2
		FOR UPDATE
	`, provider, providerRef).Scan(
		&p.ID, &p.UserID, &p.CollectionAccountID, &p.Provider, &p.ProviderReference,
		&amt, &alloc, &p.Currency, &p.Status, &p.ConfirmedAt, &p.CreatedAt,
	)
	if err != nil {
		return domain.IncomingPayment{}, mapPGError(err)
	}
	p.AmountKobo = domain.Kobo(amt)
	p.AllocatedKobo = domain.Kobo(alloc)
	return p, nil
}

func (t *postgresTx) ConfirmPendingIncomingPayment(ctx context.Context, paymentID string, confirmedAt time.Time, rawPayload []byte) error {
	if len(rawPayload) == 0 {
		rawPayload = []byte("{}")
	}
	tag, err := t.tx.Exec(ctx, `
		UPDATE incoming_payments
		SET status = 'confirmed', confirmed_at = $1, raw_payload = $2::jsonb
		WHERE id = $3 AND status = 'pending'
	`, confirmedAt, string(rawPayload), paymentID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) GetTransferByProviderRef(ctx context.Context, provider, providerRef string) (domain.Transfer, error) {
	var tr domain.Transfer
	var splitRuleID, pRef sql.NullString
	var status string
	var amountKobo, feeKobo int64
	err := t.tx.QueryRow(ctx, `
		SELECT id, user_id, pay_cycle_id, beneficiary_id, split_rule_id, amount_kobo,
		       idempotency_key, provider, provider_reference, fee_kobo, attempt_count, next_retry_at,
		       status, sub_status, failure_reason, initiated_at, completed_at, created_at, updated_at
		FROM transfers
		WHERE provider = $1 AND provider_reference = $2
		FOR UPDATE
	`, provider, providerRef).Scan(
		&tr.ID, &tr.UserID, &tr.PayCycleID, &tr.BeneficiaryID, &splitRuleID, &amountKobo,
		&tr.IdempotencyKey, &tr.Provider, &pRef, &feeKobo, &tr.AttemptCount, &tr.NextRetryAt,
		&status, &tr.SubStatus, &tr.FailureReason, &tr.InitiatedAt, &tr.CompletedAt, &tr.CreatedAt, &tr.UpdatedAt,
	)
	if err != nil {
		return domain.Transfer{}, mapPGError(err)
	}
	tr.SplitRuleID = splitRuleID.String
	tr.ProviderReference = pRef.String
	tr.Status = domain.TransferStatus(status)
	tr.AmountKobo = domain.Kobo(amountKobo)
	tr.FeeKobo = domain.Kobo(feeKobo)
	return tr, nil
}

func (t *postgresTx) ClaimPendingTransfers(ctx context.Context, limit int) ([]domain.Transfer, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, pay_cycle_id, beneficiary_id, split_rule_id, amount_kobo,
		       idempotency_key, provider, provider_reference, fee_kobo, attempt_count, next_retry_at,
		       status, sub_status, failure_reason, initiated_at, completed_at, created_at, updated_at
		FROM transfers
		WHERE status = 'pending' AND sub_status <> 'awaiting_authorization' AND (next_retry_at IS NULL OR next_retry_at <= NOW())
		ORDER BY created_at ASC, id ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED
	`, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()
	return scanTransfersRows(rows)
}

func (t *postgresTx) ListProcessingTransfers(ctx context.Context, limit int) ([]domain.Transfer, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := t.tx.Query(ctx, `
		SELECT id, user_id, pay_cycle_id, beneficiary_id, split_rule_id, amount_kobo,
		       idempotency_key, provider, provider_reference, fee_kobo, attempt_count, next_retry_at,
		       status, sub_status, failure_reason, initiated_at, completed_at, created_at, updated_at
		FROM transfers
		WHERE status = 'processing'
		ORDER BY updated_at ASC, id ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()
	return scanTransfersRows(rows)
}

func scanTransfersRows(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]domain.Transfer, error) {
	var out []domain.Transfer
	for rows.Next() {
		var tr domain.Transfer
		var splitRuleID, pRef sql.NullString
		var status string
		var amountKobo, feeKobo int64
		if err := rows.Scan(
			&tr.ID, &tr.UserID, &tr.PayCycleID, &tr.BeneficiaryID, &splitRuleID, &amountKobo,
			&tr.IdempotencyKey, &tr.Provider, &pRef, &feeKobo, &tr.AttemptCount, &tr.NextRetryAt,
			&status, &tr.SubStatus, &tr.FailureReason, &tr.InitiatedAt, &tr.CompletedAt, &tr.CreatedAt, &tr.UpdatedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		tr.SplitRuleID = splitRuleID.String
		tr.ProviderReference = pRef.String
		tr.Status = domain.TransferStatus(status)
		tr.AmountKobo = domain.Kobo(amountKobo)
		tr.FeeKobo = domain.Kobo(feeKobo)
		out = append(out, tr)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) CreateTransferAttempt(ctx context.Context, attempt domain.TransferAttempt) error {
	id := attempt.ID
	if id == "" {
		id = NewUUID()
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO transfer_attempts (
			id, transfer_id, user_id, attempt_number, status, provider_reference, fee_kobo, error_code, error_message
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, id, attempt.TransferID, attempt.UserID, attempt.AttemptNumber, attempt.Status,
		attempt.ProviderReference, int64(attempt.FeeKobo), attempt.ErrorCode, attempt.ErrorMessage)
	return mapPGError(err)
}

func (t *postgresTx) InsertWebhookEvent(ctx context.Context, ev domain.WebhookEvent) (bool, error) {
	id := ev.ID
	if id == "" {
		id = NewUUID()
	}
	payload := ev.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	status := ev.Status
	if status == "" {
		status = "received"
	}
	tag, err := t.tx.Exec(ctx, `
		INSERT INTO webhook_events (id, provider, event_id, event_type, signature_valid, payload, status)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)
		ON CONFLICT (provider, event_id) DO NOTHING
	`, id, ev.Provider, ev.EventID, ev.EventType, ev.SignatureValid, string(payload), status)
	if err != nil {
		return false, mapPGError(err)
	}
	return tag.RowsAffected() == 1, nil
}

func (t *postgresTx) UpdateWebhookEventStatus(ctx context.Context, provider, eventID, status, errMsg string) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE webhook_events
		SET status = $1, error_message = $2, processed_at = NOW()
		WHERE provider = $3 AND event_id = $4
	`, status, errMsg, provider, eventID)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (t *postgresTx) ListUnprocessedWebhookEvents(ctx context.Context, provider string, limit int) ([]domain.WebhookEvent, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := t.tx.Query(ctx, `
		SELECT id, provider, event_id, event_type, signature_valid, payload, status, error_message, processed_at, created_at
		FROM webhook_events
		WHERE provider = $1 AND status = 'received'
		ORDER BY created_at ASC, id ASC
		LIMIT $2
		FOR UPDATE SKIP LOCKED
	`, provider, limit)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	var out []domain.WebhookEvent
	for rows.Next() {
		var ev domain.WebhookEvent
		if err := rows.Scan(
			&ev.ID, &ev.Provider, &ev.EventID, &ev.EventType, &ev.SignatureValid,
			&ev.Payload, &ev.Status, &ev.ErrorMessage, &ev.ProcessedAt, &ev.CreatedAt,
		); err != nil {
			return nil, mapPGError(err)
		}
		out = append(out, ev)
	}
	return out, mapPGError(rows.Err())
}

func (t *postgresTx) RecordSweepRun(ctx context.Context, run domain.SweepRun) error {
	id := run.ID
	if id == "" {
		id = NewUUID()
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO sweep_runs (
			id, status, events_processed, transfers_submitted, transfers_polled,
			credits_polled, mismatch_count, error_message, started_at, completed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, id, run.Status, run.EventsProcessed, run.TransfersSubmitted, run.TransfersPolled,
		run.CreditsPolled, run.MismatchCount, run.ErrorMessage, run.StartedAt, run.CompletedAt)
	return mapPGError(err)
}

func (t *postgresTx) GetLastSuccessfulSweepAt(ctx context.Context) (*time.Time, error) {
	var ts sql.NullTime
	err := t.tx.QueryRow(ctx, `
		SELECT MAX(completed_at)
		FROM sweep_runs
		WHERE status = 'succeeded'
	`).Scan(&ts)
	if err != nil {
		return nil, mapPGError(err)
	}
	if !ts.Valid {
		return nil, nil
	}
	v := ts.Time
	return &v, nil
}
