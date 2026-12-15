package httpapi

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

type contextKey string

const userContextKey contextKey = "authenticated_user"

// AuthenticatedUser represents the verified Supabase Auth user extracted from the JWT.
type AuthenticatedUser struct {
	UserID string
	Email  string
	Role   string
}

type supabaseClaims struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Role  string `json:"role"`
	Exp   int64  `json:"exp"`
	Iss   string `json:"iss"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid"`
}

// JWK represents a minimal JSON Web Key for ES256 (EC) or RS256 (RSA) verification.
type JWK struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// AuthConfig configures Supabase JWT verification across HS256, ES256, and RS256.
type AuthConfig struct {
	JWTSecret      string
	SupabaseURL    string
	ExpectedIssuer string
	JWKSFetcher    func(ctx context.Context) ([]JWK, error)
}

// UserFromContext retrieves the authenticated user from the request context.
func UserFromContext(ctx context.Context) (AuthenticatedUser, bool) {
	u, ok := ctx.Value(userContextKey).(AuthenticatedUser)
	return u, ok
}

// ContextWithUser returns a new context carrying the authenticated user (useful in tests).
func ContextWithUser(ctx context.Context, user AuthenticatedUser) context.Context {
	return context.WithValue(ctx, userContextKey, user)
}

// RequireAuth verifies the Supabase Bearer JWT using the token's signing algorithm
// (HS256 via JWTSecret, or ES256/RS256 via Supabase JWKS) and attaches AuthenticatedUser.
func RequireAuth(cfg AuthConfig, logger *slog.Logger) func(http.Handler) http.Handler {
	cache := newJWKSCache(cfg.SupabaseURL, cfg.JWKSFetcher)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.TrimSpace(cfg.JWTSecret) == "" && strings.TrimSpace(cfg.SupabaseURL) == "" && cfg.JWKSFetcher == nil {
				if logger != nil {
					logger.Error("Supabase auth verification is not configured")
				}
				WriteError(w, http.StatusServiceUnavailable, "AUTH_NOT_CONFIGURED", "Authentication service is not configured")
				return
			}

			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing or invalid Authorization header")
				return
			}

			token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			user, err := verifySupabaseJWT(r.Context(), token, cfg, cache, time.Now().UTC())
			if err != nil {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired authentication token")
				return
			}

			ctx := context.WithValue(r.Context(), userContextKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func verifySupabaseJWT(ctx context.Context, token string, cfg AuthConfig, cache *jwksCache, now time.Time) (AuthenticatedUser, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return AuthenticatedUser{}, errors.New("malformed jwt")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return AuthenticatedUser{}, errors.New("invalid jwt header encoding")
	}
	var header jwtHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return AuthenticatedUser{}, errors.New("invalid jwt header")
	}

	signingInput := parts[0] + "." + parts[1]
	providedSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return AuthenticatedUser{}, errors.New("invalid jwt signature encoding")
	}

	switch header.Alg {
	case "HS256":
		if strings.TrimSpace(cfg.JWTSecret) == "" {
			return AuthenticatedUser{}, errors.New("hs256 jwt secret not configured")
		}
		mac := hmac.New(sha256.New, []byte(cfg.JWTSecret))
		mac.Write([]byte(signingInput))
		if !hmac.Equal(mac.Sum(nil), providedSig) {
			return AuthenticatedUser{}, errors.New("invalid hs256 signature")
		}
	case "ES256":
		key, err := cache.getKey(ctx, header.Kid, "EC")
		if err != nil {
			return AuthenticatedUser{}, err
		}
		pub, err := parseECDSAPublicKey(key)
		if err != nil {
			return AuthenticatedUser{}, err
		}
		if len(providedSig) != 64 {
			return AuthenticatedUser{}, errors.New("invalid es256 signature length")
		}
		sum := sha256.Sum256([]byte(signingInput))
		rInt := new(big.Int).SetBytes(providedSig[:32])
		sInt := new(big.Int).SetBytes(providedSig[32:])
		if !ecdsa.Verify(pub, sum[:], rInt, sInt) {
			return AuthenticatedUser{}, errors.New("invalid es256 signature")
		}
	case "RS256":
		key, err := cache.getKey(ctx, header.Kid, "RSA")
		if err != nil {
			return AuthenticatedUser{}, err
		}
		pub, err := parseRSAPublicKey(key)
		if err != nil {
			return AuthenticatedUser{}, err
		}
		sum := sha256.Sum256([]byte(signingInput))
		if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], providedSig); err != nil {
			return AuthenticatedUser{}, errors.New("invalid rs256 signature")
		}
	default:
		return AuthenticatedUser{}, fmt.Errorf("unsupported jwt algorithm: %s", header.Alg)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return AuthenticatedUser{}, errors.New("invalid jwt payload encoding")
	}
	var claims supabaseClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return AuthenticatedUser{}, errors.New("invalid jwt claims")
	}

	if claims.Sub == "" {
		return AuthenticatedUser{}, errors.New("missing subject claim")
	}
	if claims.Exp == 0 || now.Unix() >= claims.Exp {
		return AuthenticatedUser{}, errors.New("token expired")
	}
	if cfg.ExpectedIssuer != "" && claims.Iss != cfg.ExpectedIssuer {
		return AuthenticatedUser{}, errors.New("invalid token issuer")
	}

	return AuthenticatedUser{
		UserID: claims.Sub,
		Email:  claims.Email,
		Role:   claims.Role,
	}, nil
}

type jwksCache struct {
	mu          sync.RWMutex
	keys        []JWK
	fetchedAt   time.Time
	ttl         time.Duration
	supabaseURL string
	fetcher     func(ctx context.Context) ([]JWK, error)
}

func newJWKSCache(supabaseURL string, customFetcher func(ctx context.Context) ([]JWK, error)) *jwksCache {
	c := &jwksCache{
		ttl:         10 * time.Minute,
		supabaseURL: strings.TrimRight(strings.TrimSpace(supabaseURL), "/"),
		fetcher:     customFetcher,
	}
	if c.fetcher == nil && c.supabaseURL != "" {
		jwksURL := c.supabaseURL + "/auth/v1/.well-known/jwks.json"
		client := &http.Client{Timeout: 5 * time.Second}
		c.fetcher = func(ctx context.Context) ([]JWK, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
			if err != nil {
				return nil, err
			}
			resp, err := client.Do(req)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("jwks endpoint returned status %d", resp.StatusCode)
			}
			var payload struct {
				Keys []JWK `json:"keys"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
				return nil, err
			}
			return payload.Keys, nil
		}
	}
	return c
}

func (c *jwksCache) getKey(ctx context.Context, kid, kty string) (JWK, error) {
	c.mu.RLock()
	if time.Since(c.fetchedAt) < c.ttl {
		if k, ok := findJWK(c.keys, kid, kty); ok {
			c.mu.RUnlock()
			return k, nil
		}
	}
	c.mu.RUnlock()

	if c.fetcher == nil {
		return JWK{}, errors.New("jwks fetcher not configured")
	}

	keys, err := c.fetcher(ctx)
	if err != nil {
		return JWK{}, fmt.Errorf("fetch jwks: %w", err)
	}

	c.mu.Lock()
	c.keys = keys
	c.fetchedAt = time.Now()
	c.mu.Unlock()

	if k, ok := findJWK(keys, kid, kty); ok {
		return k, nil
	}
	return JWK{}, errors.New("matching jwk not found")
}

func findJWK(keys []JWK, kid, kty string) (JWK, bool) {
	for _, k := range keys {
		if k.Kty != kty {
			continue
		}
		if kid != "" && k.Kid != kid {
			continue
		}
		return k, true
	}
	return JWK{}, false
}

func parseECDSAPublicKey(k JWK) (*ecdsa.PublicKey, error) {
	if k.Crv != "P-256" {
		return nil, fmt.Errorf("unsupported EC curve: %s", k.Crv)
	}
	xb, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil {
		return nil, err
	}
	yb, err := base64.RawURLEncoding.DecodeString(k.Y)
	if err != nil {
		return nil, err
	}
	x := new(big.Int).SetBytes(xb)
	y := new(big.Int).SetBytes(yb)
	curve := elliptic.P256()
	if !curve.IsOnCurve(x, y) {
		return nil, errors.New("ecdsa public key point is not on P-256 curve")
	}
	return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil
}

func parseRSAPublicKey(k JWK) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, err
	}
	eb, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, err
	}
	e := 0
	for _, b := range eb {
		e = e<<8 + int(b)
	}
	if e <= 0 {
		return nil, errors.New("invalid rsa exponent")
	}
	return &rsa.PublicKey{
		N: new(big.Int).SetBytes(nb),
		E: e,
	}, nil
}
