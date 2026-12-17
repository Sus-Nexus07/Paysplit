-- Migration 008: Provider fee expense ledger accounting and full virtual-account bank list.

-- 1. Allow provider_fee_expense ledger accounts.
ALTER TABLE ledger_accounts
    DROP CONSTRAINT IF EXISTS ledger_accounts_account_type_check;

ALTER TABLE ledger_accounts
    ADD CONSTRAINT ledger_accounts_account_type_check
    CHECK (account_type IN (
        'external_clearing',
        'user_main_available',
        'user_main_reserved',
        'user_savings',
        'external_payout',
        'provider_fee_expense'
    ));

-- 2. Track provider collection fees on incoming_payments.
ALTER TABLE incoming_payments
    ADD COLUMN IF NOT EXISTS fee_kobo BIGINT NOT NULL DEFAULT 0 CHECK (fee_kobo >= 0);

-- 3. Persist all partner bank accounts[] returned by HePaid on collection_accounts.
ALTER TABLE collection_accounts
    ADD COLUMN IF NOT EXISTS accounts JSONB NOT NULL DEFAULT '[]'::jsonb;
