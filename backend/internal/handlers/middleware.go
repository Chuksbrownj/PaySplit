package handlers

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"paysplit-backend/internal/core"
)

type contextKey string

const userClaimsKey contextKey = "userClaims"

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"error": message})
}

func isAllowedOrigin(origin, allowedConfig string) bool {
	if strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:") {
		return true
	}
	cleanOrigin := strings.TrimRight(origin, "/")
	for _, item := range strings.Split(allowedConfig, ",") {
		trimmed := strings.TrimRight(strings.TrimSpace(item), "/")
		if trimmed == "*" || (trimmed != "" && trimmed == cleanOrigin) {
			return true
		}
	}
	return false
}

type gzipResponseWriter struct {
	http.ResponseWriter
	writer io.Writer
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	return g.writer.Write(b)
}

// GzipMiddleware compresses JSON and text responses for faster mobile loads.
func GzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			strings.HasSuffix(r.URL.Path, "/receipt") ||
			strings.HasSuffix(r.URL.Path, "/statements/pdf") {
			next.ServeHTTP(w, r)
			return
		}
		gz, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		defer gz.Close()

		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		w.Header().Del("Content-Length")
		next.ServeHTTP(&gzipResponseWriter{ResponseWriter: w, writer: gz}, r)
	})
}

// RecoverMiddleware catches handler panics and returns a clean 500 JSON error.
func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[PANIC RECOVERED] %s %s: %v", r.Method, r.URL.Path, rec)
				WriteError(w, http.StatusInternalServerError, "An unexpected server error occurred")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// CORSMiddleware allows frontend origins to send authenticated JSON requests.
func CORSMiddleware(allowedOrigin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && isAllowedOrigin(origin, allowedOrigin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// RequireAuth verifies the Bearer JWT token before allowing protected access.
func RequireAuth(authService *core.AuthService, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			WriteError(w, http.StatusUnauthorized, "Missing or invalid Authorization header")
			return
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		claims, err := authService.ParseToken(tokenStr)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "Invalid or expired session token")
			return
		}

		ctx := context.WithValue(r.Context(), userClaimsKey, claims)
		next(w, r.WithContext(ctx))
	}
}

// RequireAdmin enforces admin-only role access (FR-29).
func RequireAdmin(authService *core.AuthService, next http.HandlerFunc) http.HandlerFunc {
	return RequireAuth(authService, func(w http.ResponseWriter, r *http.Request) {
		claims, ok := GetUserClaims(r)
		if !ok || claims.Role != "admin" {
			WriteError(w, http.StatusForbidden, "Administrator access required")
			return
		}
		next(w, r)
	})
}

// RequireKYCApproved enforces backend KYC gating on restricted financial actions (FR-06).
func RequireKYCApproved(authService *core.AuthService, next http.HandlerFunc) http.HandlerFunc {
	return RequireAuth(authService, func(w http.ResponseWriter, r *http.Request) {
		claims, ok := GetUserClaims(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		profile, err := authService.GetProfileByID(r.Context(), claims.UserID)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "User profile not found")
			return
		}
		if profile.KycStatus != "approved" {
			WriteError(w, http.StatusForbidden, "Identity verification (KYC) must be approved before performing this financial action")
			return
		}
		next(w, r)
	})
}

func GetUserClaims(r *http.Request) (*core.Claims, bool) {
	claims, ok := r.Context().Value(userClaimsKey).(*core.Claims)
	return claims, ok
}

// RateLimiter provides thread-safe sliding-window rate limiting per client IP.
type RateLimiter struct {
	mu          sync.Mutex
	requests    map[string][]time.Time
	maxRequests int
	window      time.Duration
}

func NewRateLimiter(maxRequests int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		requests:    make(map[string][]time.Time),
		maxRequests: maxRequests,
		window:      window,
	}
}

func (rl *RateLimiter) Limit(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		now := time.Now().UTC()
		cutoff := now.Add(-rl.window)

		rl.mu.Lock()
		if len(rl.requests) > 500 {
			for k, entries := range rl.requests {
				if len(entries) == 0 || !entries[len(entries)-1].After(cutoff) {
					delete(rl.requests, k)
				}
			}
		}
		history := rl.requests[ip]
		kept := history[:0]
		for _, ts := range history {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		if len(kept) >= rl.maxRequests {
			rl.requests[ip] = kept
			rl.mu.Unlock()
			WriteError(w, http.StatusTooManyRequests, "Too many requests. Please wait a moment and try again.")
			return
		}
		rl.requests[ip] = append(kept, now)
		rl.mu.Unlock()

		next(w, r)
	}
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
