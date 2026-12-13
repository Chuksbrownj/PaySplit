package international

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"paysplit-backend/internal/ports"
)

// PersonaVerificationAdapter implements international KYC and liveness via Persona Inquiries.
type PersonaVerificationAdapter struct {
	baseURL    string
	apiKey     string
	templateID string
	httpClient *http.Client
}

func NewPersonaVerificationAdapter(apiKey, templateID string) *PersonaVerificationAdapter {
	return &PersonaVerificationAdapter{
		baseURL:    "https://withpersona.com/api/v1",
		apiKey:     apiKey,
		templateID: templateID,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (a *PersonaVerificationAdapter) ProviderName() string {
	return "persona"
}

func (a *PersonaVerificationAdapter) StartKYC(ctx context.Context, input ports.KycSubmissionInput) (ports.KycProviderResult, error) {
	if a.apiKey == "" || a.templateID == "" {
		return ports.KycProviderResult{}, fmt.Errorf("Persona credentials are not configured")
	}

	attributes := map[string]any{
		"inquiry-template-id": a.templateID,
		"reference-id":        input.UserID,
	}

	fields := map[string]any{}
	if strings.TrimSpace(input.FirstName) != "" {
		fields["name-first"] = strings.TrimSpace(input.FirstName)
	}
	if strings.TrimSpace(input.LastName) != "" {
		fields["name-last"] = strings.TrimSpace(input.LastName)
	}
	if strings.TrimSpace(input.Email) != "" {
		fields["email-address"] = strings.TrimSpace(input.Email)
	}
	if strings.TrimSpace(input.PhoneNumber) != "" {
		fields["phone-number"] = strings.TrimSpace(input.PhoneNumber)
	}
	if strings.TrimSpace(input.DateOfBirth) != "" {
		fields["birthdate"] = strings.TrimSpace(input.DateOfBirth)
	}
	if strings.TrimSpace(input.Address) != "" {
		fields["address-street-1"] = strings.TrimSpace(input.Address)
	}
	if len(fields) > 0 {
		attributes["fields"] = fields
	}

	reqBody, _ := json.Marshal(map[string]any{
		"data": map[string]any{
			"attributes": attributes,
		},
	})

	status, body, err := a.doRequest(ctx, http.MethodPost, a.baseURL+"/inquiries", reqBody)
	if err != nil {
		return ports.KycProviderResult{}, fmt.Errorf("persona create inquiry failed: %w", err)
	}

	var resp personaInquiryResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return ports.KycProviderResult{}, fmt.Errorf("invalid persona response: %w", err)
	}
	if status >= 400 || resp.Data.ID == "" {
		msg := "Unable to start Persona verification session"
		if len(resp.Errors) > 0 && resp.Errors[0].Detail != "" {
			msg = resp.Errors[0].Detail
		}
		return ports.KycProviderResult{}, fmt.Errorf("%s", msg)
	}

	sessionToken := a.resumeInquirySession(ctx, resp.Data.ID)
	hostedURL := fmt.Sprintf("https://withpersona.com/verify?inquiry-id=%s", resp.Data.ID)
	if sessionToken != "" {
		hostedURL += "&session-token=" + sessionToken
	}

	normalized := NormalizePersonaStatus(resp.Data.Attributes.Status)
	if normalized == ports.KycStatusInProgress {
		normalized = ports.KycStatusActionRequired
	}

	return ports.KycProviderResult{
		ProviderName:      a.ProviderName(),
		ProviderReference: resp.Data.ID,
		Status:            normalized,
		LivenessPassed:    normalized == ports.KycStatusApproved,
		HostedURL:         hostedURL,
		NextStep:          "Complete document and selfie liveness verification in the Persona window, then click Refresh Status.",
	}, nil
}

func (a *PersonaVerificationAdapter) GetStatus(ctx context.Context, providerReference string) (ports.KycProviderResult, error) {
	if a.apiKey == "" {
		return ports.KycProviderResult{}, fmt.Errorf("Persona API key is not configured")
	}

	status, body, err := a.doRequest(ctx, http.MethodGet, a.baseURL+"/inquiries/"+providerReference, nil)
	if err != nil {
		return ports.KycProviderResult{}, fmt.Errorf("persona get inquiry failed: %w", err)
	}

	var resp personaInquiryResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return ports.KycProviderResult{}, fmt.Errorf("invalid persona response: %w", err)
	}
	if status >= 400 || resp.Data.ID == "" {
		return ports.KycProviderResult{}, fmt.Errorf("unable to retrieve Persona inquiry %s", providerReference)
	}

	normalized := NormalizePersonaStatus(resp.Data.Attributes.Status)
	nextStep := "Verification is being processed."
	rejectionReason := ""

	switch normalized {
	case ports.KycStatusActionRequired, ports.KycStatusInProgress:
		normalized = ports.KycStatusActionRequired
		nextStep = "Finish the Persona document and liveness check, then refresh your status."
	case ports.KycStatusInReview, ports.KycStatusPending:
		nextStep = "Your verification is under review. Check back shortly."
	case ports.KycStatusApproved:
		nextStep = "Verification approved. Your salary account is ready."
	case ports.KycStatusRejected:
		nextStep = "Verification was declined. Start a new verification attempt."
		rejectionReason = "Identity or liveness check was declined by Persona."
	}

	return ports.KycProviderResult{
		ProviderName:      a.ProviderName(),
		ProviderReference: resp.Data.ID,
		Status:            normalized,
		LivenessPassed:    normalized == ports.KycStatusApproved,
		NextStep:          nextStep,
		RejectionReason:   rejectionReason,
	}, nil
}

// NormalizePersonaStatus maps Persona inquiry statuses into PaySplit's normalized enum.
func NormalizePersonaStatus(rawStatus string) ports.NormalizedKycStatus {
	switch strings.ToLower(strings.TrimSpace(rawStatus)) {
	case "approved", "completed":
		return ports.KycStatusApproved
	case "needs_review":
		return ports.KycStatusInReview
	case "pending":
		return ports.KycStatusPending
	case "declined", "failed", "expired":
		return ports.KycStatusRejected
	case "created", "started":
		return ports.KycStatusInProgress
	default:
		return ports.KycStatusPending
	}
}

func (a *PersonaVerificationAdapter) resumeInquirySession(ctx context.Context, inquiryID string) string {
	status, body, err := a.doRequest(ctx, http.MethodPost, a.baseURL+"/inquiries/"+inquiryID+"/resume", []byte(`{}`))
	if err != nil || status >= 400 {
		return ""
	}
	var parsed struct {
		Meta struct {
			SessionToken string `json:"session-token"`
		} `json:"meta"`
	}
	_ = json.Unmarshal(body, &parsed)
	return parsed.Meta.SessionToken
}

func (a *PersonaVerificationAdapter) doRequest(ctx context.Context, method, url string, body []byte) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Persona-Version", "2023-01-05")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return resp.StatusCode, raw, err
}

type personaInquiryResponse struct {
	Data struct {
		ID         string `json:"id"`
		Attributes struct {
			Status string `json:"status"`
		} `json:"attributes"`
	} `json:"data"`
	Errors []struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
	} `json:"errors"`
}
