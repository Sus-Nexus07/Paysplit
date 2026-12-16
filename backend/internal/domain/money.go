package domain

import (
	"fmt"
	"math/bits"
)

// Kobo represents a monetary amount in integer kobo (1 NGN = 100 kobo).
// All financial calculations MUST use integer arithmetic to avoid floating-point drift.
type Kobo int64

// BasisPoints represents a percentage in 1/100th of a percent (100% = 10000 bps, 10% = 1000 bps).
// Using basis points allows exact integer percentage representation up to two decimal places (e.g. 12.50% = 1250 bps).
type BasisPoints int64

const (
	KoboPerNaira   Kobo        = 100
	MaxBasisPoints BasisPoints = 10000
	// MaxKoboAmount caps single monetary values at ₦10 trillion (10^15 kobo) for safe accounting bounds.
	MaxKoboAmount Kobo = 1_000_000_000_000_000
)

// NairaToKobo converts whole naira to integer kobo.
func NairaToKobo(naira int64) Kobo {
	return Kobo(naira) * KoboPerNaira
}

// FormatNaira returns a human-readable naira string (e.g. "₦1250.00").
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

// PercentageOf computes (amount * bps) / 10000 using overflow-safe 128-bit integer floor division.
// It returns an error if amount is negative, exceeds MaxKoboAmount, or bps is outside [0, 10000].
func (k Kobo) PercentageOf(bps BasisPoints) (Kobo, error) {
	if k < 0 || k > MaxKoboAmount {
		return 0, fmt.Errorf("%w: amount %d out of bounds [0, %d]", ErrInvalidAmount, k, MaxKoboAmount)
	}
	if bps < 0 || bps > MaxBasisPoints {
		return 0, fmt.Errorf("%w: basis points %d out of range [0, %d]", ErrInvalidRule, bps, MaxBasisPoints)
	}
	hi, lo := bits.Mul64(uint64(k), uint64(bps))
	q, _ := bits.Div64(hi, lo, uint64(MaxBasisPoints))
	return Kobo(q), nil
}
