-- Migration 004: Align schema with PaySplit PRD (FR-09, FR-14..FR-20, FR-26..FR-28) & Scope Appendix B.
-- Preserves applied migrations 001-003 without editing history.

-- 1. Profiles: add role (user, admin), country, expected_salary_day, and normalized KYC statuses
ALTER TABLE profiles
    ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'user',
    ADD COLUMN IF NOT EXISTS country TEXT NOT NULL DEFAULT 'NG',
    ADD COLUMN IF NOT EXISTS expected_salary_day INTEGER;

ALTER TABLE profiles DROP CONSTRAINT IF EXISTS profiles_role_check;
ALTER TABLE profiles ADD CONSTRAINT profiles_role_check CHECK (role IN ('user', 'admin'));

ALTER TABLE profiles DROP CONSTRAINT IF EXISTS profiles_expected_salary_day_check;
ALTER TABLE profiles ADD CONSTRAINT profiles_expected_salary_day_check
    CHECK (expected_salary_day IS NULL OR (expected_salary_day BETWEEN 1 AND 31));

ALTER TABLE profiles DROP CONSTRAINT IF EXISTS profiles_kyc_status_check;
ALTER TABLE profiles ADD CONSTRAINT profiles_kyc_status_check
    CHECK (kyc_status IN ('unverified', 'pending', 'in_review', 'approved', 'verified', 'rejected', 'failed'));

-- 2. Wallets: allow multiple purpose-based wallets per user while keeping at most one 'main' salary wallet
ALTER TABLE wallets
    ADD COLUMN IF NOT EXISTS name TEXT NOT NULL DEFAULT 'Savings Wallet',
    ADD COLUMN IF NOT EXISTS category TEXT NOT NULL DEFAULT 'Savings',
    ADD COLUMN IF NOT EXISTS target_amount_kobo BIGINT,
    ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';

ALTER TABLE wallets DROP CONSTRAINT IF EXISTS wallets_target_amount_kobo_check;
ALTER TABLE wallets ADD CONSTRAINT wallets_target_amount_kobo_check
    CHECK (target_amount_kobo IS NULL OR target_amount_kobo > 0);

ALTER TABLE wallets DROP CONSTRAINT IF EXISTS wallets_user_id_wallet_type_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_wallets_one_main_per_user
    ON wallets(user_id) WHERE wallet_type = 'main';

-- 3. Split rules: wallet_id, priority 1..10, status (draft, active, paused), one rule per destination
UPDATE split_rules SET priority = LEAST(GREATEST(priority, 1), 10) WHERE priority < 1 OR priority > 10;

ALTER TABLE split_rules
    ADD COLUMN IF NOT EXISTS wallet_id UUID REFERENCES wallets(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active';

ALTER TABLE split_rules DROP CONSTRAINT IF EXISTS split_rules_priority_check;
ALTER TABLE split_rules ADD CONSTRAINT split_rules_priority_check CHECK (priority BETWEEN 1 AND 10);

ALTER TABLE split_rules DROP CONSTRAINT IF EXISTS split_rules_status_check;
ALTER TABLE split_rules ADD CONSTRAINT split_rules_status_check CHECK (status IN ('draft', 'active', 'paused'));

ALTER TABLE split_rules DROP CONSTRAINT IF EXISTS chk_split_rule_target;
ALTER TABLE split_rules ADD CONSTRAINT chk_split_rule_target CHECK (
    (target_type = 'savings' AND beneficiary_id IS NULL) OR
    (target_type = 'beneficiary' AND beneficiary_id IS NOT NULL AND wallet_id IS NULL)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_split_rules_unique_wallet
    ON split_rules(wallet_id) WHERE wallet_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_split_rules_unique_beneficiary
    ON split_rules(beneficiary_id) WHERE beneficiary_id IS NOT NULL;

-- 4. Pay cycles: trigger_type (automatic, manual, admin_test), FR-19 statuses, one automatic per incoming_payment
ALTER TABLE pay_cycles
    ADD COLUMN IF NOT EXISTS trigger_type TEXT NOT NULL DEFAULT 'automatic';

ALTER TABLE pay_cycles DROP CONSTRAINT IF EXISTS pay_cycles_trigger_type_check;
ALTER TABLE pay_cycles ADD CONSTRAINT pay_cycles_trigger_type_check
    CHECK (trigger_type IN ('automatic', 'manual', 'admin_test'));

ALTER TABLE pay_cycles DROP CONSTRAINT IF EXISTS pay_cycles_incoming_payment_id_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pay_cycles_one_auto_per_payment
    ON pay_cycles(incoming_payment_id) WHERE trigger_type = 'automatic';

ALTER TABLE pay_cycles DROP CONSTRAINT IF EXISTS pay_cycles_status_check;
ALTER TABLE pay_cycles ADD CONSTRAINT pay_cycles_status_check
    CHECK (status IN ('pending', 'processing', 'successful', 'partially_completed', 'completed', 'partial_failure', 'failed'));

-- 5. Transfers: Appendix B normalized statuses (pending, success, failed, retrying) + legacy compatibility
ALTER TABLE transfers DROP CONSTRAINT IF EXISTS transfers_status_check;
ALTER TABLE transfers ADD CONSTRAINT transfers_status_check
    CHECK (status IN ('pending', 'processing', 'retrying', 'success', 'failed', 'reversed'));

-- 6. Audit logs: append-only immutability trigger (no UPDATE or DELETE)
CREATE OR REPLACE FUNCTION prevent_audit_log_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs are append-only and immutable';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_prevent_audit_log_mutation ON audit_logs;
CREATE TRIGGER trg_prevent_audit_log_mutation
BEFORE UPDATE OR DELETE ON audit_logs
FOR EACH ROW
EXECUTE FUNCTION prevent_audit_log_mutation();
