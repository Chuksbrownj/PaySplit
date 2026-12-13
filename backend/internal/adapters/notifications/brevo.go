package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/mail"
	"time"
)

// BrevoEmailAdapter sends transactional emails via Brevo v3 SMTP API.
type BrevoEmailAdapter struct {
	apiKey     string
	fromName   string
	fromEmail  string
	httpClient *http.Client
}

func NewBrevoEmailAdapter(apiKey, fromHeader string) *BrevoEmailAdapter {
	name := "PaySplit"
	email := fromHeader
	if parsed, err := mail.ParseAddress(fromHeader); err == nil && parsed.Address != "" {
		if parsed.Name != "" {
			name = parsed.Name
		}
		email = parsed.Address
	}
	return &BrevoEmailAdapter{
		apiKey:     apiKey,
		fromName:   name,
		fromEmail:  email,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (a *BrevoEmailAdapter) SendEmail(ctx context.Context, to, subject, htmlBody string) error {
	if a.apiKey == "" || a.fromEmail == "" {
		log.Printf("[EMAIL FALLBACK] To=%s Subject=%q", to, subject)
		return nil
	}

	payload, _ := json.Marshal(map[string]any{
		"sender": map[string]string{
			"name":  a.fromName,
			"email": a.fromEmail,
		},
		"to": []map[string]string{
			{"email": to},
		},
		"subject":     subject,
		"htmlContent": htmlBody,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.brevo.com/v3/smtp/email", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", a.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		log.Printf("[EMAIL WARN] Brevo network error for %s: %v", to, err)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		log.Printf("[EMAIL WARN] Brevo status %d for %s: %s", resp.StatusCode, to, string(raw))
	}
	return nil
}
