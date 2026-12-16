package main

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"time"

	"paysplit-backend/internal/adapters"
	"paysplit-backend/internal/adapters/notifications"
	"paysplit-backend/internal/config"
	"paysplit-backend/internal/core"
	"paysplit-backend/internal/database"
	"paysplit-backend/internal/handlers"
	"paysplit-backend/internal/ports"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

//go:embed openapi.yaml
var openAPISpec []byte

type HealthResponse struct {
	Status    string `json:"status"`
	Service   string `json:"service"`
	Database  string `json:"database"`
	Timestamp string `json:"timestamp"`
}

func healthHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		dbStatus := "connected"
		statusCode := http.StatusOK
		overallStatus := "ok"

		if err := pool.Ping(ctx); err != nil {
			dbStatus = "unreachable"
			overallStatus = "degraded"
			statusCode = http.StatusServiceUnavailable
		}

		handlers.WriteJSON(w, statusCode, HealthResponse{
			Status:    overallStatus,
			Service:   "paysplit-api",
			Database:  dbStatus,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
	}
}

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Config error: %v", err)
	}

	pool, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Database startup error: %v", err)
	}
	defer pool.Close()

	if err := database.Migrate(pool); err != nil {
		log.Fatalf("Database migration error: %v", err)
	}
	log.Println("Connected to Supabase PostgreSQL and verified schema migrations")

	router := adapters.NewProviderRouter(cfg)
	var baseEmail ports.EmailProvider = notifications.NewResendEmailAdapter(cfg.ResendAPIKey, cfg.ResendFromEmail)
	if cfg.BrevoAPIKey != "" {
		baseEmail = notifications.NewBrevoEmailAdapter(cfg.BrevoAPIKey, cfg.BrevoFromEmail)
		log.Println("Using Brevo transactional email adapter")
	}
	emailAdapter := notifications.NewAsyncEmailAdapter(baseEmail)

	authService := core.NewAuthService(pool, cfg.JWTSecret)
	kycService := core.NewKycService(pool, authService, router, router, emailAdapter)
	destService := core.NewDestinationService(pool, authService, router)
	ruleService := core.NewRuleService(pool, authService)
	ledgerService := core.NewLedgerService(pool, authService, router, emailAdapter)
	adminService := core.NewAdminService(pool, authService, kycService, destService, ruleService, ledgerService)

	authHandler := handlers.NewAuthHandler(authService, emailAdapter)
	kycHandler := handlers.NewKycHandler(kycService)
	destHandler := handlers.NewDestinationsHandler(destService)
	rulesHandler := handlers.NewRulesHandler(ruleService)
	ledgerHandler := handlers.NewLedgerHandler(ledgerService, destService, kycService, ruleService, cfg.CronSecret)
	adminHandler := handlers.NewAdminHandler(adminService)
	authLimiter := handlers.NewRateLimiter(15, time.Minute)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler(pool))
	mux.HandleFunc("GET /api/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(openAPISpec)
	})

	// Public Auth Routes (rate-limited)
	mux.HandleFunc("POST /api/auth/register", authLimiter.Limit(authHandler.Register))
	mux.HandleFunc("POST /api/auth/resend-verification", authLimiter.Limit(authHandler.ResendVerification))
	mux.HandleFunc("POST /api/auth/verify-email", authLimiter.Limit(authHandler.VerifyEmail))
	mux.HandleFunc("POST /api/auth/login", authLimiter.Limit(authHandler.Login))
	mux.HandleFunc("POST /api/auth/forgot-password", authLimiter.Limit(authHandler.ForgotPassword))
	mux.HandleFunc("POST /api/auth/reset-password", authLimiter.Limit(authHandler.ResetPassword))

	// Protected Profile & Settings Routes
	mux.HandleFunc("GET /api/auth/me", handlers.RequireAuth(authService, authHandler.Me))
	mux.HandleFunc("POST /api/auth/change-password", handlers.RequireAuth(authService, authHandler.ChangePassword))
	mux.HandleFunc("PUT /api/profile", handlers.RequireAuth(authService, authHandler.UpdateProfile))
	mux.HandleFunc("PUT /api/profile/notifications", handlers.RequireAuth(authService, authHandler.UpdateNotifications))
	mux.HandleFunc("GET /api/profile/export", handlers.RequireAuth(authService, ledgerHandler.ExportUserData))

	// Protected KYC & Salary Account Routes
	mux.HandleFunc("GET /api/kyc/status", handlers.RequireAuth(authService, kycHandler.Status))
	mux.HandleFunc("POST /api/kyc/verify", handlers.RequireAuth(authService, kycHandler.Submit))
	mux.HandleFunc("POST /api/kyc/sync", handlers.RequireAuth(authService, kycHandler.Sync))
	mux.HandleFunc("POST /api/salary-account/provision", handlers.RequireKYCApproved(authService, kycHandler.ProvisionSalaryAccount))

	// Wallets, Beneficiaries & Bank Lookup Routes
	mux.HandleFunc("GET /api/wallets", handlers.RequireAuth(authService, destHandler.ListWallets))
	mux.HandleFunc("POST /api/wallets", handlers.RequireAuth(authService, destHandler.CreateWallet))
	mux.HandleFunc("GET /api/wallets/{id}", handlers.RequireAuth(authService, destHandler.GetWallet))
	mux.HandleFunc("PUT /api/wallets/{id}", handlers.RequireAuth(authService, destHandler.UpdateWallet))
	mux.HandleFunc("DELETE /api/wallets/{id}", handlers.RequireAuth(authService, destHandler.DeleteWallet))
	mux.HandleFunc("POST /api/wallets/{id}/move-to-salary", handlers.RequireKYCApproved(authService, ledgerHandler.MoveWalletToSalary))

	mux.HandleFunc("GET /api/banks", handlers.RequireAuth(authService, destHandler.ListBanks))
	mux.HandleFunc("POST /api/banks/resolve", handlers.RequireAuth(authService, destHandler.ResolveBankAccount))
	mux.HandleFunc("GET /api/beneficiaries", handlers.RequireAuth(authService, destHandler.ListBeneficiaries))
	mux.HandleFunc("POST /api/beneficiaries", handlers.RequireAuth(authService, destHandler.CreateBeneficiary))
	mux.HandleFunc("GET /api/beneficiaries/{id}", handlers.RequireAuth(authService, destHandler.GetBeneficiary))
	mux.HandleFunc("PUT /api/beneficiaries/{id}", handlers.RequireAuth(authService, destHandler.UpdateBeneficiary))
	mux.HandleFunc("DELETE /api/beneficiaries/{id}", handlers.RequireAuth(authService, destHandler.DeleteBeneficiary))

	// Split Rules & Executions
	mux.HandleFunc("GET /api/rules", handlers.RequireAuth(authService, rulesHandler.ListRules))
	mux.HandleFunc("POST /api/rules", handlers.RequireAuth(authService, rulesHandler.CreateRule))
	mux.HandleFunc("GET /api/rules/{id}", handlers.RequireAuth(authService, rulesHandler.GetRule))
	mux.HandleFunc("PUT /api/rules/{id}", handlers.RequireAuth(authService, rulesHandler.UpdateRule))
	mux.HandleFunc("DELETE /api/rules/{id}", handlers.RequireAuth(authService, rulesHandler.DeleteRule))

	mux.HandleFunc("GET /api/dashboard", handlers.RequireAuth(authService, ledgerHandler.Dashboard))
	mux.HandleFunc("GET /api/splits/preview", handlers.RequireAuth(authService, ledgerHandler.PreviewSplit))
	mux.HandleFunc("POST /api/splits/run-now", handlers.RequireKYCApproved(authService, ledgerHandler.RunNow))
	mux.HandleFunc("GET /api/splits", handlers.RequireAuth(authService, ledgerHandler.ListSplits))
	mux.HandleFunc("GET /api/splits/{id}", handlers.RequireAuth(authService, ledgerHandler.GetSplit))

	// Transactions, Receipts, Statements, Transfers & Notifications
	mux.HandleFunc("GET /api/transactions", handlers.RequireAuth(authService, ledgerHandler.ListTransactions))
	mux.HandleFunc("GET /api/transactions/{id}", handlers.RequireAuth(authService, ledgerHandler.GetTransaction))
	mux.HandleFunc("GET /api/transactions/{id}/receipt", handlers.RequireAuth(authService, ledgerHandler.DownloadReceiptPDF))
	mux.HandleFunc("GET /api/statements/csv", handlers.RequireAuth(authService, ledgerHandler.DownloadStatementCSV))
	mux.HandleFunc("GET /api/statements/pdf", handlers.RequireAuth(authService, ledgerHandler.DownloadStatementPDF))
	mux.HandleFunc("POST /api/transfers/{id}/reconcile", handlers.RequireKYCApproved(authService, ledgerHandler.ReconcileTransfer))
	mux.HandleFunc("POST /api/transfers/{id}/retry", handlers.RequireKYCApproved(authService, ledgerHandler.RetryTransfer))
	mux.HandleFunc("GET /api/notifications", handlers.RequireAuth(authService, ledgerHandler.ListNotifications))
	mux.HandleFunc("POST /api/notifications/{id}/read", handlers.RequireAuth(authService, ledgerHandler.MarkNotificationRead))

	// Admin Portal Routes
	mux.HandleFunc("GET /api/admin/overview", handlers.RequireAdmin(authService, adminHandler.Overview))
	mux.HandleFunc("GET /api/admin/users", handlers.RequireAdmin(authService, adminHandler.ListUsers))
	mux.HandleFunc("GET /api/admin/users/{id}", handlers.RequireAdmin(authService, adminHandler.GetUser))
	mux.HandleFunc("GET /api/admin/salary-transactions", handlers.RequireAdmin(authService, adminHandler.ListSalaryTransactions))
	mux.HandleFunc("GET /api/admin/pay-ins", handlers.RequireAdmin(authService, adminHandler.ListTestRuns))
	mux.HandleFunc("POST /api/admin/pay-ins", handlers.RequireAdmin(authService, adminHandler.InitiatePayIn))
	mux.HandleFunc("GET /api/admin/pay-ins/{id}", handlers.RequireAdmin(authService, adminHandler.GetTestRun))
	mux.HandleFunc("GET /api/admin/audit-logs", handlers.RequireAdmin(authService, adminHandler.ListAuditLogs))

	// Provider Webhooks & Cron
	mux.HandleFunc("POST /api/webhooks/paystack", ledgerHandler.PaystackWebhook)
	mux.HandleFunc("POST /api/webhooks/persona", kycHandler.PersonaWebhook)
	mux.HandleFunc("POST /api/cron/reconcile-and-remind", ledgerHandler.CronReconcile)

	srv := &http.Server{
		Addr:              "0.0.0.0:" + cfg.Port,
		Handler:           handlers.RecoverMiddleware(handlers.CORSMiddleware(cfg.FrontendURL, handlers.GzipMiddleware(mux))),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("PaySplit Go backend running on http://localhost:%s", cfg.Port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
