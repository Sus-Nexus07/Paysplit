package dojah

import (
	"context"
	"fmt"
	"strings"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

// Adapter implements both provider.VerificationProvider (for CountryRegionRouter NG)
// and service.KYCVerifierPort (for APIService without importing dojah in service).
type Adapter struct {
	Client *Client
}

func NewAdapter(client *Client) *Adapter {
	return &Adapter{Client: client}
}

func (a *Adapter) StartKYC(ctx context.Context, req provider.StartKYCRequest) (provider.VerificationResult, error) {
	res, err := a.VerifyIdentity(ctx, service.KYCVerifyInput{
		UserID:      req.UserID,
		CountryCode: req.CountryCode,
		IDType:      req.Method,
		IDNumber:    req.IDNumber,
		SelfieB64:   req.ImageBase64,
	})
	if err != nil {
		return provider.VerificationResult{}, err
	}
	var st provider.VerificationStatus
	switch res.Status {
	case domain.KYCApproved:
		st = provider.VerificationApproved
	case domain.KYCRejected:
		st = provider.VerificationRejected
	default:
		st = provider.VerificationPending
	}
	return provider.VerificationResult{
		ProviderReference: res.ProviderReference,
		Status:            st,
		MaskedID:          res.MaskedID,
		FailureReason:     res.FailureReason,
		RawMetadata: map[string]any{
			"liveness_passed":   res.LivenessPassed,
			"selfie_match":      res.SelfieMatch,
			"selfie_confidence": res.SelfieConfidence,
		},
	}, nil
}

func (a *Adapter) GetStatus(_ context.Context, providerReference string) (provider.VerificationResult, error) {
	return provider.VerificationResult{
		ProviderReference: providerReference,
		Status:            provider.VerificationPending,
	}, nil
}

func (a *Adapter) HandleWebhook(_ map[string]string, _ []byte) (provider.WebhookEvent, error) {
	return provider.WebhookEvent{}, fmt.Errorf("dojah webhooks are not configured")
}

func (a *Adapter) VerifyIdentity(ctx context.Context, in service.KYCVerifyInput) (service.KYCVerifyResult, error) {
	masked := maskLast4(in.IDNumber)
	out := service.KYCVerifyResult{
		Provider: "dojah",
		MaskedID: masked,
	}

	// Step 1: Liveness check (POST /api/v1/ml/liveness)
	liveRes, err := a.Client.CheckLiveness(ctx, in.SelfieB64)
	if err != nil {
		return out, mapToDomainError(err)
	}
	if !liveRes.Entity.Face.FaceDetected || liveRes.Entity.Face.MultifaceDetected || !liveRes.Entity.Liveness.LivenessCheck {
		out.Status = domain.KYCRejected
		out.LivenessPassed = false
		if liveRes.Entity.Face.MultifaceDetected {
			out.FailureReason = "Multiple faces detected in selfie. Please take a clear photo of only your face."
		} else {
			out.FailureReason = "Liveness check failed. Ensure good lighting and look directly into the camera."
		}
		return out, nil
	}
	out.LivenessPassed = true

	// Step 2: Verify BVN or NIN with selfie
	var idRes VerifyIdentityResponse
	switch strings.ToUpper(strings.TrimSpace(in.IDType)) {
	case "BVN":
		idRes, err = a.Client.VerifyBVNWithSelfie(ctx, in.IDNumber, in.SelfieB64)
	case "NIN":
		idRes, err = a.Client.VerifyNINWithSelfie(ctx, in.IDNumber, in.SelfieB64)
	default:
		return out, fmt.Errorf("%w: id_type must be BVN or NIN", domain.ErrIdentityRequired)
	}
	if err != nil {
		return out, mapToDomainError(err)
	}

	out.ReturnedFullName = idRes.FullName()
	out.SelfieMatch = idRes.Entity.SelfieVerification.Match
	out.SelfieConfidence = idRes.Entity.SelfieVerification.ConfidenceValue
	out.ProviderReference = fmt.Sprintf("dojah:%s:%s", strings.ToLower(in.IDType), masked)

	if !out.SelfieMatch {
		out.Status = domain.KYCRejected
		out.FailureReason = "Selfie did not match the photo on your government ID."
		return out, nil
	}

	out.Status = domain.KYCApproved
	return out, nil
}

func maskLast4(id string) string {
	s := strings.TrimSpace(id)
	if len(s) <= 4 {
		return strings.Repeat("*", len(s))
	}
	return strings.Repeat("*", len(s)-4) + s[len(s)-4:]
}
