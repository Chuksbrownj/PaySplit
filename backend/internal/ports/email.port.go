package ports

import "context"

// EmailProvider defines a vendor-neutral port for transactional email delivery.
type EmailProvider interface {
	SendEmail(ctx context.Context, to, subject, htmlBody string) error
}
