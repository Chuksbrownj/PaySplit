package config

import (
	"fmt"
	"os"
)

// Config holds server configuration loaded from environment variables.
type Config struct {
	Port              string
	DatabaseURL       string
	JWTSecret         string
	PaystackSecretKey string
	DojahBaseURL      string
	DojahAppID        string
	DojahSecretKey    string
	PersonaAPIKey     string
	PersonaTemplateID string
	ResendAPIKey      string
	ResendFromEmail   string
	BrevoAPIKey       string
	BrevoFromEmail    string
	FrontendURL       string
	CronSecret        string
}

// Load reads environment variables and validates required core settings.
func Load() (*Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL must be set")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET must be set")
	}

	dojahBase := os.Getenv("DOJAH_BASE_URL")
	if dojahBase == "" {
		dojahBase = "https://sandbox.dojah.io"
	}

	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}

	fromEmail := os.Getenv("RESEND_FROM_EMAIL")
	if fromEmail == "" {
		fromEmail = "PaySplit <onboarding@resend.dev>"
	}

	return &Config{
		Port:              port,
		DatabaseURL:       dbURL,
		JWTSecret:         jwtSecret,
		PaystackSecretKey: os.Getenv("PAYSTACK_SECRET_KEY"),
		DojahBaseURL:      dojahBase,
		DojahAppID:        os.Getenv("DOJAH_APP_ID"),
		DojahSecretKey:    os.Getenv("DOJAH_SECRET_KEY"),
		PersonaAPIKey:     os.Getenv("PERSONA_API_KEY"),
		PersonaTemplateID: os.Getenv("PERSONA_TEMPLATE_ID"),
		ResendAPIKey:      os.Getenv("RESEND_API_KEY"),
		ResendFromEmail:   fromEmail,
		BrevoAPIKey:       os.Getenv("BREVO_API_KEY"),
		BrevoFromEmail:    os.Getenv("BREVO_FROM_EMAIL"),
		FrontendURL:       frontendURL,
		CronSecret:        os.Getenv("CRON_SECRET"),
	}, nil
}
