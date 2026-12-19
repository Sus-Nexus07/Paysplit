package monnify

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

// ComputeWebhookSignature computes Monnify's lowercase hex HMAC-SHA512 over rawBody using secretKey.
func ComputeWebhookSignature(rawBody []byte, secretKey string) string {
	mac := hmac.New(sha512.New, []byte(secretKey))
	mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhookSignature validates the monnify-signature header in constant time.
func VerifyWebhookSignature(rawBody []byte, sigHeader, secretKey string) error {
	provided := strings.ToLower(strings.TrimSpace(sigHeader))
	if provided == "" {
		return fmt.Errorf("missing monnify-signature header")
	}
	if strings.TrimSpace(secretKey) == "" {
		return fmt.Errorf("monnify secret key not configured")
	}
	expected := ComputeWebhookSignature(rawBody, secretKey)
	if !hmac.Equal([]byte(provided), []byte(expected)) {
		return fmt.Errorf("invalid monnify-signature")
	}
	return nil
}

type webhookEnvelope struct {
	EventType string          `json:"eventType"`
	EventData json.RawMessage `json:"eventData"`
}

type webhookTransactionData struct {
	Product struct {
		Reference string `json:"reference"`
		Type      string `json:"type"`
	} `json:"product"`
	TransactionReference string      `json:"transactionReference"`
	PaymentReference     string      `json:"paymentReference"`
	PaidOn               string      `json:"paidOn"`
	AmountPaid           json.Number `json:"amountPaid"`
	SettlementAmount     json.Number `json:"settlementAmount"`
	Fee                  json.Number `json:"fee"`
	PaymentStatus        string      `json:"paymentStatus"`
}

type webhookDisbursementData struct {
	Reference              string      `json:"reference"`
	TransactionReference   string      `json:"transactionReference"`
	Status                 string      `json:"status"`
	Amount                 json.Number `json:"amount"`
	Fee                    json.Number `json:"fee"`
	TransactionDescription string      `json:"transactionDescription"`
	CompletedOn            string      `json:"completedOn"`
}

// ParseServiceWebhookEvent parses a Monnify webhook payload into a vendor-neutral ParsedWebhookEvent.
func ParseServiceWebhookEvent(rawBody []byte) (service.ParsedWebhookEvent, error) {
	var env webhookEnvelope
	if err := decodeJSONUseNumber(rawBody, &env); err != nil {
		return service.ParsedWebhookEvent{}, fmt.Errorf("invalid monnify webhook json: %w", err)
	}
	eventType := strings.ToUpper(strings.TrimSpace(env.EventType))
	if eventType == "" {
		return service.ParsedWebhookEvent{}, fmt.Errorf("missing eventType")
	}

	switch eventType {
	case "SUCCESSFUL_TRANSACTION":
		var data webhookTransactionData
		if err := decodeJSONUseNumber(env.EventData, &data); err != nil {
			return service.ParsedWebhookEvent{}, fmt.Errorf("invalid SUCCESSFUL_TRANSACTION eventData: %w", err)
		}
		amtKobo, err := ParseNairaNumberToKobo(data.AmountPaid)
		if err != nil {
			return service.ParsedWebhookEvent{}, fmt.Errorf("invalid amountPaid: %w", err)
		}
		feeKobo, _ := ParseNairaNumberToKobo(data.Fee)
		if feeKobo == 0 && strings.TrimSpace(data.SettlementAmount.String()) != "" {
			if settleKobo, sErr := ParseNairaNumberToKobo(data.SettlementAmount); sErr == nil && amtKobo > settleKobo {
				feeKobo = amtKobo - settleKobo
			}
		}
		txRef := strings.TrimSpace(data.TransactionReference)
		if txRef == "" {
			txRef = strings.TrimSpace(data.PaymentReference)
		}
		return service.ParsedWebhookEvent{
			EventID:           "monnify:" + eventType + ":" + txRef,
			EventType:         "virtual_account.credited",
			AccountRef:        strings.TrimSpace(data.Product.Reference),
			ProviderReference: txRef,
			Status:            normalizeCreditStatus(data.PaymentStatus),
			AmountKobo:        amtKobo,
			FeeKobo:           feeKobo,
			PaidAt:            parseMonnifyTime(data.PaidOn),
			RawPayload:        rawBody,
		}, nil

	case "SUCCESSFUL_DISBURSEMENT", "FAILED_DISBURSEMENT", "REVERSED_DISBURSEMENT":
		var data webhookDisbursementData
		if err := decodeJSONUseNumber(env.EventData, &data); err != nil {
			return service.ParsedWebhookEvent{}, fmt.Errorf("invalid %s eventData: %w", eventType, err)
		}
		feeKobo, _ := ParseNairaNumberToKobo(data.Fee)
		normEvent := "transfer.succeeded"
		normStatus := "success"
		if eventType == "FAILED_DISBURSEMENT" {
			normEvent = "transfer.failed"
			normStatus = "failed"
		} else if eventType == "REVERSED_DISBURSEMENT" {
			normEvent = "transfer.reversed"
			normStatus = "reversed"
		}
		idKey := strings.TrimSpace(data.TransactionReference)
		if idKey == "" {
			idKey = strings.TrimSpace(data.Reference)
		}
		return service.ParsedWebhookEvent{
			EventID:           "monnify:" + eventType + ":" + idKey,
			EventType:         normEvent,
			TransferReference: strings.TrimSpace(data.Reference),
			ProviderReference: strings.TrimSpace(data.TransactionReference),
			Status:            normStatus,
			FeeKobo:           feeKobo,
			FailureReason:     strings.TrimSpace(data.TransactionDescription),
			RawPayload:        rawBody,
		}, nil

	default:
		return service.ParsedWebhookEvent{
			EventID:    "monnify:" + eventType + ":" + fmt.Sprintf("%x", sha512.Sum512(rawBody))[:16],
			EventType:  "unknown",
			RawPayload: rawBody,
		}, nil
	}
}
