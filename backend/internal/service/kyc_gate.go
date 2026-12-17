package service

import (
	"fmt"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

// RestrictedAction identifies a financial action gated by KYC and tier limits (FR-06).
type RestrictedAction string

const (
	ActionActivateRule  RestrictedAction = "activate_rule"
	ActionSalaryAccount RestrictedAction = "salary_account"
	ActionRunNow        RestrictedAction = "run_now"
	ActionTransfer      RestrictedAction = "transfer"
	ActionWalletToMain  RestrictedAction = "wallet_to_main"
)

// TierLimitsConfig defines single-transaction limits for verified and unverified tiers.
type TierLimitsConfig struct {
	VerifiedSingleTxLimitKobo   domain.Kobo
	UnverifiedSingleTxLimitKobo domain.Kobo
}

// DefaultTierLimits returns conservative default limits (5,000,000 NGN verified; 0 unverified).
func DefaultTierLimits() TierLimitsConfig {
	return TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.NairaToKobo(5_000_000),
		UnverifiedSingleTxLimitKobo: 0,
	}
}

// CheckFinancialEligibility is the single centralized KYC + tiered-limit gate
// enforced by the service layer for all restricted financial actions (FR-06).
func CheckFinancialEligibility(profile domain.Profile, action RestrictedAction, amountKobo domain.Kobo, limits TierLimitsConfig) error {
	if !profile.KYCStatus.IsApproved() {
		return fmt.Errorf("%w: complete identity verification to perform %s", domain.ErrKYCRequired, action)
	}
	if amountKobo > 0 && limits.VerifiedSingleTxLimitKobo > 0 && amountKobo > limits.VerifiedSingleTxLimitKobo {
		return fmt.Errorf("%w: amount %s exceeds verified limit %s", domain.ErrTierLimitExceeded, amountKobo.FormatNaira(), limits.VerifiedSingleTxLimitKobo.FormatNaira())
	}
	return nil
}
