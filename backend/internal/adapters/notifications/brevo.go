package notifications

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/mail"
	"time"

	"paysplit-backend/internal/ports"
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
	return a.SendEmailWithAttachments(ctx, to, subject, htmlBody, nil)
}

func (a *BrevoEmailAdapter) SendEmailWithAttachments(ctx context.Context, to, subject, htmlBody string, attachments []ports.EmailAttachment) error {
	if a.apiKey == "" || a.fromEmail == "" {
		log.Printf("[EMAIL FALLBACK] To=%s Subject=%q Attachments=%d", to, subject, len(attachments))
		return nil
	}

	bodyMap := map[string]any{
		"sender": map[string]string{
			"name":  a.fromName,
			"email": a.fromEmail,
		},
		"to": []map[string]string{
			{"email": to},
		},
		"subject":     subject,
		"htmlContent": htmlBody,
	}
	if len(attachments) > 0 {
		items := make([]map[string]string, 0, len(attachments))
		for _, att := range attachments {
			items = append(items, map[string]string{
				"name":    att.Filename,
				"content": base64.StdEncoding.EncodeToString(att.Content),
			})
		}
		bodyMap["attachment"] = items
	}
	payload, _ := json.Marshal(bodyMap)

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
