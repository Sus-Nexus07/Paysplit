package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

const requestIDContextKey contextKey = "request_id"

// RequestIDFromContext returns the request ID stored in ctx by RequestLogger, if any.
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if reqID, ok := ctx.Value(requestIDContextKey).(string); ok {
		return reqID
	}
	return ""
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.ResponseWriter.Header().Del("Server")
	sr.ResponseWriter.Header().Del("X-Powered-By")
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			reqID := r.Header.Get("X-Request-ID")
			if reqID == "" {
				reqID = generateRequestID()
			}
			w.Header().Set("X-Request-ID", reqID)
			ctx := context.WithValue(r.Context(), requestIDContextKey, reqID)

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r.WithContext(ctx))

			if logger != nil {
				logger.Info("http_request",
					"request_id", reqID,
					"method", r.Method,
					"path", r.URL.Path,
					"status", rec.status,
					"duration_ms", time.Since(start).Milliseconds(),
				)
			}
		})
	}
}

func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					reqID := RequestIDFromContext(r.Context())
					if reqID == "" {
						reqID = w.Header().Get("X-Request-ID")
					}
					if logger != nil {
						logger.Error("panic recovered",
							"request_id", reqID,
							"panic", rec,
							"path", r.URL.Path,
							"stack", string(debug.Stack()),
						)
					}
					WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders applies strict security headers on all API responses and strips Server/X-Powered-By.
func SecurityHeaders(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Del("Server")
			h.Del("X-Powered-By")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			h.Set("X-Frame-Options", "DENY")

			if strings.HasPrefix(r.URL.Path, "/api/v1/") || strings.HasPrefix(r.URL.Path, "/dev/") {
				h.Set("Cache-Control", "no-store")
			}

			isHTTPS := r.TLS != nil || (cfg.TrustedProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
			if cfg.AppEnv == "production" && isHTTPS {
				h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}

			next.ServeHTTP(w, r)
		})
	}
}

func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if trimmed := strings.TrimSpace(o); trimmed != "" && trimmed != "*" {
			allowed[trimmed] = struct{}{}
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if _, ok := allowed[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Request-ID")
				w.Header().Set("Vary", "Origin")
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAdmin verifies that the authenticated user has role='admin' in the database
// (never trusting JWT claims).
func RequireAdmin(roleLookup func(ctx context.Context, userID string) (domain.UserRole, error), logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, ok := UserFromContext(r.Context())
			if !ok || u.UserID == "" {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
				return
			}
			if roleLookup == nil {
				WriteError(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Role verification unavailable")
				return
			}
			role, err := roleLookup(r.Context(), u.UserID)
			if err != nil {
				WriteDomainErrorCtx(r.Context(), w, logger, err)
				return
			}
			if role != domain.RoleAdmin {
				WriteError(w, http.StatusForbidden, "FORBIDDEN", "Administrator access required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimiter is an in-memory fixed-window rate limiter keyed by client IP or authenticated user ID.
// Limitation: state is process-local and not shared across horizontally scaled instances.
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]rateWindow
}

type rateWindow struct {
	count   int
	resetAt time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	if limit <= 0 {
		limit = 60
	}
	if window <= 0 {
		window = time.Minute
	}
	return &RateLimiter{
		limit:   limit,
		window:  window,
		entries: make(map[string]rateWindow),
	}
}

func (rl *RateLimiter) allow(key string, now time.Time) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	w, ok := rl.entries[key]
	if !ok || now.After(w.resetAt) {
		rl.entries[key] = rateWindow{count: 1, resetAt: now.Add(rl.window)}
		return true
	}
	if w.count >= rl.limit {
		return false
	}
	w.count++
	rl.entries[key] = w
	return true
}

func (rl *RateLimiter) MiddlewareByIP(trustedProxyCount int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r, trustedProxyCount)
			if !rl.allow("ip:"+ip, time.Now().UTC()) {
				w.Header().Set("Retry-After", "60")
				WriteError(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many requests; please retry later")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (rl *RateLimiter) MiddlewareByUser() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if u, ok := UserFromContext(r.Context()); ok && u.UserID != "" {
				if !rl.allow("usr:"+u.UserID, time.Now().UTC()) {
					w.Header().Set("Retry-After", "60")
					WriteError(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many requests; please retry later")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP resolves the client IP for rate limiting.
// When trustedProxyCount <= 0 (default), X-Forwarded-For is ignored and RemoteAddr is used.
// When trustedProxyCount > 0, the IP at len(xff)-trustedProxyCount is selected (ignoring
// leftmost client-spoofed entries) and validated with net.ParseIP.
func clientIP(r *http.Request, trustedProxyCount int) string {
	if trustedProxyCount > 0 {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			rawParts := strings.Split(xff, ",")
			var parts []string
			for _, p := range rawParts {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					parts = append(parts, trimmed)
				}
			}
			if len(parts) > 0 {
				idx := len(parts) - trustedProxyCount
				if idx < 0 {
					idx = 0
				}
				if ip := net.ParseIP(parts[idx]); ip != nil {
					return ip.String()
				}
			}
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func generateRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "req-fallback"
	}
	return hex.EncodeToString(b)
}
