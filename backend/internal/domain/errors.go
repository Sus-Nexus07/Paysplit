package domain

import "errors"

var (
	ErrInvalidAmount       = errors.New("invalid monetary amount")
	ErrInvalidRule         = errors.New("invalid split rule")
	ErrInsufficientFunds   = errors.New("insufficient funds")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrForbidden           = errors.New("forbidden")
	ErrKYCRequired         = errors.New("kyc verification required")
	ErrNotFound            = errors.New("resource not found")
	ErrConflict            = errors.New("resource conflict")
	ErrDuplicateEvent      = errors.New("duplicate event")
	ErrDuplicatePayCycle   = errors.New("duplicate pay cycle")
	ErrUnbalancedLedger    = errors.New("ledger debits do not equal credits")
	ErrProviderUnavailable = errors.New("external provider unavailable")
)
