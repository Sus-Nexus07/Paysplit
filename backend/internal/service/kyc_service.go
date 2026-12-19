package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

const (
	maxKYCAttempts     = 5
	maxSelfieBase64Len = 3_000_000 // ~2.2 MB decoded JPEG
)

type SalaryAccountProvisioner interface {
	ProvisionSalaryAccount(ctx context.Context, userID, idType, idNumber string) (domain.CollectionAccount, error)
}

type StartKYCInput struct {
	UserID    string
	IDType    string // "BVN" or "NIN"
	IDNumber  string // 11 digits, in-memory only
	SelfieB64 string // base64 JPEG, in-memory only
	Provision bool
}

type StartKYCOutput struct {
	VerificationID           string                    `json:"verification_id"`
	Status                   domain.KYCStatus          `json:"status"`
	DisplayStatus            string                    `json:"display_status"`
	MaskedID                 string                    `json:"masked_id"`
	LivenessPassed           bool                      `json:"liveness_passed"`
	SelfieMatch              bool                      `json:"selfie_match"`
	FailureReason            string                    `json:"failure_reason,omitempty"`
	SalaryAccountProvisioned bool                      `json:"salary_account_provisioned"`
	SalaryAccount            *domain.CollectionAccount `json:"salary_account,omitempty"`
	ProvisionError           string                    `json:"provision_error,omitempty"`
}

func (s *APIService) StartKYC(ctx context.Context, in StartKYCInput, provisioner SalaryAccountProvisioner) (StartKYCOutput, error) {
	if s.kycVerifier == nil {
		return StartKYCOutput{}, domain.ErrProviderNotConfigured
	}
	idType := strings.ToUpper(strings.TrimSpace(in.IDType))
	if idType != "BVN" && idType != "NIN" {
		return StartKYCOutput{}, fmt.Errorf("%w: id_type must be BVN or NIN", domain.ErrIdentityRequired)
	}
	idNumber := strings.TrimSpace(in.IDNumber)
	if !isElevenDigits(idNumber) {
		return StartKYCOutput{}, fmt.Errorf("%w: id_number must be 11 digits", domain.ErrIdentityRequired)
	}
	selfie := strings.TrimSpace(in.SelfieB64)
	if selfie == "" || len(selfie) > maxSelfieBase64Len {
		return StartKYCOutput{}, fmt.Errorf("%w: selfie JPEG is required and must be under 2MB", domain.ErrIdentityRequired)
	}
	if !isValidBase64Image(selfie) {
		return StartKYCOutput{}, fmt.Errorf("%w: selfie must be valid base64 image data", domain.ErrIdentityRequired)
	}

	maskedID := maskLast4Digits(idNumber)
	now := time.Now().UTC()

	var profile domain.Profile
	var kycRec domain.KYCVerification
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		var pErr error
		profile, pErr = tx.GetProfile(ctx, in.UserID)
		if pErr != nil {
			return pErr
		}
		if profile.KYCStatus.IsApproved() {
			return fmt.Errorf("%w: KYC is already approved", domain.ErrConflict)
		}
		attempts, cErr := tx.CountKYCVerifications(ctx, in.UserID)
		if cErr != nil {
			return cErr
		}
		if attempts >= maxKYCAttempts {
			return fmt.Errorf("%w: maximum KYC verification attempts reached", domain.ErrRateLimitExceeded)
		}
		created, kErr := tx.CreateKYCVerification(ctx, domain.KYCVerification{
			UserID:           in.UserID,
			Provider:         "dojah",
			VerificationType: strings.ToLower(idType),
			Status:           domain.KYCPending,
			MaskedIDNumber:   maskedID,
			Metadata:         map[string]any{},
			CreatedAt:        now,
		})
		if kErr != nil {
			return kErr
		}
		kycRec = created
		if uErr := tx.UpdateProfileKYCStatus(ctx, in.UserID, domain.KYCPending); uErr != nil {
			return uErr
		}
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       in.UserID,
			ActorType:    "user",
			Action:       "kyc_started",
			ResourceType: "kyc_verification",
			ResourceID:   kycRec.ID,
			Metadata: map[string]any{
				"verification_type": strings.ToLower(idType),
				"masked_id":         maskedID,
			},
			CreatedAt: now,
		})
	})
	if err != nil {
		return StartKYCOutput{}, err
	}

	// Call external verification provider outside any DB transaction.
	vRes, vErr := s.kycVerifier.VerifyIdentity(ctx, KYCVerifyInput{
		UserID:      in.UserID,
		CountryCode: profile.Country,
		IDType:      idType,
		IDNumber:    idNumber,
		SelfieB64:   selfie,
	})

	if vErr != nil {
		if errors.Is(vErr, domain.ErrAmbiguousOutcome) || errors.Is(vErr, domain.ErrTemporaryFailure) {
			// Timeout / 5xx / 429: keep pending, never approve!
			_ = s.store.WithTx(ctx, func(tx repository.TxStore) error {
				_ = tx.CreateNotification(ctx, domain.Notification{
					UserID:  in.UserID,
					Type:    "kyc_pending",
					Title:   "Verification in progress",
					Message: "Your identity verification is still processing. Please check back shortly.",
					Channel: "in_app",
				})
				return tx.CreateAuditLog(ctx, domain.AuditLog{
					UserID:       in.UserID,
					ActorType:    "system",
					Action:       "kyc_pending_timeout",
					ResourceType: "kyc_verification",
					ResourceID:   kycRec.ID,
					Metadata:     map[string]any{"status": "pending", "masked_id": maskedID},
				})
			})
			return StartKYCOutput{
				VerificationID: kycRec.ID,
				Status:         domain.KYCPending,
				DisplayStatus:  domain.KYCPending.DisplayStatus(),
				MaskedID:       maskedID,
				FailureReason:  "Verification provider timed out; status remains pending.",
			}, nil
		}

		// Definite provider rejection / bad input
		_ = s.store.WithTx(ctx, func(tx repository.TxStore) error {
			kycRec.Status = domain.KYCRejected
			kycRec.FailureReason = "Identity verification could not be completed. Please check your details and try again."
			_ = tx.UpdateKYCVerification(ctx, kycRec)
			_ = tx.UpdateProfileKYCStatus(ctx, in.UserID, domain.KYCRejected)
			_ = tx.CreateNotification(ctx, domain.Notification{
				UserID:  in.UserID,
				Type:    "kyc_rejected",
				Title:   "Verification requires action",
				Message: kycRec.FailureReason,
				Channel: "in_app",
			})
			return tx.CreateAuditLog(ctx, domain.AuditLog{
				UserID:       in.UserID,
				ActorType:    "system",
				Action:       "kyc_rejected",
				ResourceType: "kyc_verification",
				ResourceID:   kycRec.ID,
				Metadata:     map[string]any{"status": "rejected", "masked_id": maskedID},
			})
		})
		return StartKYCOutput{
			VerificationID: kycRec.ID,
			Status:         domain.KYCRejected,
			DisplayStatus:  domain.KYCRejected.DisplayStatus(),
			MaskedID:       maskedID,
			FailureReason:  "Identity verification could not be completed. Please check your details and try again.",
		}, nil
	}

	finalStatus := vRes.Status
	failureReason := vRes.FailureReason
	nameMatched := true
	if finalStatus == domain.KYCApproved {
		nameMatched = NamesLooselyMatch(profile.FullName, vRes.ReturnedFullName)
		if !nameMatched {
			finalStatus = domain.KYCRejected
			failureReason = "Name on your government ID does not match your PaySplit profile name."
		}
	}

	var verifiedAt *time.Time
	if finalStatus == domain.KYCApproved {
		t := time.Now().UTC()
		verifiedAt = &t
	}

	if err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		kycRec.Status = finalStatus
		kycRec.ProviderReference = vRes.ProviderReference
		kycRec.FailureReason = failureReason
		kycRec.VerifiedAt = verifiedAt
		kycRec.Metadata = map[string]any{
			"liveness_passed":   vRes.LivenessPassed,
			"selfie_match":      vRes.SelfieMatch,
			"selfie_confidence": vRes.SelfieConfidence,
			"name_matched":      nameMatched,
		}
		if err := tx.UpdateKYCVerification(ctx, kycRec); err != nil {
			return err
		}
		if err := tx.UpdateProfileKYCStatus(ctx, in.UserID, finalStatus); err != nil {
			return err
		}
		notifTitle := "Identity approved"
		notifMsg := "Your identity verification is approved. You can now provision your salary account and activate split rules."
		if finalStatus != domain.KYCApproved {
			notifTitle = "Identity verification requires action"
			notifMsg = failureReason
		}
		_ = tx.CreateNotification(ctx, domain.Notification{
			UserID:  in.UserID,
			Type:    "kyc_" + string(finalStatus),
			Title:   notifTitle,
			Message: notifMsg,
			Channel: "in_app",
		})
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       in.UserID,
			ActorType:    "system",
			Action:       "kyc_" + string(finalStatus),
			ResourceType: "kyc_verification",
			ResourceID:   kycRec.ID,
			Metadata: map[string]any{
				"status":          string(finalStatus),
				"masked_id":       maskedID,
				"liveness_passed": vRes.LivenessPassed,
				"selfie_match":    vRes.SelfieMatch,
				"name_matched":    nameMatched,
			},
		})
	}); err != nil {
		return StartKYCOutput{}, err
	}

	out := StartKYCOutput{
		VerificationID: kycRec.ID,
		Status:         finalStatus,
		DisplayStatus:  finalStatus.DisplayStatus(),
		MaskedID:       maskedID,
		LivenessPassed: vRes.LivenessPassed,
		SelfieMatch:    vRes.SelfieMatch,
		FailureReason:  failureReason,
	}

	if in.Provision && finalStatus == domain.KYCApproved && provisioner != nil {
		sa, pErr := provisioner.ProvisionSalaryAccount(ctx, in.UserID, strings.ToLower(idType), idNumber)
		if pErr != nil {
			out.SalaryAccountProvisioned = false
			out.ProvisionError = "Identity approved, but salary account provisioning failed. Please retry provisioning with your BVN or NIN."
		} else {
			out.SalaryAccountProvisioned = true
			out.SalaryAccount = &sa
		}
	}

	return out, nil
}

// NamesLooselyMatch compares a profile full name against the ID provider's returned full name:
// case-insensitive token overlap on alphanumeric tokens (>=2 chars).
// Requires at least 2 overlapping tokens (or 1 if either side has only 1 token).
func NamesLooselyMatch(profileName, providerName string) bool {
	pTokens := tokenizeName(profileName)
	rTokens := tokenizeName(providerName)
	if len(pTokens) == 0 {
		return true
	}
	if len(rTokens) == 0 {
		return false
	}
	rSet := make(map[string]struct{}, len(rTokens))
	for _, t := range rTokens {
		rSet[t] = struct{}{}
	}
	overlap := 0
	for _, t := range pTokens {
		if _, ok := rSet[t]; ok {
			overlap++
		}
	}
	needed := 2
	if len(pTokens) == 1 || len(rTokens) == 1 {
		needed = 1
	}
	return overlap >= needed
}

func tokenizeName(raw string) []string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, raw)
	fields := strings.Fields(cleaned)
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if len(f) < 2 {
			continue
		}
		if _, ok := seen[f]; !ok {
			seen[f] = struct{}{}
			out = append(out, f)
		}
	}
	return out
}

func isValidBase64Image(raw string) bool {
	s := raw
	if idx := strings.Index(s, ";base64,"); idx != -1 {
		s = s[idx+len(";base64,"):]
	}
	s = strings.TrimSpace(s)
	if decoded, err := base64.StdEncoding.DecodeString(s); err == nil && len(decoded) > 0 {
		return true
	}
	decoded, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
	return err == nil && len(decoded) > 0
}

func maskLast4Digits(id string) string {
	if len(id) <= 4 {
		return strings.Repeat("*", len(id))
	}
	return strings.Repeat("*", len(id)-4) + id[len(id)-4:]
}
