package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	ngLocalPhoneRe = regexp.MustCompile(`^0[789][01]\d{8}$`)
	e164PhoneRe    = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)
	countryCodeRe  = regexp.MustCompile(`^[A-Z]{2}$`)
	bankAccountRe  = regexp.MustCompile(`^\d{6,20}$`)
)

// ValidWalletCategories lists supported wallet categories per PRD FR-09.
var ValidWalletCategories = map[string]bool{
	"Savings":    true,
	"Emergency":  true,
	"Rent":       true,
	"Bills":      true,
	"Education":  true,
	"Travel":     true,
	"Investment": true,
	"Other":      true,
}

// ValidBeneficiaryCategories lists supported beneficiary categories per PRD FR-12.
var ValidBeneficiaryCategories = map[string]bool{
	"Family":    true,
	"Personal":  true,
	"Rent":      true,
	"Utilities": true,
	"Education": true,
	"Bills":     true,
	"Other":     true,
}

// ValidateCountryAndPhone validates ISO-3166 alpha-2 country and phone format per FR-03.
func ValidateCountryAndPhone(country, phone string) (string, string, error) {
	c := strings.ToUpper(strings.TrimSpace(country))
	p := strings.TrimSpace(phone)
	if !countryCodeRe.MatchString(c) {
		return "", "", fmt.Errorf("%w: country must be a 2-letter ISO code", ErrInvalidRule)
	}
	if c == "NG" {
		if ngLocalPhoneRe.MatchString(p) || (strings.HasPrefix(p, "+234") && len(p) == 14 && e164PhoneRe.MatchString(p)) {
			return c, p, nil
		}
		return "", "", fmt.Errorf("%w: invalid Nigerian phone number format", ErrInvalidRule)
	}
	if !e164PhoneRe.MatchString(p) {
		return "", "", fmt.Errorf("%w: phone number must be in E.164 format (e.g. +14155552671)", ErrInvalidRule)
	}
	return c, p, nil
}

// ValidateBankAccountNumber validates a numeric bank account number (NUBAN or international).
func ValidateBankAccountNumber(acct string) error {
	if !bankAccountRe.MatchString(strings.TrimSpace(acct)) {
		return fmt.Errorf("%w: account_number must be 6-20 digits", ErrInvalidRule)
	}
	return nil
}

// MaskAccountNumber masks all but the last 4 characters of an account number per FR-12/FR-13.
func MaskAccountNumber(acct string) string {
	trimmed := strings.TrimSpace(acct)
	if len(trimmed) <= 4 {
		return strings.Repeat("*", len(trimmed))
	}
	return strings.Repeat("*", len(trimmed)-4) + trimmed[len(trimmed)-4:]
}

// ComputeNextExpectedDate computes the next occurrence of expectedDay (1..31)
// with month-end fallback when a month has fewer days (FR-08).
var lagosLoc = func() *time.Location {
	loc, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		return time.FixedZone("WAT", 3600)
	}
	return loc
}()

func ComputeNextExpectedDate(expectedDay int, now time.Time) *time.Time {
	if expectedDay < 1 || expectedDay > 31 {
		return nil
	}
	lagosNow := now.In(lagosLoc)
	candidate := clampedMonthDay(lagosNow.Year(), lagosNow.Month(), expectedDay)
	today := time.Date(lagosNow.Year(), lagosNow.Month(), lagosNow.Day(), 0, 0, 0, 0, lagosLoc)
	if candidate.Before(today) {
		nextMonth := today.AddDate(0, 1, 0)
		candidate = clampedMonthDay(nextMonth.Year(), nextMonth.Month(), expectedDay)
	}
	return &candidate
}

func clampedMonthDay(year int, month time.Month, day int) time.Time {
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, lagosLoc).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(year, month, day, 0, 0, 0, 0, lagosLoc)
}
