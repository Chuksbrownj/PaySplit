package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"paysplit-backend/internal/adapters/international"
	"paysplit-backend/internal/core"
)

type KycHandler struct {
	kycService *core.KycService
}

func NewKycHandler(kycService *core.KycService) *KycHandler {
	return &KycHandler{kycService: kycService}
}

func (h *KycHandler) Status(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	overview, err := h.kycService.GetOverview(r.Context(), claims.UserID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Could not fetch verification status")
		return
	}

	WriteJSON(w, http.StatusOK, overview)
}

type submitKycRequest struct {
	IDType       string `json:"id_type"`
	IDNumber     string `json:"id_number"`
	SelfieBase64 string `json:"selfie_base64"`
	DateOfBirth  string `json:"date_of_birth"`
	Address      string `json:"address"`
}

func (h *KycHandler) Submit(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req submitKycRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	overview, err := h.kycService.SubmitKYC(
		r.Context(),
		claims.UserID,
		req.IDType,
		req.IDNumber,
		req.SelfieBase64,
		req.DateOfBirth,
		req.Address,
	)
	if err != nil {
		if errors.Is(err, core.ErrPhoneRequiredForKYC) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("KYC Submit error: %v", err)
		WriteError(w, http.StatusBadGateway, err.Error())
		return
	}

	WriteJSON(w, http.StatusOK, overview)
}

func (h *KycHandler) Sync(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	overview, err := h.kycService.SyncKYCStatus(r.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, core.ErrNoKycRecord) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("KYC Sync error: %v", err)
		WriteError(w, http.StatusBadGateway, err.Error())
		return
	}

	WriteJSON(w, http.StatusOK, overview)
}

func (h *KycHandler) ProvisionSalaryAccount(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	acct, err := h.kycService.EnsureSalaryAccount(r.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, core.ErrKycNotApproved) {
			WriteError(w, http.StatusForbidden, err.Error())
			return
		}
		log.Printf("ProvisionSalaryAccount error: %v", err)
		WriteError(w, http.StatusBadGateway, "Unable to provision salary account right now")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{"salary_account": acct})
}

func (h *KycHandler) PersonaWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid webhook payload")
		return
	}

	var event struct {
		Data struct {
			Attributes struct {
				Name    string `json:"name"`
				Payload struct {
					Data struct {
						ID         string `json:"id"`
						Attributes struct {
							Status string `json:"status"`
						} `json:"attributes"`
					} `json:"data"`
				} `json:"payload"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &event); err != nil {
		WriteError(w, http.StatusBadRequest, "Malformed Persona webhook")
		return
	}

	inquiryID := event.Data.Attributes.Payload.Data.ID
	rawStatus := event.Data.Attributes.Payload.Data.Attributes.Status
	if inquiryID != "" && rawStatus != "" {
		normalized := international.NormalizePersonaStatus(rawStatus)
		reason := ""
		if normalized == "rejected" {
			reason = "Identity or liveness check was declined by Persona."
		}
		if err := h.kycService.HandleProviderStatusUpdate(r.Context(), "persona", inquiryID, normalized, reason); err != nil {
			log.Printf("PersonaWebhook processing error: %v", err)
			WriteError(w, http.StatusInternalServerError, "Failed to record webhook update")
			return
		}
	}

	WriteJSON(w, http.StatusOK, map[string]string{"status": "received"})
}
