package httpapi

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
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

const (
	jwtClockLeeway         = 30 * time.Second
	jwksCacheTTL           = 10 * time.Minute
	jwksMinRefreshInterval = 15 * time.Second
)

var (
	errJWKSUnavailable = errors.New("jwks unavailable")
)

// AuthenticatedUser represents the verified Supabase Auth user extracted from the JWT.
type AuthenticatedUser struct {
	UserID string
	Email  string
	Role   string
}

type audienceClaim []string

func (a *audienceClaim) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		if single != "" {
			*a = []string{single}
		}
		return nil
	}
	var multi []string
	if err := json.Unmarshal(data, &multi); err == nil {
		*a = multi
		return nil
	}
	return errors.New("invalid aud claim")
}

func (a audienceClaim) contains(target string) bool {
	for _, v := range a {
		if v == target {
			return true
		}
	}
	return false
}

type supabaseClaims struct {
	Sub   string        `json:"sub"`
	Email string        `json:"email"`
	Role  string        `json:"role"`
	Exp   int64         `json:"exp"`
	Nbf   int64         `json:"nbf"`
	Iss   string        `json:"iss"`
	Aud   audienceClaim `json:"aud"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid"`
}

// JWK represents a minimal JSON Web Key for ES256 (EC P-256) verification.
type JWK struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// AuthConfig configures Supabase ES256 JWKS verification.
type AuthConfig struct {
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

// RequireAuth verifies the Supabase Bearer JWT using ES256 against Supabase's JWKS
// endpoint and attaches AuthenticatedUser to the request context.
func RequireAuth(cfg AuthConfig, logger *slog.Logger) func(http.Handler) http.Handler {
	cache := newJWKSCache(cfg.SupabaseURL, cfg.JWKSFetcher)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.TrimSpace(cfg.SupabaseURL) == "" && cfg.JWKSFetcher == nil {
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
				if errors.Is(err, errJWKSUnavailable) {
					WriteError(w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Authentication keys temporarily unavailable")
					return
				}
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

	// Pin allowed algorithm strictly to ES256 and require kid.
	if header.Alg != "ES256" {
		return AuthenticatedUser{}, fmt.Errorf("unsupported jwt algorithm: %s", header.Alg)
	}
	if strings.TrimSpace(header.Kid) == "" {
		return AuthenticatedUser{}, errors.New("missing jwt kid")
	}

	signingInput := parts[0] + "." + parts[1]
	providedSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return AuthenticatedUser{}, errors.New("invalid jwt signature encoding")
	}
	if len(providedSig) != 64 {
		return AuthenticatedUser{}, errors.New("invalid es256 signature length")
	}

	key, err := cache.getKey(ctx, header.Kid, "EC")
	if err != nil {
		return AuthenticatedUser{}, err
	}
	pub, err := parseECDSAPublicKey(key)
	if err != nil {
		return AuthenticatedUser{}, err
	}
	sum := sha256.Sum256([]byte(signingInput))
	rInt := new(big.Int).SetBytes(providedSig[:32])
	sInt := new(big.Int).SetBytes(providedSig[32:])
	if !ecdsa.Verify(pub, sum[:], rInt, sInt) {
		return AuthenticatedUser{}, errors.New("invalid es256 signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return AuthenticatedUser{}, errors.New("invalid jwt payload encoding")
	}
	var claims supabaseClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return AuthenticatedUser{}, errors.New("invalid jwt claims")
	}

	if !isValidUUID(claims.Sub) {
		return AuthenticatedUser{}, errors.New("invalid subject uuid claim")
	}
	leeway := int64(jwtClockLeeway.Seconds())
	if claims.Exp == 0 || now.Unix() > claims.Exp+leeway {
		return AuthenticatedUser{}, errors.New("token expired")
	}
	if claims.Nbf != 0 && now.Unix()+leeway < claims.Nbf {
		return AuthenticatedUser{}, errors.New("token not yet valid")
	}

	expectedIss := strings.TrimRight(strings.TrimSpace(cfg.ExpectedIssuer), "/")
	if expectedIss == "" && strings.TrimSpace(cfg.SupabaseURL) != "" {
		expectedIss = strings.TrimRight(strings.TrimSpace(cfg.SupabaseURL), "/") + "/auth/v1"
	}
	if expectedIss != "" && claims.Iss != expectedIss {
		return AuthenticatedUser{}, errors.New("invalid token issuer")
	}
	if !claims.Aud.contains("authenticated") {
		return AuthenticatedUser{}, errors.New("invalid token audience")
	}

	return AuthenticatedUser{
		UserID: claims.Sub,
		Email:  claims.Email,
		Role:   claims.Role,
	}, nil
}

type jwksCache struct {
	mu                 sync.RWMutex
	keys               []JWK
	fetchedAt          time.Time
	lastRefreshAttempt time.Time
	ttl                time.Duration
	minRefreshInterval time.Duration
	supabaseURL        string
	fetcher            func(ctx context.Context) ([]JWK, error)
}

func newJWKSCache(supabaseURL string, customFetcher func(ctx context.Context) ([]JWK, error)) *jwksCache {
	c := &jwksCache{
		ttl:                jwksCacheTTL,
		minRefreshInterval: jwksMinRefreshInterval,
		supabaseURL:        strings.TrimRight(strings.TrimSpace(supabaseURL), "/"),
		fetcher:            customFetcher,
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
	now := time.Now()
	c.mu.RLock()
	cacheValid := !c.fetchedAt.IsZero() && now.Sub(c.fetchedAt) < c.ttl
	if cacheValid {
		if k, ok := findJWK(c.keys, kid, kty); ok {
			c.mu.RUnlock()
			return k, nil
		}
	}
	recentlyRefreshed := !c.lastRefreshAttempt.IsZero() && now.Sub(c.lastRefreshAttempt) < c.minRefreshInterval
	c.mu.RUnlock()

	if cacheValid && recentlyRefreshed {
		return JWK{}, errors.New("matching jwk not found")
	}
	if c.fetcher == nil {
		return JWK{}, errJWKSUnavailable
	}

	c.mu.Lock()
	// Re-check under write lock in case another goroutine just refreshed.
	now = time.Now()
	if !c.fetchedAt.IsZero() && now.Sub(c.fetchedAt) < c.ttl {
		if k, ok := findJWK(c.keys, kid, kty); ok {
			c.mu.Unlock()
			return k, nil
		}
		if !c.lastRefreshAttempt.IsZero() && now.Sub(c.lastRefreshAttempt) < c.minRefreshInterval {
			c.mu.Unlock()
			return JWK{}, errors.New("matching jwk not found")
		}
	}
	c.lastRefreshAttempt = now
	c.mu.Unlock()

	keys, err := c.fetcher(ctx)
	if err != nil {
		return JWK{}, fmt.Errorf("%w: %v", errJWKSUnavailable, err)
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
		if k.Kty != kty || k.Kid != kid {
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

func isValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}
