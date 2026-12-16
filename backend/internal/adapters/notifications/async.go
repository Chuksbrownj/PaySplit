package notifications

import (
	"context"
	"time"

	"paysplit-backend/internal/ports"
)

// AsyncEmailAdapter dispatches emails in a background goroutine without blocking HTTP responses.
type AsyncEmailAdapter struct {
	inner ports.EmailProvider
}

func NewAsyncEmailAdapter(inner ports.EmailProvider) *AsyncEmailAdapter {
	return &AsyncEmailAdapter{inner: inner}
}

func (a *AsyncEmailAdapter) SendEmail(_ context.Context, to, subject, htmlBody string) error {
	if a.inner == nil {
		return nil
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.inner.SendEmail(ctx, to, subject, htmlBody)
	}()
	return nil
}

func (a *AsyncEmailAdapter) SendEmailWithAttachments(_ context.Context, to, subject, htmlBody string, attachments []ports.EmailAttachment) error {
	if a.inner == nil {
		return nil
	}
	copied := append([]ports.EmailAttachment(nil), attachments...)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = a.inner.SendEmailWithAttachments(ctx, to, subject, htmlBody, copied)
	}()
	return nil
}
