package httpapi

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newTestES256Fixture(t *testing.T) (AuthConfig, func(sub, email, role string) string, *ecdsa.PrivateKey) {
	t.Helper()
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ec key: %v", err)
	}
	const kid = "ec-kid-1"
	const supaURL = "https://test.supabase.co"
	jwks := []JWK{{
		Kty: "EC",
		Kid: kid,
		Alg: "ES256",
		Crv: "P-256",
		X:   base64.RawURLEncoding.EncodeToString(ecKey.PublicKey.X.Bytes()),
		Y:   base64.RawURLEncoding.EncodeToString(ecKey.PublicKey.Y.Bytes()),
	}}
	authCfg := AuthConfig{
		SupabaseURL: supaURL,
		JWKSFetcher: func(_ context.Context) ([]JWK, error) {
			return jwks, nil
		},
	}
	signer := func(sub, email, role string) string {
		return signTestES256JWT(t, ecKey, kid, supabaseClaims{
			Sub:   sub,
			Email: email,
			Role:  role,
			Iss:   supaURL + "/auth/v1",
			Aud:   audienceClaim{"authenticated"},
			Exp:   time.Now().Add(time.Hour).Unix(),
			Nbf:   time.Now().Add(-time.Minute).Unix(),
		})
	}
	return authCfg, signer, ecKey
}

func signTestHS256JWT(t *testing.T, secret string, claims supabaseClaims) string {
	t.Helper()
	headerJSON := `{"alg":"HS256","typ":"JWT","kid":"hs-kid-1"}`
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	h := base64.RawURLEncoding.EncodeToString([]byte(headerJSON))
	p := base64.RawURLEncoding.EncodeToString(payloadJSON)
	signingInput := h + "." + p
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig
}

func signTestES256JWT(t *testing.T, priv *ecdsa.PrivateKey, kid string, claims supabaseClaims) string {
	t.Helper()
	headerJSON, _ := json.Marshal(jwtHeader{Alg: "ES256", Typ: "JWT", Kid: kid})
	payloadJSON, _ := json.Marshal(claims)
	h := base64.RawURLEncoding.EncodeToString(headerJSON)
	p := base64.RawURLEncoding.EncodeToString(payloadJSON)
	signingInput := h + "." + p
	sum := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, priv, sum[:])
	if err != nil {
		t.Fatalf("ecdsa sign: %v", err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func signTestRS256JWT(t *testing.T, priv *rsa.PrivateKey, kid string, claims supabaseClaims) string {
	t.Helper()
	headerJSON, _ := json.Marshal(jwtHeader{Alg: "RS256", Typ: "JWT", Kid: kid})
	payloadJSON, _ := json.Marshal(claims)
	h := base64.RawURLEncoding.EncodeToString(headerJSON)
	p := base64.RawURLEncoding.EncodeToString(payloadJSON)
	signingInput := h + "." + p
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatalf("rsa sign: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestRequireAuth_ES256OnlyAndAllRejections(t *testing.T) {
	authCfg, signValid, ecKey := newTestES256Fixture(t)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	var fetchCalls atomic.Int32
	baseFetcher := authCfg.JWKSFetcher
	authCfg.JWKSFetcher = func(ctx context.Context) ([]JWK, error) {
		fetchCalls.Add(1)
		return baseFetcher(ctx)
	}

	protected := RequireAuth(authCfg, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok {
			t.Fatal("expected user in context")
		}
		WriteJSON(w, http.StatusOK, map[string]string{"user_id": user.UserID, "email": user.Email})
	}))

	validSub := "11111111-1111-4111-8111-111111111111"
	validIss := "https://test.supabase.co/auth/v1"

	t.Run("valid ES256 token succeeds", func(t *testing.T) {
		tok := signValid(validSub, "ec@example.com", "authenticated")
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	rejectCases := []struct {
		name  string
		token string
	}{
		{
			name:  "wrong alg (RS256)",
			token: signTestRS256JWT(t, rsaKey, "ec-kid-1", supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix()}),
		},
		{
			name: "alg none",
			token: func() string {
				h := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT","kid":"ec-kid-1"}`))
				p, _ := json.Marshal(supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix()})
				return h + "." + base64.RawURLEncoding.EncodeToString(p) + "."
			}(),
		},
		{
			name:  "HS256 signed with guessed secret",
			token: signTestHS256JWT(t, "guessed-secret", supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix()}),
		},
		{
			name:  "wrong issuer",
			token: signTestES256JWT(t, ecKey, "ec-kid-1", supabaseClaims{Sub: validSub, Iss: "https://evil.example.com/auth/v1", Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix()}),
		},
		{
			name:  "wrong audience",
			token: signTestES256JWT(t, ecKey, "ec-kid-1", supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"anon"}, Exp: time.Now().Add(time.Hour).Unix()}),
		},
		{
			name:  "expired beyond leeway",
			token: signTestES256JWT(t, ecKey, "ec-kid-1", supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(-2 * time.Minute).Unix()}),
		},
		{
			name:  "nbf in future beyond leeway",
			token: signTestES256JWT(t, ecKey, "ec-kid-1", supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix(), Nbf: time.Now().Add(2 * time.Minute).Unix()}),
		},
		{
			name:  "non-UUID sub",
			token: signTestES256JWT(t, ecKey, "ec-kid-1", supabaseClaims{Sub: "not-a-uuid", Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix()}),
		},
		{
			name:  "missing kid",
			token: signTestES256JWT(t, ecKey, "", supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix()}),
		},
		{
			name:  "unknown kid",
			token: signTestES256JWT(t, ecKey, "unknown-kid-999", supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix()}),
		},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			protected.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s: expected 401, got %d: %s", tc.name, rec.Code, rec.Body.String())
			}
		})
	}

	// Verify unknown kid does NOT hammer JWKS on repeated calls (rate limited).
	beforeCalls := fetchCalls.Load()
	for i := 0; i < 3; i++ {
		tok := signTestES256JWT(t, ecKey, "unknown-kid-repeat", supabaseClaims{Sub: validSub, Iss: validIss, Aud: audienceClaim{"authenticated"}, Exp: time.Now().Add(time.Hour).Unix()})
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	}
	if fetchCalls.Load() != beforeCalls {
		t.Fatalf("expected JWKS refresh to be rate-limited on repeated unknown kids (before=%d, after=%d)", beforeCalls, fetchCalls.Load())
	}

	// JWKS unavailable -> fails closed with 503.
	t.Run("JWKS unavailable fails closed", func(t *testing.T) {
		downCfg := AuthConfig{
			SupabaseURL: "https://test.supabase.co",
			JWKSFetcher: func(_ context.Context) ([]JWK, error) {
				return nil, errors.New("network unreachable")
			},
		}
		h := RequireAuth(downCfg, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			WriteJSON(w, http.StatusOK, map[string]string{"ok": "true"})
		}))
		tok := signValid(validSub, "ec@example.com", "authenticated")
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when JWKS unavailable, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
