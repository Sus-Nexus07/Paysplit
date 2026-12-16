-- Migration 005: Phase 2A HTTP API alignment (FR-09..FR-24, FR-30..FR-32)
-- Preserves applied migrations 001-004 without editing history.

-- 1. Beneficiaries: category, account_name (from provider lookup), and optional narration (FR-12)
ALTER TABLE beneficiaries
    ADD COLUMN IF NOT EXISTS category TEXT NOT NULL DEFAULT 'Other',
    ADD COLUMN IF NOT EXISTS account_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS narration TEXT NOT NULL DEFAULT '';

-- 2. Incoming payments: track allocated_kobo so manual Run Now never double-allocates (FR-18)
ALTER TABLE incoming_payments
    ADD COLUMN IF NOT EXISTS allocated_kobo BIGINT NOT NULL DEFAULT 0;

ALTER TABLE incoming_payments DROP CONSTRAINT IF EXISTS incoming_payments_allocated_kobo_check;
ALTER TABLE incoming_payments ADD CONSTRAINT incoming_payments_allocated_kobo_check
    CHECK (allocated_kobo >= 0 AND allocated_kobo <= amount_kobo);

-- 3. Pay cycles: allow incoming_payment_id to be NULL for multi-payment manual Run Now runs
ALTER TABLE pay_cycles
    ALTER COLUMN incoming_payment_id DROP NOT NULL;

-- 4. Pay cycle per-rule execution breakdown (FR-20)
CREATE TABLE IF NOT EXISTS pay_cycle_allocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pay_cycle_id UUID NOT NULL REFERENCES pay_cycles(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    split_rule_id UUID REFERENCES split_rules(id) ON DELETE SET NULL,
    rule_name TEXT NOT NULL,
    target_type TEXT NOT NULL CHECK (target_type IN ('savings', 'beneficiary')),
    wallet_id UUID REFERENCES wallets(id) ON DELETE SET NULL,
    beneficiary_id UUID REFERENCES beneficiaries(id) ON DELETE SET NULL,
    allocation_type TEXT NOT NULL CHECK (allocation_type IN ('fixed', 'percentage')),
    requested_kobo BIGINT NOT NULL CHECK (requested_kobo >= 0),
    actual_kobo BIGINT NOT NULL CHECK (actual_kobo >= 0),
    priority INTEGER NOT NULL CHECK (priority BETWEEN 1 AND 10),
    status TEXT NOT NULL CHECK (status IN ('successful', 'pending', 'failed', 'skipped')),
    skip_reason TEXT NOT NULL DEFAULT '',
    transfer_id UUID REFERENCES transfers(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pay_cycle_allocations_cycle_id ON pay_cycle_allocations(pay_cycle_id);
CREATE INDEX IF NOT EXISTS idx_pay_cycle_allocations_user_id ON pay_cycle_allocations(user_id, created_at DESC);

-- 5. Notification preferences (FR-24)
CREATE TABLE IF NOT EXISTS notification_preferences (
    user_id UUID PRIMARY KEY REFERENCES profiles(id) ON DELETE CASCADE,
    email_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    salary_received_email BOOLEAN NOT NULL DEFAULT TRUE,
    disbursement_receipt_email BOOLEAN NOT NULL DEFAULT TRUE,
    failed_transfer_email BOOLEAN NOT NULL DEFAULT TRUE,
    monthly_summary_email BOOLEAN NOT NULL DEFAULT TRUE,
    in_app_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
