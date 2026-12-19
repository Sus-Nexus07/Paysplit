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
	if s.kycVerifier == nil && !s.enableManualKYCReview {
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
	if s.kycVerifier != nil {
		if selfie == "" || len(selfie) > maxSelfieBase64Len {
			return StartKYCOutput{}, fmt.Errorf("%w: selfie JPEG is required and must be under 2MB", domain.ErrIdentityRequired)
		}
		if !isValidBase64Image(selfie) {
			return StartKYCOutput{}, fmt.Errorf("%w: selfie must be valid base64 image data", domain.ErrIdentityRequired)
		}
	}

	maskedID := maskLast4Digits(idNumber)
	now := time.Now().UTC()
	manualFallback := s.kycVerifier == nil && s.enableManualKYCReview
	initialStatus := domain.KYCPending
	providerName := "dojah"
	if manualFallback {
		initialStatus = domain.KYCInReview
		providerName = "manual_review"
	}

	var profile domain.Profile
	var priorStatus domain.KYCStatus
	var kycRec domain.KYCVerification
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		var pErr error
		profile, pErr = tx.GetProfile(ctx, in.UserID)
		if pErr != nil {
			return pErr
		}
		priorStatus = profile.KYCStatus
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
			Provider:         providerName,
			VerificationType: strings.ToLower(idType),
			Status:           initialStatus,
			MaskedIDNumber:   maskedID,
			Metadata:         map[string]any{"manual_review": manualFallback},
			CreatedAt:        now,
		})
		if kErr != nil {
			return kErr
		}
		kycRec = created
		if uErr := tx.UpdateProfileKYCStatus(ctx, in.UserID, initialStatus); uErr != nil {
			return uErr
		}
		if manualFallback {
			_ = tx.CreateNotification(ctx, domain.Notification{
				UserID:  in.UserID,
				Type:    "kyc_in_review",
				Title:   "KYC submitted for review",
				Message: "Your identity submission is pending manual review. You will be notified once reviewed.",
				Channel: "in_app",
			})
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
				"manual_review":     manualFallback,
			},
			CreatedAt: now,
		})
	})
	if err != nil {
		return StartKYCOutput{}, err
	}

	if manualFallback {
		DispatchEmail(ctx, s.store, s.emailSender, s.logger, in.UserID,
			"kyc:"+kycRec.ID+":in_review", "kyc_status",
			"PaySplit: KYC verification submitted for review",
			"Your identity verification is pending review",
			[]string{"ID Type: " + idType, "Masked ID: " + maskedID, "Status: Pending review"},
			true,
		)
		return StartKYCOutput{
			VerificationID: kycRec.ID,
			Status:         domain.KYCInReview,
			DisplayStatus:  domain.KYCInReview.DisplayStatus(),
			MaskedID:       maskedID,
		}, nil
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
		if errors.Is(vErr, domain.ErrProviderUnavailable) ||
			errors.Is(vErr, domain.ErrProviderNotConfigured) ||
			errors.Is(vErr, domain.ErrAmbiguousOutcome) ||
			errors.Is(vErr, domain.ErrTemporaryFailure) {
			if s.logger != nil {
				s.logger.Warn("kyc provider unavailable", "user_id", in.UserID, "error", vErr)
			}
			if s.enableManualKYCReview {
				_ = s.store.WithTx(ctx, func(tx repository.TxStore) error {
					kycRec.Provider = "manual_review"
					kycRec.Status = domain.KYCInReview
					kycRec.Metadata = map[string]any{"manual_review": true, "fallback_from_unavailable": true}
					_ = tx.UpdateKYCVerification(ctx, kycRec)
					_ = tx.UpdateProfileKYCStatus(ctx, in.UserID, domain.KYCInReview)
					_ = tx.CreateNotification(ctx, domain.Notification{
						UserID:  in.UserID,
						Type:    "kyc_in_review",
						Title:   "KYC submitted for review",
						Message: "Your identity submission is pending manual review. You will be notified once reviewed.",
						Channel: "in_app",
					})
					return tx.CreateAuditLog(ctx, domain.AuditLog{
						UserID:       in.UserID,
						ActorType:    "system",
						Action:       "kyc_manual_fallback",
						ResourceType: "kyc_verification",
						ResourceID:   kycRec.ID,
						Metadata:     map[string]any{"status": "in_review", "masked_id": maskedID},
					})
				})
				DispatchEmail(ctx, s.store, s.emailSender, s.logger, in.UserID,
					"kyc:"+kycRec.ID+":in_review", "kyc_status",
					"PaySplit: KYC verification submitted for review",
					"Your identity verification is pending review",
					[]string{"ID Type: " + idType, "Masked ID: " + maskedID, "Status: Pending review"},
					true,
				)
				return StartKYCOutput{
					VerificationID: kycRec.ID,
					Status:         domain.KYCInReview,
					DisplayStatus:  domain.KYCInReview.DisplayStatus(),
					MaskedID:       maskedID,
				}, nil
			}
			_ = s.store.WithTx(ctx, func(tx repository.TxStore) error {
				kycRec.Status = domain.KYCFailed
				kycRec.FailureReason = "Verification temporarily unavailable"
				kycRec.Metadata = map[string]any{"provider_unavailable": true}
				_ = tx.UpdateKYCVerification(ctx, kycRec)
				_ = tx.UpdateProfileKYCStatus(ctx, in.UserID, priorStatus)
				return tx.CreateAuditLog(ctx, domain.AuditLog{
					UserID:       in.UserID,
					ActorType:    "system",
					Action:       "kyc_provider_unavailable",
					ResourceType: "kyc_verification",
					ResourceID:   kycRec.ID,
					Metadata:     map[string]any{"masked_id": maskedID},
				})
			})
			return StartKYCOutput{}, domain.ErrProviderUnavailable
		}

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

	DispatchEmail(ctx, s.store, s.emailSender, s.logger, in.UserID,
		"kyc:"+kycRec.ID+":"+string(finalStatus), "kyc_status",
		"PaySplit: Identity verification "+finalStatus.DisplayStatus(),
		"Identity verification update: "+finalStatus.DisplayStatus(),
		[]string{"ID Type: " + idType, "Masked ID: " + maskedID, "Status: " + finalStatus.DisplayStatus()},
		true,
	)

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

func (s *APIService) AdminListPendingKYCReviews(ctx context.Context, adminID string, limit, offset int) ([]domain.KYCVerification, int, error) {
	var list []domain.KYCVerification
	var total int
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		rows, cnt, err := tx.ListPendingKYCVerifications(ctx, limit, offset)
		if err != nil {
			return err
		}
		list = rows
		total = cnt
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       adminID,
			ActorType:    "user",
			Action:       "admin_list_pending_kyc",
			ResourceType: "kyc_verification",
			Metadata:     map[string]any{"result_count": len(rows)},
		})
	})
	return list, total, err
}

func (s *APIService) AdminReviewKYC(ctx context.Context, adminID, verificationID string, approve bool, reason string) (domain.KYCVerification, error) {
	var updated domain.KYCVerification
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		v, err := tx.GetKYCVerificationByID(ctx, verificationID)
		if err != nil {
			return err
		}
		if v.Status != domain.KYCInReview && v.Status != domain.KYCPending {
			return fmt.Errorf("%w: verification is already %s", domain.ErrConflict, v.Status)
		}
		now := time.Now().UTC()
		if approve {
			v.Status = domain.KYCApproved
			v.FailureReason = ""
			v.VerifiedAt = &now
		} else {
			if strings.TrimSpace(reason) == "" {
				reason = "Rejected by compliance review"
			}
			v.Status = domain.KYCRejected
			v.FailureReason = strings.TrimSpace(reason)
		}
		if err := tx.UpdateKYCVerification(ctx, v); err != nil {
			return err
		}
		if err := tx.UpdateProfileKYCStatus(ctx, v.UserID, v.Status); err != nil {
			return err
		}
		notifTitle := "Identity approved"
		notifMsg := "Your identity verification has been approved."
		if !approve {
			notifTitle = "Identity verification requires action"
			notifMsg = v.FailureReason
		}
		_ = tx.CreateNotification(ctx, domain.Notification{
			UserID:  v.UserID,
			Type:    "kyc_" + string(v.Status),
			Title:   notifTitle,
			Message: notifMsg,
			Channel: "in_app",
		})
		if err := tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       adminID,
			ActorType:    "user",
			Action:       "admin_kyc_" + string(v.Status),
			ResourceType: "kyc_verification",
			ResourceID:   v.ID,
			Metadata: map[string]any{
				"target_user_id": v.UserID,
				"reason":         v.FailureReason,
			},
		}); err != nil {
			return err
		}
		updated = v
		return nil
	})
	if err == nil {
		DispatchEmail(ctx, s.store, s.emailSender, s.logger, updated.UserID,
			"kyc:"+updated.ID+":"+string(updated.Status), "kyc_status",
			"PaySplit: Identity verification "+updated.Status.DisplayStatus(),
			"Identity verification update: "+updated.Status.DisplayStatus(),
			[]string{"Masked ID: " + updated.MaskedIDNumber, "Status: " + updated.Status.DisplayStatus()},
			true,
		)
	}
	return updated, err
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

func (s *APIService) GetLatestKYCVerification(ctx context.Context, userID string) (*domain.KYCVerification, error) {
	var latest *domain.KYCVerification
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		v, err := tx.GetLatestKYCVerification(ctx, userID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		latest = &v
		return nil
	})
	return latest, err
}

func maskLast4Digits(id string) string {
	if len(id) <= 4 {
		return strings.Repeat("*", len(id))
	}
	return strings.Repeat("*", len(id)-4) + id[len(id)-4:]
}
