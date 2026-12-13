package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"paysplit-backend/internal/core"
)

func TestRequireAuthAndAdminMiddleware(t *testing.T) {
	authSvc := core.NewAuthService(nil, "secret-key")
	userToken, err := authSvc.GenerateToken("u1", "user@example.com", "user")
	if err != nil {
		t.Fatal(err)
	}
	adminToken, err := authSvc.GenerateToken("a1", "admin@example.com", "admin")
	if err != nil {
		t.Fatal(err)
	}

	protected := RequireAdmin(authSvc, func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"ok": "admin"})
	})

	req1 := httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil)
	res1 := httptest.NewRecorder()
	protected(res1, req1)
	if res1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", res1.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil)
	req2.Header.Set("Authorization", "Bearer "+userToken)
	res2 := httptest.NewRecorder()
	protected(res2, req2)
	if res2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for customer token, got %d", res2.Code)
	}

	req3 := httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil)
	req3.Header.Set("Authorization", "Bearer "+adminToken)
	res3 := httptest.NewRecorder()
	protected(res3, req3)
	if res3.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin token, got %d", res3.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	limiter := NewRateLimiter(2, time.Minute)
	handler := limiter.Limit(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		req.RemoteAddr = "198.51.100.10:12345"
		res := httptest.NewRecorder()
		handler(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("expected 200 on request %d, got %d", i+1, res.Code)
		}
	}

	req3 := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req3.RemoteAddr = "198.51.100.10:12345"
	res3 := httptest.NewRecorder()
	handler(res3, req3)
	if res3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd request, got %d", res3.Code)
	}
}

func TestCORSMiddlewareTrailingSlashSafe(t *testing.T) {
	wrapped := CORSMiddleware("https://paysplit.vercel.app/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodOptions, "/api/dashboard", nil)
	req.Header.Set("Origin", "https://paysplit.vercel.app")
	res := httptest.NewRecorder()
	wrapped.ServeHTTP(res, req)

	if res.Code != http.StatusNoContent {
		t.Fatalf("expected 204 preflight, got %d", res.Code)
	}
	if got := res.Header().Get("Access-Control-Allow-Origin"); got != "https://paysplit.vercel.app" {
		t.Fatalf("expected matched CORS origin, got %q", got)
	}
}
