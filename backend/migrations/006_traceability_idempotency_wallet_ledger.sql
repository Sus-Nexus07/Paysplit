-- Migration 006: Multi-payment traceability (pay_cycle_payments),
-- DB-backed HTTP idempotency keys, and per-wallet ledger accounts.

-- 1. Traceability (FR-28): link every pay_cycle (automatic or multi-payment manual Run Now)
-- to its originating incoming_payments.
CREATE TABLE IF NOT EXISTS pay_cycle_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pay_cycle_id UUID NOT NULL REFERENCES pay_cycles(id) ON DELETE CASCADE,
    incoming_payment_id UUID NOT NULL REFERENCES incoming_payments(id) ON DELETE RESTRICT,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    amount_kobo BIGINT NOT NULL CHECK (amount_kobo > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (pay_cycle_id, incoming_payment_id)
);

CREATE INDEX IF NOT EXISTS idx_pay_cycle_payments_payment ON pay_cycle_payments(incoming_payment_id);
CREATE INDEX IF NOT EXISTS idx_pay_cycle_payments_user ON pay_cycle_payments(user_id);

-- 2. Persistent Idempotency-Key store scoped to (user_id, endpoint, idempotency_key)
-- with request body hash verification.
CREATE TABLE IF NOT EXISTS idempotency_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    status_code INT NOT NULL,
    response_body JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, endpoint, idempotency_key)
);

-- 3. Per-goal-wallet ledger accounts so all wallet balances are derivable from the ledger.
ALTER TABLE ledger_accounts
    ADD COLUMN IF NOT EXISTS wallet_id UUID REFERENCES wallets(id) ON DELETE SET NULL;

ALTER TABLE ledger_accounts
    DROP CONSTRAINT IF EXISTS ledger_accounts_user_id_account_type_key;

CREATE UNIQUE INDEX IF NOT EXISTS idx_ledger_accounts_user_type_no_wallet
    ON ledger_accounts(user_id, account_type)
    WHERE user_id IS NOT NULL AND wallet_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_ledger_accounts_wallet
    ON ledger_accounts(wallet_id)
    WHERE wallet_id IS NOT NULL;
