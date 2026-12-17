-- Migration 007: HePaid Phase 3A integration support
-- 1. Collection accounts: allow pending/active/failed statuses and enforce one account per user+provider.
ALTER TABLE collection_accounts
    DROP CONSTRAINT IF EXISTS collection_accounts_status_check;

ALTER TABLE collection_accounts
    ADD CONSTRAINT collection_accounts_status_check
    CHECK (status IN ('pending', 'active', 'failed', 'inactive', 'suspended'));

CREATE UNIQUE INDEX IF NOT EXISTS idx_collection_accounts_user_provider
    ON collection_accounts(user_id, provider);

-- 2. Transfers: track fee_kobo, attempt_count, and next_retry_at for worker retries & polling.
ALTER TABLE transfers
    ADD COLUMN IF NOT EXISTS fee_kobo BIGINT NOT NULL DEFAULT 0 CHECK (fee_kobo >= 0),
    ADD COLUMN IF NOT EXISTS attempt_count INT NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    ADD COLUMN IF NOT EXISTS next_retry_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_transfers_worker_pending
    ON transfers(status, next_retry_at, created_at)
    WHERE status IN ('pending', 'processing');

-- 3. Transfer attempts log (FR-28 traceability for every submission/poll attempt).
CREATE TABLE IF NOT EXISTS transfer_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_id UUID NOT NULL REFERENCES transfers(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    attempt_number INT NOT NULL CHECK (attempt_number > 0),
    status TEXT NOT NULL,
    provider_reference TEXT NOT NULL DEFAULT '',
    fee_kobo BIGINT NOT NULL DEFAULT 0,
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (transfer_id, attempt_number)
);

CREATE INDEX IF NOT EXISTS idx_transfer_attempts_transfer
    ON transfer_attempts(transfer_id, attempt_number DESC);

-- 4. Sweeper runs log (for admin reconciliation status & last successful sweep timestamp).
CREATE TABLE IF NOT EXISTS sweep_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    status TEXT NOT NULL CHECK (status IN ('running', 'succeeded', 'failed')),
    events_processed INT NOT NULL DEFAULT 0,
    transfers_submitted INT NOT NULL DEFAULT 0,
    transfers_polled INT NOT NULL DEFAULT 0,
    credits_polled INT NOT NULL DEFAULT 0,
    mismatch_count INT NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_sweep_runs_status_completed
    ON sweep_runs(status, completed_at DESC);
