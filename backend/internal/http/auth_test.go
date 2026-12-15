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
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func signTestHS256JWT(t *testing.T, secret string, claims supabaseClaims) string {
	t.Helper()
	headerJSON := `{"alg":"HS256","typ":"JWT"}`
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

func TestRequireAuth(t *testing.T) {
	const testSecret = "test-only-jwt-secret"

	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ec key: %v", err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	jwks := []JWK{
		{
			Kty: "EC",
			Kid: "ec-kid-1",
			Crv: "P-256",
			X:   base64.RawURLEncoding.EncodeToString(ecKey.PublicKey.X.Bytes()),
			Y:   base64.RawURLEncoding.EncodeToString(ecKey.PublicKey.Y.Bytes()),
		},
		{
			Kty: "RSA",
			Kid: "rsa-kid-1",
			N:   base64.RawURLEncoding.EncodeToString(rsaKey.PublicKey.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(rsaKey.PublicKey.E)).Bytes()),
		},
	}

	authCfg := AuthConfig{
		JWTSecret: testSecret,
		JWKSFetcher: func(ctx context.Context) ([]JWK, error) {
			return jwks, nil
		},
	}

	protected := RequireAuth(authCfg, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok {
			t.Fatal("expected user in context")
		}
		WriteJSON(w, http.StatusOK, map[string]string{"user_id": user.UserID, "email": user.Email})
	}))

	t.Run("valid HS256 token succeeds", func(t *testing.T) {
		tok := signTestHS256JWT(t, testSecret, supabaseClaims{
			Sub:   "user-123",
			Email: "ada@example.com",
			Role:  "authenticated",
			Exp:   time.Now().Add(10 * time.Minute).Unix(),
		})
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("valid ES256 token succeeds", func(t *testing.T) {
		tok := signTestES256JWT(t, ecKey, "ec-kid-1", supabaseClaims{
			Sub:   "user-ec-1",
			Email: "ec@example.com",
			Role:  "authenticated",
			Exp:   time.Now().Add(10 * time.Minute).Unix(),
		})
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("valid RS256 token succeeds", func(t *testing.T) {
		tok := signTestRS256JWT(t, rsaKey, "rsa-kid-1", supabaseClaims{
			Sub:   "user-rsa-1",
			Email: "rsa@example.com",
			Role:  "authenticated",
			Exp:   time.Now().Add(10 * time.Minute).Unix(),
		})
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing header returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("expired token returns 401", func(t *testing.T) {
		tok := signTestHS256JWT(t, testSecret, supabaseClaims{
			Sub: "user-123",
			Exp: time.Now().Add(-1 * time.Minute).Unix(),
		})
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("tampered HS256 signature returns 401", func(t *testing.T) {
		tok := signTestHS256JWT(t, "wrong-secret", supabaseClaims{
			Sub: "user-123",
			Exp: time.Now().Add(10 * time.Minute).Unix(),
		})
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})
}
