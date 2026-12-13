package adapters

import (
	"strings"

	"paysplit-backend/internal/adapters/international"
	"paysplit-backend/internal/adapters/nigeria"
	"paysplit-backend/internal/adapters/payments"
	"paysplit-backend/internal/config"
	"paysplit-backend/internal/ports"
)

// ProviderRouter selects regional KYC and payment adapters per Appendix B.
type ProviderRouter struct {
	nigeriaKYC       ports.VerificationProvider
	internationalKYC ports.VerificationProvider
	paystack         ports.PaymentProvider
}

func NewProviderRouter(cfg *config.Config) *ProviderRouter {
	return &ProviderRouter{
		nigeriaKYC:       nigeria.NewDojahVerificationAdapter(cfg.DojahBaseURL, cfg.DojahAppID, cfg.DojahSecretKey),
		internationalKYC: international.NewPersonaVerificationAdapter(cfg.PersonaAPIKey, cfg.PersonaTemplateID),
		paystack:         payments.NewPaystackPaymentAdapter(cfg.PaystackSecretKey),
	}
}

func (r *ProviderRouter) VerificationForCountry(countryCode string) ports.VerificationProvider {
	switch strings.ToUpper(strings.TrimSpace(countryCode)) {
	case "NG":
		return r.nigeriaKYC
	default:
		return r.internationalKYC
	}
}

func (r *ProviderRouter) PaymentForCountry(countryCode string) ports.PaymentProvider {
	return r.paystack
}
