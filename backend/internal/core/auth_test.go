package core

import (
	"testing"
	"time"
)

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short1A"); err == nil {
		t.Fatal("expected error for password shorter than 8 characters")
	}
	if err := ValidatePassword("lowercase123"); err == nil {
		t.Fatal("expected error for missing uppercase letter")
	}
	if err := ValidatePassword("UPPERCASE123"); err == nil {
		t.Fatal("expected error for missing lowercase letter")
	}
	if err := ValidatePassword("NoDigitsHere"); err == nil {
		t.Fatal("expected error for missing digit")
	}
	if err := ValidatePassword("SecurePass1"); err != nil {
		t.Fatalf("expected valid password, got %v", err)
	}
}

func TestValidatePhoneForCountry(t *testing.T) {
	formatted, err := ValidatePhoneForCountry("NG", "08031234567")
	if err != nil || formatted != "+2348031234567" {
		t.Fatalf("expected +2348031234567, got %q (%v)", formatted, err)
	}

	if _, err := ValidatePhoneForCountry("NG", "12345"); err == nil {
		t.Fatal("expected error for invalid Nigerian phone number")
	}

	intl, err := ValidatePhoneForCountry("GB", "+447700900123")
	if err != nil || intl != "+447700900123" {
		t.Fatalf("expected +447700900123, got %q (%v)", intl, err)
	}
}

func TestGenerateAndParseToken(t *testing.T) {
	svc := NewAuthService(nil, "test-secret-key")
	token, err := svc.GenerateToken("user-123", "ada@example.com", "user")
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	claims, err := svc.ParseToken(token)
	if err != nil {
		t.Fatalf("failed to parse token: %v", err)
	}
	if claims.UserID != "user-123" || claims.Email != "ada@example.com" || claims.Role != "user" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if claims.ExpiresAt.Time.Before(time.Now().UTC()) {
		t.Fatal("expected token expiry in the future")
	}
}
