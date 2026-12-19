package dojah

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

const (
	defaultTimeout       = 15 * time.Second
	defaultSelfieThresh  = 90
	maxResponseBodyBytes = 2 << 20
)

type Config struct {
	BaseURL    string
	AppID      string
	PrivateKey string
	Threshold  int
	HTTPClient *http.Client
}

type Client struct {
	baseURL    string
	appID      string
	privateKey string
	threshold  int
	httpClient *http.Client
}

func NewClient(cfg Config) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("dojah base URL is required")
	}
	if strings.TrimSpace(cfg.AppID) == "" {
		return nil, fmt.Errorf("dojah app id is required")
	}
	if strings.TrimSpace(cfg.PrivateKey) == "" {
		return nil, fmt.Errorf("dojah private key is required")
	}
	thresh := cfg.Threshold
	if thresh == 0 {
		thresh = defaultSelfieThresh
	}
	if thresh < 50 || thresh > 100 {
		return nil, fmt.Errorf("dojah threshold must be between 50 and 100")
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultTimeout}
	}
	return &Client{
		baseURL:    base,
		appID:      strings.TrimSpace(cfg.AppID),
		privateKey: strings.TrimSpace(cfg.PrivateKey),
		threshold:  thresh,
		httpClient: hc,
	}, nil
}

type APIError struct {
	HTTPStatus int
	Message    string
	Ambiguous  bool
	Temporary  bool
	Cause      error
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("dojah error (status=%d): %s", e.HTTPStatus, e.Message)
	}
	if e.Cause != nil {
		return fmt.Sprintf("dojah request failed (status=%d): %v", e.HTTPStatus, e.Cause)
	}
	return fmt.Sprintf("dojah error (status=%d)", e.HTTPStatus)
}

func (e *APIError) Unwrap() error { return e.Cause }

func (c *Client) postJSON(ctx context.Context, path string, payload any, out any) error {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal dojah request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("build dojah request: %w", err)
	}
	// Dojah requires raw secret key in Authorization (NO "Bearer " prefix) plus AppId.
	req.Header.Set("Authorization", c.privateKey)
	req.Header.Set("AppId", c.appID)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		var netErr net.Error
		isTimeout := errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
		return &APIError{Cause: err, Ambiguous: true, Temporary: isTimeout}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return &APIError{HTTPStatus: resp.StatusCode, Cause: err, Ambiguous: true}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &errBody)
		msg := errBody.Error
		if msg == "" {
			msg = errBody.Message
		}
		return &APIError{
			HTTPStatus: resp.StatusCode,
			Message:    msg,
			Ambiguous:  resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests,
			Temporary:  resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500,
		}
	}

	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return &APIError{HTTPStatus: resp.StatusCode, Cause: err, Ambiguous: true}
		}
	}
	return nil
}

// StripDataURLPrefix removes "data:image/...;base64," if present, as Dojah expects raw base64.
func StripDataURLPrefix(b64 string) string {
	s := strings.TrimSpace(b64)
	if idx := strings.Index(s, ";base64,"); idx != -1 {
		return strings.TrimSpace(s[idx+len(";base64,"):])
	}
	return s
}

type LivenessResponse struct {
	Entity struct {
		Face struct {
			FaceDetected      bool   `json:"face_detected"`
			MultifaceDetected bool   `json:"multiface_detected"`
			Message           string `json:"message"`
		} `json:"face"`
		Liveness struct {
			LivenessCheck       bool    `json:"liveness_check"`
			LivenessProbability float64 `json:"liveness_probability"`
		} `json:"liveness"`
	} `json:"entity"`
}

func (c *Client) CheckLiveness(ctx context.Context, imageBase64 string) (LivenessResponse, error) {
	var out LivenessResponse
	err := c.postJSON(ctx, "/api/v1/ml/liveness", map[string]any{
		"image": StripDataURLPrefix(imageBase64),
	}, &out)
	return out, err
}

type SelfieVerification struct {
	ConfidenceValue float64 `json:"confidence_value"`
	Match           bool    `json:"match"`
}

type VerifyIdentityResponse struct {
	Entity struct {
		BVN                string             `json:"bvn"`
		NIN                string             `json:"nin"`
		FirstName          string             `json:"first_name"`
		FirstNameAlt       string             `json:"firstname"`
		MiddleName         string             `json:"middle_name"`
		LastName           string             `json:"last_name"`
		Surname            string             `json:"surname"`
		SelfieVerification SelfieVerification `json:"selfie_verification"`
	} `json:"entity"`
}

func (r VerifyIdentityResponse) FullName() string {
	first := strings.TrimSpace(r.Entity.FirstName)
	if first == "" {
		first = strings.TrimSpace(r.Entity.FirstNameAlt)
	}
	last := strings.TrimSpace(r.Entity.LastName)
	if last == "" {
		last = strings.TrimSpace(r.Entity.Surname)
	}
	parts := make([]string, 0, 3)
	if first != "" {
		parts = append(parts, first)
	}
	if mid := strings.TrimSpace(r.Entity.MiddleName); mid != "" {
		parts = append(parts, mid)
	}
	if last != "" {
		parts = append(parts, last)
	}
	return strings.Join(parts, " ")
}

func (c *Client) VerifyBVNWithSelfie(ctx context.Context, bvn, selfieBase64 string) (VerifyIdentityResponse, error) {
	var out VerifyIdentityResponse
	err := c.postJSON(ctx, "/api/v1/kyc/bvn/verify", map[string]any{
		"bvn":          strings.TrimSpace(bvn),
		"selfie_image": StripDataURLPrefix(selfieBase64),
		"threshold":    c.threshold,
	}, &out)
	return out, err
}

func (c *Client) VerifyNINWithSelfie(ctx context.Context, nin, selfieBase64 string) (VerifyIdentityResponse, error) {
	var out VerifyIdentityResponse
	err := c.postJSON(ctx, "/api/v1/kyc/nin/verify", map[string]any{
		"nin":          strings.TrimSpace(nin),
		"selfie_image": StripDataURLPrefix(selfieBase64),
		"threshold":    c.threshold,
	}, &out)
	return out, err
}

func mapToDomainError(err error) error {
	if err == nil {
		return nil
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	if apiErr.Ambiguous {
		return fmt.Errorf("%w: %v", domain.ErrAmbiguousOutcome, apiErr)
	}
	if apiErr.Temporary {
		return fmt.Errorf("%w: %v", domain.ErrTemporaryFailure, apiErr)
	}
	switch apiErr.HTTPStatus {
	case http.StatusBadRequest:
		return fmt.Errorf("%w: invalid identity or selfie payload", domain.ErrIdentityRequired)
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusPaymentRequired:
		return fmt.Errorf("%w: verification provider rejected credentials or balance", domain.ErrProviderUnavailable)
	default:
		return fmt.Errorf("%w: %v", domain.ErrGatewayRefused, apiErr)
	}
}
