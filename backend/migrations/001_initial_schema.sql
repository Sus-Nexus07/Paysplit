-- PaySplit Initial Relational Schema (Supabase PostgreSQL)
-- All monetary values are stored in integer kobo (1 NGN = 100 kobo).
-- Percentages are stored in integer basis points (100% = 10000 bps).

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. User profiles (1:1 with Supabase auth.users)
CREATE TABLE IF NOT EXISTS profiles (
    id UUID PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    full_name TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    kyc_status TEXT NOT NULL DEFAULT 'unverified'
        CHECK (kyc_status IN ('unverified', 'pending', 'verified', 'rejected', 'failed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. KYC verifications (Dojah sandbox)
CREATE TABLE IF NOT EXISTS kyc_verifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    provider TEXT NOT NULL DEFAULT 'dojah',
    verification_type TEXT NOT NULL CHECK (verification_type IN ('nin', 'bvn', 'liveness')),
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'verified', 'rejected', 'failed')),
    provider_reference TEXT,
    masked_id_number TEXT NOT NULL DEFAULT '',
    failure_reason TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_kyc_verifications_user_id ON kyc_verifications(user_id);

-- 3. Dedicated collection accounts (HePaid sandbox)
CREATE TABLE IF NOT EXISTS collection_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    provider TEXT NOT NULL DEFAULT 'hepaid',
    account_number TEXT NOT NULL,
    bank_name TEXT NOT NULL,
    bank_code TEXT NOT NULL DEFAULT '',
    account_name TEXT NOT NULL,
    provider_reference TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'inactive', 'suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, account_number),
    UNIQUE (provider, provider_reference)
);
CREATE INDEX idx_collection_accounts_user_id ON collection_accounts(user_id);

-- 4. Wallets (main unallocated/clearing balance & savings wallet)
CREATE TABLE IF NOT EXISTS wallets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    wallet_type TEXT NOT NULL CHECK (wallet_type IN ('main', 'savings')),
    currency TEXT NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    available_kobo BIGINT NOT NULL DEFAULT 0 CHECK (available_kobo >= 0),
    reserved_kobo BIGINT NOT NULL DEFAULT 0 CHECK (reserved_kobo >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, wallet_type)
);
CREATE INDEX idx_wallets_user_id ON wallets(user_id);

-- 5. Beneficiaries
CREATE TABLE IF NOT EXISTS beneficiaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    bank_name TEXT NOT NULL,
    bank_code TEXT NOT NULL,
    account_number TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'inactive', 'archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, bank_code, account_number)
);
CREATE INDEX idx_beneficiaries_user_id ON beneficiaries(user_id);

-- 6. Split rules
CREATE TABLE IF NOT EXISTS split_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    target_type TEXT NOT NULL CHECK (target_type IN ('savings', 'beneficiary')),
    beneficiary_id UUID REFERENCES beneficiaries(id) ON DELETE RESTRICT,
    allocation_type TEXT NOT NULL CHECK (allocation_type IN ('fixed', 'percentage')),
    fixed_amount_kobo BIGINT NOT NULL DEFAULT 0 CHECK (fixed_amount_kobo >= 0),
    percentage_bps INTEGER NOT NULL DEFAULT 0 CHECK (percentage_bps >= 0 AND percentage_bps <= 10000),
    priority INTEGER NOT NULL DEFAULT 100 CHECK (priority >= 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_split_rule_target CHECK (
        (target_type = 'savings' AND beneficiary_id IS NULL) OR
        (target_type = 'beneficiary' AND beneficiary_id IS NOT NULL)
    ),
    CONSTRAINT chk_split_rule_allocation CHECK (
        (allocation_type = 'fixed' AND fixed_amount_kobo > 0 AND percentage_bps = 0) OR
        (allocation_type = 'percentage' AND percentage_bps > 0 AND fixed_amount_kobo = 0)
    )
);
CREATE INDEX idx_split_rules_user_priority ON split_rules(user_id, is_active, priority);

-- 7. Incoming payments
CREATE TABLE IF NOT EXISTS incoming_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    collection_account_id UUID NOT NULL REFERENCES collection_accounts(id) ON DELETE RESTRICT,
    provider TEXT NOT NULL DEFAULT 'hepaid',
    provider_reference TEXT NOT NULL,
    amount_kobo BIGINT NOT NULL CHECK (amount_kobo > 0),
    currency TEXT NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'confirmed', 'failed')),
    raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    confirmed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, provider_reference)
);
CREATE INDEX idx_incoming_payments_user_id ON incoming_payments(user_id, created_at DESC);

-- 8. Pay cycles (prevents duplicate processing of an incoming payment)
CREATE TABLE IF NOT EXISTS pay_cycles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    incoming_payment_id UUID NOT NULL UNIQUE REFERENCES incoming_payments(id) ON DELETE RESTRICT,
    idempotency_key TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'completed', 'partial_failure', 'failed')),
    total_amount_kobo BIGINT NOT NULL CHECK (total_amount_kobo > 0),
    allocated_kobo BIGINT NOT NULL DEFAULT 0 CHECK (allocated_kobo >= 0),
    unallocated_kobo BIGINT NOT NULL DEFAULT 0 CHECK (unallocated_kobo >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);
CREATE INDEX idx_pay_cycles_user_id ON pay_cycles(user_id, created_at DESC);

-- 9. Double-entry ledger accounts
CREATE TABLE IF NOT EXISTS ledger_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES profiles(id) ON DELETE CASCADE,
    account_type TEXT NOT NULL
        CHECK (account_type IN ('external_clearing', 'user_main_available', 'user_main_reserved', 'user_savings', 'external_payout')),
    name TEXT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, account_type)
);

-- 10. Double-entry ledger transactions
CREATE TABLE IF NOT EXISTS ledger_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    pay_cycle_id UUID REFERENCES pay_cycles(id) ON DELETE RESTRICT,
    idempotency_key TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL,
    reference TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_ledger_transactions_user_id ON ledger_transactions(user_id, created_at DESC);

-- 11. Double-entry ledger entries (immutable; sum of debits must equal sum of credits per transaction)
CREATE TABLE IF NOT EXISTS ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL REFERENCES ledger_transactions(id) ON DELETE RESTRICT,
    ledger_account_id UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE RESTRICT,
    entry_type TEXT NOT NULL CHECK (entry_type IN ('debit', 'credit')),
    amount_kobo BIGINT NOT NULL CHECK (amount_kobo > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_ledger_entries_tx_id ON ledger_entries(transaction_id);
CREATE INDEX idx_ledger_entries_account_id ON ledger_entries(ledger_account_id);

-- 12. Beneficiary transfers
CREATE TABLE IF NOT EXISTS transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    pay_cycle_id UUID NOT NULL REFERENCES pay_cycles(id) ON DELETE RESTRICT,
    beneficiary_id UUID NOT NULL REFERENCES beneficiaries(id) ON DELETE RESTRICT,
    split_rule_id UUID REFERENCES split_rules(id) ON DELETE SET NULL,
    amount_kobo BIGINT NOT NULL CHECK (amount_kobo > 0),
    idempotency_key TEXT NOT NULL UNIQUE,
    provider TEXT NOT NULL DEFAULT 'hepaid',
    provider_reference TEXT,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'success', 'failed', 'reversed')),
    failure_reason TEXT NOT NULL DEFAULT '',
    initiated_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, provider_reference),
    UNIQUE (pay_cycle_id, beneficiary_id, split_rule_id)
);
CREATE INDEX idx_transfers_user_id ON transfers(user_id, created_at DESC);

-- 13. Webhook events (idempotent ingestion)
CREATE TABLE IF NOT EXISTS webhook_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider TEXT NOT NULL,
    event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    signature_valid BOOLEAN NOT NULL DEFAULT FALSE,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'received'
        CHECK (status IN ('received', 'processed', 'ignored', 'failed')),
    error_message TEXT NOT NULL DEFAULT '',
    processed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, event_id)
);

-- 14. Notifications
CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    channel TEXT NOT NULL DEFAULT 'in_app' CHECK (channel IN ('in_app', 'email')),
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    email_sent BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_notifications_user_unread ON notifications(user_id, is_read, created_at DESC);

-- 15. Audit logs
CREATE TABLE IF NOT EXISTS audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES profiles(id) ON DELETE SET NULL,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('user', 'system', 'webhook')),
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip_address TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_user_id ON audit_logs(user_id, created_at DESC);
