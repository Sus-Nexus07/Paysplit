package domain

import "errors"

var (
	ErrInvalidAmount         = errors.New("invalid monetary amount")
	ErrInvalidRule           = errors.New("invalid split rule")
	ErrInsufficientFunds     = errors.New("insufficient funds")
	ErrUnauthorized          = errors.New("unauthorized")
	ErrForbidden             = errors.New("forbidden")
	ErrKYCRequired           = errors.New("kyc verification required")
	ErrNotFound              = errors.New("resource not found")
	ErrConflict              = errors.New("resource conflict")
	ErrDuplicateEvent        = errors.New("duplicate event")
	ErrDuplicatePayCycle     = errors.New("duplicate pay cycle")
	ErrIdempotencyConflict   = errors.New("idempotency key reused with different request payload")
	ErrRuleAlreadyExists     = errors.New("destination already has a split rule")
	ErrWalletNotEmpty        = errors.New("wallet cannot be deleted with non-zero balance or pending transactions")
	ErrNoUnallocatedFunds    = errors.New("no unallocated salary funds available")
	ErrTierLimitExceeded     = errors.New("transaction exceeds tier limit")
	ErrUnbalancedLedger      = errors.New("ledger debits do not equal credits")
	ErrProviderUnavailable   = errors.New("external provider unavailable")
	ErrProviderNotConfigured = errors.New("provider not configured")
	ErrIdentityRequired      = errors.New("valid BVN or NIN is required by the payment gateway")
	ErrGatewayRefused        = errors.New("payment gateway refused the request")
	ErrInvalidRecipient      = errors.New("bank account could not be verified")
	ErrAmbiguousOutcome      = errors.New("ambiguous provider outcome")
	ErrTemporaryFailure      = errors.New("temporary provider failure")
)
