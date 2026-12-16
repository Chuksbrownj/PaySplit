package ports

import "context"

// EmailAttachment holds a binary attachment such as a PDF statement.
type EmailAttachment struct {
	Filename    string
	Content     []byte
	ContentType string
}

// EmailProvider defines a vendor-neutral port for transactional email delivery.
type EmailProvider interface {
	SendEmail(ctx context.Context, to, subject, htmlBody string) error
	SendEmailWithAttachments(ctx context.Context, to, subject, htmlBody string, attachments []EmailAttachment) error
}
