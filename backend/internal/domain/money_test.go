package domain

import (
	"errors"
	"testing"
)

func TestKoboPercentageOf(t *testing.T) {
	tests := []struct {
		name    string
		amount  Kobo
		bps     BasisPoints
		want    Kobo
		wantErr error
	}{
		{
			name:   "10 percent of 600,000 NGN",
			amount: NairaToKobo(600_000),
			bps:    1000,
			want:   NairaToKobo(60_000),
		},
		{
			name:   "12.5 percent of 100 NGN",
			amount: NairaToKobo(100),
			bps:    1250,
			want:   1250, // ₦12.50
		},
		{
			name:   "deterministic floor on indivisible kobo",
			amount: 100, // ₦1.00 = 100 kobo
			bps:    3333,
			want:   33, // 333300 / 10000 = 33 kobo
		},
		{
			name:    "negative amount rejected",
			amount:  -100,
			bps:     1000,
			wantErr: ErrInvalidAmount,
		},
		{
			name:    "bps over 100 percent rejected",
			amount:  10000,
			bps:     10001,
			wantErr: ErrInvalidRule,
		},
		{
			name:    "negative bps rejected",
			amount:  10000,
			bps:     -1,
			wantErr: ErrInvalidRule,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.amount.PercentageOf(tc.bps)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestKoboFormatNaira(t *testing.T) {
	if got := Kobo(60000000).FormatNaira(); got != "₦600000.00" {
		t.Fatalf("got %q, want %q", got, "₦600000.00")
	}
	if got := Kobo(-125).FormatNaira(); got != "-₦1.25" {
		t.Fatalf("got %q, want %q", got, "-₦1.25")
	}
}
