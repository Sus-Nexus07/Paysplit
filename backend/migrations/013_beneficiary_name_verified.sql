-- Phase 3F: Track whether a beneficiary's bank account name was verified via provider lookup.
ALTER TABLE beneficiaries
    ADD COLUMN IF NOT EXISTS name_verified BOOLEAN NOT NULL DEFAULT TRUE;
