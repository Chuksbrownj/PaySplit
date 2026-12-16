package notifications

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"paysplit-backend/internal/ports"
)

// ResendEmailAdapter sends transactional emails via Resend with safe fallback logging.
type ResendEmailAdapter struct {
	apiKey     string
	fromEmail  string
	httpClient *http.Client
}

func NewResendEmailAdapter(apiKey, fromEmail string) *ResendEmailAdapter {
	return &ResendEmailAdapter{
		apiKey:     apiKey,
		fromEmail:  fromEmail,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (a *ResendEmailAdapter) SendEmail(ctx context.Context, to, subject, htmlBody string) error {
	return a.SendEmailWithAttachments(ctx, to, subject, htmlBody, nil)
}

func (a *ResendEmailAdapter) SendEmailWithAttachments(ctx context.Context, to, subject, htmlBody string, attachments []ports.EmailAttachment) error {
	if a.apiKey == "" {
		log.Printf("[EMAIL FALLBACK] To=%s Subject=%q Attachments=%d", to, subject, len(attachments))
		return nil
	}

	bodyMap := map[string]any{
		"from":    a.fromEmail,
		"to":      []string{to},
		"subject": subject,
		"html":    htmlBody,
	}
	if len(attachments) > 0 {
		items := make([]map[string]string, 0, len(attachments))
		for _, att := range attachments {
			items = append(items, map[string]string{
				"filename": att.Filename,
				"content":  base64.StdEncoding.EncodeToString(att.Content),
			})
		}
		bodyMap["attachments"] = items
	}
	payload, _ := json.Marshal(bodyMap)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		log.Printf("[EMAIL WARN] Resend network error for %s: %v", to, err)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		log.Printf("[EMAIL WARN] Resend status %d for %s: %s", resp.StatusCode, to, string(raw))
	}
	return nil
}
