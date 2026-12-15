package domain

import "fmt"

// Kobo represents a monetary amount in integer kobo (1 NGN = 100 kobo).
// All financial calculations MUST use integer arithmetic to avoid floating-point drift.
type Kobo int64

// BasisPoints represents a percentage in 1/100th of a percent (100% = 10000 bps, 10% = 1000 bps).
// Using basis points allows exact integer percentage representation up to two decimal places (e.g. 12.50% = 1250 bps).
type BasisPoints int64

const (
	KoboPerNaira   Kobo        = 100
	MaxBasisPoints BasisPoints = 10000
)

// NairaToKobo converts whole naira to integer kobo.
func NairaToKobo(naira int64) Kobo {
	return Kobo(naira) * KoboPerNaira
}

// FormatNaira returns a human-readable naira string (e.g. "₦1,250.00" without commas: "₦1250.00").
func (k Kobo) FormatNaira() string {
	sign := ""
	val := int64(k)
	if val < 0 {
		sign = "-"
		val = -val
	}
	naira := val / int64(KoboPerNaira)
	rem := val % int64(KoboPerNaira)
	return fmt.Sprintf("%s₦%d.%02d", sign, naira, rem)
}

// PercentageOf computes (amount * bps) / 10000 using deterministic integer floor division.
// It returns an error if bps is negative or exceeds 10000 (100%).
func (k Kobo) PercentageOf(bps BasisPoints) (Kobo, error) {
	if k < 0 {
		return 0, fmt.Errorf("%w: negative amount %d", ErrInvalidAmount, k)
	}
	if bps < 0 || bps > MaxBasisPoints {
		return 0, fmt.Errorf("%w: basis points %d out of range [0, %d]", ErrInvalidRule, bps, MaxBasisPoints)
	}
	// Perform multiplication in int64; for realistic salary amounts (< ₦90 trillion), this will not overflow.
	return Kobo((int64(k) * int64(bps)) / int64(MaxBasisPoints)), nil
}
