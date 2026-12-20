package service

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"context"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

type TransactionReceipt struct {
	TransactionID     string      `json:"transaction_id"`
	Reference         string      `json:"reference"`
	Type              string      `json:"type"`
	Description       string      `json:"description"`
	AmountKobo        domain.Kobo `json:"amount_kobo"`
	AmountNaira       string      `json:"amount_naira"`
	Currency          string      `json:"currency"`
	Status            string      `json:"status"`
	Date              time.Time   `json:"date"`
	Source            string      `json:"source"`
	IsSimulated       bool        `json:"is_simulated"`
	Destination       string      `json:"destination,omitempty"`
	UnverifiedName    bool        `json:"unverified_name,omitempty"`
	RuleName          string      `json:"rule_name,omitempty"`
	PayCycleID        string      `json:"pay_cycle_id,omitempty"`
	ProviderReference string      `json:"provider_reference,omitempty"`
	FeeKobo           domain.Kobo `json:"fee_kobo"`
}

func (s *APIService) GetTransactionReceipt(ctx context.Context, userID, txID string) (TransactionReceipt, error) {
	var receipt TransactionReceipt
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		rec, err := tx.GetTransactionByID(ctx, userID, txID)
		if err != nil {
			return err
		}
		source := rec.Source
		if source == "" {
			if rec.IsSimulated || strings.HasPrefix(rec.Reference, "SIM-") {
				source = "Simulated (sandbox)"
				rec.IsSimulated = true
			} else if rec.Type == "salary_received" || rec.Type == "beneficiary_transfer" {
				source = "Payment provider"
			} else {
				source = "Internal ledger"
			}
		}

		receipt = TransactionReceipt{
			TransactionID: rec.ID,
			Reference:     rec.Reference,
			Type:          rec.Type,
			Description:   rec.Description,
			AmountKobo:    rec.AmountKobo,
			AmountNaira:   FormatKoboAsNaira(rec.AmountKobo),
			Currency:      rec.Currency,
			Status:        rec.Status,
			Date:          rec.CreatedAt,
			Source:        source,
			IsSimulated:   rec.IsSimulated,
			PayCycleID:    rec.PayCycleID,
		}

		if rec.PayCycleID != "" {
			if allocs, aErr := tx.ListPayCycleAllocations(ctx, userID, rec.PayCycleID); aErr == nil {
				for _, a := range allocs {
					if a.ActualKobo == rec.AmountKobo {
						receipt.RuleName = a.RuleName
						receipt.Destination = string(a.TargetType)
						break
					}
				}
			}
		}
		if rec.BeneficiaryID != "" {
			if ben, bErr := tx.GetBeneficiaryByID(ctx, userID, rec.BeneficiaryID); bErr == nil && !ben.NameVerified {
				receipt.UnverifiedName = true
			}
		}
		return nil
	})
	return receipt, err
}

func (s *APIService) WriteStatementCSV(ctx context.Context, userID string, from, to *time.Time, w io.Writer) error {
	var records []domain.TransactionRecord
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		offset := 0
		const pageSize = 100
		for {
			rows, total, err := tx.ListTransactions(ctx, userID, repository.TransactionFilter{
				From:   from,
				To:     to,
				Limit:  pageSize,
				Offset: offset,
			})
			if err != nil {
				return err
			}
			records = append(records, rows...)
			offset += len(rows)
			if len(rows) == 0 || offset >= total {
				break
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	cw := csv.NewWriter(w)
	header := []string{
		"Transaction ID",
		"Date (ISO-8601)",
		"Reference",
		"Type",
		"Description",
		"Status",
		"Source",
		"Amount (Kobo)",
		"Amount (NGN)",
	}
	if err := cw.Write(header); err != nil {
		return err
	}

	var totalKobo domain.Kobo
	for _, r := range records {
		totalKobo += r.AmountKobo
		src := r.Source
		if src == "" {
			if r.IsSimulated || strings.HasPrefix(r.Reference, "SIM-") {
				src = "Simulated (sandbox)"
			} else {
				src = "Standard"
			}
		}
		row := []string{
			SanitizeCSVCell(r.ID),
			SanitizeCSVCell(r.CreatedAt.UTC().Format(time.RFC3339)),
			SanitizeCSVCell(r.Reference),
			SanitizeCSVCell(r.Type),
			SanitizeCSVCell(r.Description),
			SanitizeCSVCell(r.Status),
			SanitizeCSVCell(src),
			fmt.Sprintf("%d", r.AmountKobo),
			FormatKoboAsNaira(r.AmountKobo),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}

	totalsRow := []string{
		"TOTALS",
		"",
		fmt.Sprintf("%d transactions", len(records)),
		"",
		"",
		"",
		"",
		fmt.Sprintf("%d", totalKobo),
		FormatKoboAsNaira(totalKobo),
	}
	if err := cw.Write(totalsRow); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

// SanitizeCSVCell prevents CSV formula injection by prefixing cells starting with
// '=', '+', '-', '@', tab, or carriage return with a single quote.
func SanitizeCSVCell(val string) string {
	if val == "" {
		return ""
	}
	switch val[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + val
	default:
		return val
	}
}

func FormatKoboAsNaira(k domain.Kobo) string {
	neg := k < 0
	if neg {
		k = -k
	}
	whole := int64(k) / 100
	frac := int64(k) % 100
	if neg {
		return fmt.Sprintf("-%d.%02d", whole, frac)
	}
	return fmt.Sprintf("%d.%02d", whole, frac)
}
