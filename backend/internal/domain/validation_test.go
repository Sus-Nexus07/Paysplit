package domain

import (
	"testing"
	"time"
)

func TestValidateCountryAndPhone(t *testing.T) {
	if _, _, err := ValidateCountryAndPhone("ng", "08012345678"); err != nil {
		t.Fatalf("expected valid NG local phone, got %v", err)
	}
	if _, _, err := ValidateCountryAndPhone("NG", "+2348012345678"); err != nil {
		t.Fatalf("expected valid NG E.164 phone, got %v", err)
	}
	if _, _, err := ValidateCountryAndPhone("NG", "12345"); err == nil {
		t.Fatal("expected invalid NG phone to fail")
	}
	if _, _, err := ValidateCountryAndPhone("US", "+14155552671"); err != nil {
		t.Fatalf("expected valid US E.164 phone, got %v", err)
	}
	if _, _, err := ValidateCountryAndPhone("US", "4155552671"); err == nil {
		t.Fatal("expected non-E.164 US phone to fail")
	}
}

func TestMaskAccountNumber(t *testing.T) {
	if got := MaskAccountNumber("0123456789"); got != "******6789" {
		t.Fatalf("expected ******6789, got %q", got)
	}
	if got := MaskAccountNumber("1234"); got != "****" {
		t.Fatalf("expected ****, got %q", got)
	}
}

func TestComputeNextExpectedDate_MonthEndFallback(t *testing.T) {
	// Feb 15, 2026 (non-leap year): day 31 clamps to Feb 28.
	now := time.Date(2026, time.February, 15, 10, 0, 0, 0, time.UTC)
	got := ComputeNextExpectedDate(31, now)
	if got == nil || got.Day() != 28 || got.Month() != time.February {
		t.Fatalf("expected 2026-02-28, got %v", got)
	}

	// Feb 28 after Feb 28 -> wait: on Mar 1, day 31 -> Mar 31.
	nowMar := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	gotMar := ComputeNextExpectedDate(31, nowMar)
	if gotMar == nil || gotMar.Day() != 31 || gotMar.Month() != time.March {
		t.Fatalf("expected 2026-03-31, got %v", gotMar)
	}
}
