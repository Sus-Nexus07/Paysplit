package monnify

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

func TestParseAndFormatNairaMoney(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantKobo  domain.Kobo
		wantNaira string
		wantErr   bool
	}{
		{name: "zero", input: "0", wantKobo: 0, wantNaira: "0.00"},
		{name: "zero_two_decimals", input: "0.00", wantKobo: 0, wantNaira: "0.00"},
		{name: "one_kobo", input: "0.01", wantKobo: 1, wantNaira: "0.01"},
		{name: "ten_kobo_short", input: "0.1", wantKobo: 10, wantNaira: "0.10"},
		{name: "integer_naira", input: "100", wantKobo: 10000, wantNaira: "100.00"},
		{name: "fractional_fee", input: "10.75", wantKobo: 1075, wantNaira: "10.75"},
		{name: "large_amount", input: "999999999999.99", wantKobo: 99999999999999, wantNaira: "999999999999.99"},
		{name: "too_many_decimals", input: "10.123", wantErr: true},
		{name: "negative", input: "-5.00", wantErr: true},
		{name: "scientific_notation", input: "1e5", wantErr: true},
		{name: "alpha", input: "12ab", wantErr: true},
		{name: "overflow", input: "92233720368547758.08", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kobo, err := ParseNairaStringToKobo(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got kobo=%d", tc.input, kobo)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if kobo != tc.wantKobo {
				t.Fatalf("got %d kobo, want %d", kobo, tc.wantKobo)
			}
			formatted, err := FormatKoboToNairaString(kobo)
			if err != nil {
				t.Fatalf("format error: %v", err)
			}
			if formatted != tc.wantNaira {
				t.Fatalf("formatted=%q, want %q", formatted, tc.wantNaira)
			}
			// Round-trip check
			roundTrip, err := ParseNairaNumberToKobo(json.Number(formatted))
			if err != nil || roundTrip != kobo {
				t.Fatalf("round-trip failed: got (%d, %v), want %d", roundTrip, err, kobo)
			}
		})
	}
}

func TestMoneyRoundTripProperty(t *testing.T) {
	samples := []domain.Kobo{0, 1, 9, 10, 99, 100, 105, 999, 10000, 123456789, domain.Kobo(math.MaxInt64 - 1)}
	for _, k := range samples {
		num, err := FormatKoboToNairaJSON(k)
		if err != nil {
			t.Fatalf("format %d: %v", k, err)
		}
		back, err := ParseNairaNumberToKobo(num)
		if err != nil {
			t.Fatalf("parse %q: %v", num, err)
		}
		if back != k {
			t.Fatalf("round-trip mismatch for %d: got %d (%q)", k, back, num)
		}
	}
}
