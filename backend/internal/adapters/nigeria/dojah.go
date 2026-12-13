package nigeria

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"paysplit-backend/internal/ports"
)

var elevenDigitsRegex = regexp.MustCompile(`^\d{11}$`)

// DojahVerificationAdapter implements Nigerian NIN/BVN and selfie liveness via Dojah.
type DojahVerificationAdapter struct {
	baseURL    string
	appID      string
	secretKey  string
	httpClient *http.Client
}

func NewDojahVerificationAdapter(baseURL, appID, secretKey string) *DojahVerificationAdapter {
	if baseURL == "" {
		baseURL = "https://sandbox.dojah.io"
	}
	return &DojahVerificationAdapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		appID:      appID,
		secretKey:  secretKey,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (a *DojahVerificationAdapter) ProviderName() string {
	return "dojah"
}

func (a *DojahVerificationAdapter) StartKYC(ctx context.Context, input ports.KycSubmissionInput) (ports.KycProviderResult, error) {
	idType := strings.ToUpper(strings.TrimSpace(input.IDType))
	if idType != "NIN" && idType != "BVN" {
		return ports.KycProviderResult{
			ProviderName:    a.ProviderName(),
			Status:          ports.KycStatusActionRequired,
			NextStep:        "Select either NIN or BVN for Nigerian verification.",
			RejectionReason: "Unsupported ID type for Nigeria",
		}, nil
	}

	if !elevenDigitsRegex.MatchString(strings.TrimSpace(input.IDNumber)) {
		return ports.KycProviderResult{
			ProviderName:    a.ProviderName(),
			Status:          ports.KycStatusRejected,
			NextStep:        fmt.Sprintf("Enter a valid 11-digit %s and retry.", idType),
			RejectionReason: fmt.Sprintf("%s must be exactly 11 digits.", idType),
		}, nil
	}

	if strings.TrimSpace(input.SelfieBase64) == "" {
		return ports.KycProviderResult{
			ProviderName:    a.ProviderName(),
			Status:          ports.KycStatusActionRequired,
			NextStep:        "Complete the live selfie check to finish verification.",
			RejectionReason: "A live selfie image is required for liveness verification.",
		}, nil
	}

	if a.appID == "" || a.secretKey == "" {
		return ports.KycProviderResult{}, fmt.Errorf("Dojah credentials are not configured")
	}

	endpoint := fmt.Sprintf("%s/api/v1/kyc/nin?nin=%s", a.baseURL, strings.TrimSpace(input.IDNumber))
	if idType == "BVN" {
		endpoint = fmt.Sprintf("%s/api/v1/kyc/bvn?bvn=%s", a.baseURL, strings.TrimSpace(input.IDNumber))
	}

	idStatus, idBody, err := a.doRequest(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ports.KycProviderResult{}, fmt.Errorf("dojah identity request failed: %w", err)
	}

	var idParsed struct {
		Error  any            `json:"error"`
		Entity map[string]any `json:"entity"`
	}
	_ = json.Unmarshal(idBody, &idParsed)

	if idStatus >= 400 || idParsed.Error != nil || len(idParsed.Entity) == 0 {
		msg := fmt.Sprintf("Unable to verify %s with Dojah sandbox.", idType)
		if errStr, ok := idParsed.Error.(string); ok && errStr != "" {
			msg = errStr
		}
		return ports.KycProviderResult{
			ProviderName:      a.ProviderName(),
			ProviderReference: fmt.Sprintf("dojah_fail_%d", time.Now().UnixMilli()),
			Status:            ports.KycStatusRejected,
			LivenessPassed:    false,
			NextStep:          "Check your ID number and try again.",
			RejectionReason:   msg,
		}, nil
	}

	// Strip data URL prefix before sending base64 image to Dojah liveness endpoint.
	cleanBase64 := input.SelfieBase64
	if idx := strings.Index(cleanBase64, "base64,"); idx != -1 {
		cleanBase64 = cleanBase64[idx+len("base64,"):]
	}

	payload, _ := json.Marshal(map[string]string{"image": cleanBase64})
	liveStatus, liveBody, err := a.doRequest(ctx, http.MethodPost, a.baseURL+"/api/v1/ml/liveness", payload)
	if err != nil {
		return ports.KycProviderResult{}, fmt.Errorf("dojah liveness request failed: %w", err)
	}

	var liveParsed struct {
		Error  any `json:"error"`
		Entity struct {
			Liveness struct {
				LivenessCheck       *bool    `json:"liveness_check"`
				LivenessProbability *float64 `json:"liveness_probability"`
			} `json:"liveness"`
		} `json:"entity"`
	}
	_ = json.Unmarshal(liveBody, &liveParsed)

	livenessPassed := false
	if liveStatus < 400 && liveParsed.Error == nil {
		if liveParsed.Entity.Liveness.LivenessCheck != nil {
			livenessPassed = *liveParsed.Entity.Liveness.LivenessCheck
		} else if liveParsed.Entity.Liveness.LivenessProbability != nil {
			livenessPassed = *liveParsed.Entity.Liveness.LivenessProbability >= 0.5
		} else {
			livenessPassed = true
		}
	}

	if !livenessPassed {
		return ports.KycProviderResult{
			ProviderName:      a.ProviderName(),
			ProviderReference: fmt.Sprintf("dojah_live_fail_%d", time.Now().UnixMilli()),
			Status:            ports.KycStatusRejected,
			LivenessPassed:    false,
			NextStep:          "Retake a clear, well-lit selfie and submit again.",
			RejectionReason:   "Liveness verification failed.",
		}, nil
	}

	return ports.KycProviderResult{
		ProviderName:      a.ProviderName(),
		ProviderReference: fmt.Sprintf("dojah_%s_%d", strings.ToLower(idType), time.Now().UnixMilli()),
		Status:            ports.KycStatusApproved,
		LivenessPassed:    true,
		NextStep:          "Verification approved. Your salary account is ready.",
	}, nil
}

func (a *DojahVerificationAdapter) GetStatus(ctx context.Context, providerReference string) (ports.KycProviderResult, error) {
	return ports.KycProviderResult{
		ProviderName:      a.ProviderName(),
		ProviderReference: providerReference,
		Status:            ports.KycStatusPending,
		NextStep:          "Submit your NIN or BVN with a live selfie to complete verification.",
	}, nil
}

func (a *DojahVerificationAdapter) doRequest(ctx context.Context, method, url string, body []byte) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("AppId", a.appID)
	req.Header.Set("Authorization", a.secretKey)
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
