package monnify

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

const maxNairaWhole = math.MaxInt64 / 100

// ParseNairaStringToKobo converts a decimal Naira string (e.g. "100", "10.75", "0.01")
// into exact integer kobo without using floating-point arithmetic.
// Rejects negative numbers, > 2 decimal places, scientific notation, and int64 overflow.
func ParseNairaStringToKobo(raw string) (domain.Kobo, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty naira amount")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("negative naira amount %q not allowed", raw)
	}
	s = strings.TrimPrefix(s, "+")
	if strings.ContainsAny(s, "eE") {
		return 0, fmt.Errorf("scientific notation %q not supported", raw)
	}

	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("invalid naira amount %q", raw)
	}
	wholeStr := parts[0]
	if wholeStr == "" {
		wholeStr = "0"
	}
	for i := 0; i < len(wholeStr); i++ {
		if wholeStr[i] < '0' || wholeStr[i] > '9' {
			return 0, fmt.Errorf("invalid digit in naira amount %q", raw)
		}
	}

	fracStr := ""
	if len(parts) == 2 {
		fracStr = parts[1]
		if len(fracStr) > 2 {
			return 0, fmt.Errorf("naira amount %q has more than 2 decimal places", raw)
		}
		for i := 0; i < len(fracStr); i++ {
			if fracStr[i] < '0' || fracStr[i] > '9' {
				return 0, fmt.Errorf("invalid decimal digit in naira amount %q", raw)
			}
		}
	}
	for len(fracStr) < 2 {
		fracStr += "0"
	}

	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("naira amount %q overflows int64: %w", raw, err)
	}
	if whole > maxNairaWhole {
		return 0, fmt.Errorf("naira amount %q overflows kobo int64", raw)
	}
	koboFrac, err := strconv.ParseInt(fracStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid fractional kobo %q: %w", raw, err)
	}
	if whole == maxNairaWhole && koboFrac > math.MaxInt64%100 {
		return 0, fmt.Errorf("naira amount %q overflows kobo int64", raw)
	}
	return domain.Kobo(whole*100 + koboFrac), nil
}

// ParseNairaNumberToKobo converts a json.Number Naira value into exact integer kobo.
func ParseNairaNumberToKobo(num json.Number) (domain.Kobo, error) {
	if strings.TrimSpace(num.String()) == "" {
		return 0, nil
	}
	return ParseNairaStringToKobo(num.String())
}

// FormatKoboToNairaString formats integer kobo as a 2-decimal Naira string (e.g. 50000 -> "500.00").
func FormatKoboToNairaString(k domain.Kobo) (string, error) {
	if k < 0 {
		return "", fmt.Errorf("negative kobo %d not allowed", k)
	}
	whole := int64(k) / 100
	frac := int64(k) % 100
	return fmt.Sprintf("%d.%02d", whole, frac), nil
}

// FormatKoboToNairaJSON formats integer kobo as an exact json.Number Naira value.
func FormatKoboToNairaJSON(k domain.Kobo) (json.Number, error) {
	s, err := FormatKoboToNairaString(k)
	if err != nil {
		return "", err
	}
	return json.Number(s), nil
}
