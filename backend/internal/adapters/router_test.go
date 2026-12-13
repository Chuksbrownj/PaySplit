package adapters

import (
	"testing"

	"paysplit-backend/internal/config"
)

func TestProviderRouterRegionSelection(t *testing.T) {
	router := NewProviderRouter(&config.Config{})

	if got := router.VerificationForCountry("NG").ProviderName(); got != "dojah" {
		t.Fatalf("expected dojah for NG, got %s", got)
	}
	if got := router.VerificationForCountry("ng").ProviderName(); got != "dojah" {
		t.Fatalf("expected dojah for lowercase ng, got %s", got)
	}
	if got := router.VerificationForCountry("US").ProviderName(); got != "persona" {
		t.Fatalf("expected persona for US, got %s", got)
	}
	if got := router.VerificationForCountry("GB").ProviderName(); got != "persona" {
		t.Fatalf("expected persona for GB, got %s", got)
	}
	if got := router.PaymentForCountry("NG").ProviderName(); got != "paystack" {
		t.Fatalf("expected paystack payment provider, got %s", got)
	}
}
