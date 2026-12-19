-- Phase 3B: Monnify integration & defensive awaiting_authorization sub-status.
ALTER TABLE transfers
    ADD COLUMN IF NOT EXISTS sub_status TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_transfers_awaiting_auth
    ON transfers(status, sub_status)
    WHERE status = 'pending' AND sub_status = 'awaiting_authorization';
