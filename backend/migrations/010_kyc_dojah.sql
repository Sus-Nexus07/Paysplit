-- Phase 3C: Dojah KYC integration (normalized statuses + one in-flight verification per user).
ALTER TABLE kyc_verifications DROP CONSTRAINT IF EXISTS kyc_verifications_status_check;
ALTER TABLE kyc_verifications ADD CONSTRAINT kyc_verifications_status_check
    CHECK (status IN ('pending', 'in_review', 'approved', 'verified', 'rejected', 'failed'));

CREATE UNIQUE INDEX IF NOT EXISTS idx_kyc_verifications_one_in_flight
    ON kyc_verifications(user_id)
    WHERE status IN ('pending', 'in_review');
