package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"paysplit-backend/internal/core"
)

type DestinationsHandler struct {
	service *core.DestinationService
}

func NewDestinationsHandler(service *core.DestinationService) *DestinationsHandler {
	return &DestinationsHandler{service: service}
}

type walletPayload struct {
	Name             string  `json:"name"`
	Category         string  `json:"category"`
	TargetAmountKobo *int64  `json:"target_amount_kobo"`
	Description      *string `json:"description"`
}

func (h *DestinationsHandler) CreateWallet(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req walletPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	wallet, err := h.service.CreateWallet(r.Context(), claims.UserID, req.Name, req.Category, req.TargetAmountKobo, req.Description)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"wallet": wallet})
}

func (h *DestinationsHandler) ListWallets(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	wallets, err := h.service.ListWallets(r.Context(), claims.UserID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to fetch wallets")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"wallets": wallets})
}

func (h *DestinationsHandler) GetWallet(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	walletID := r.PathValue("id")
	wallet, err := h.service.GetWallet(r.Context(), claims.UserID, walletID)
	if err != nil {
		if errors.Is(err, core.ErrWalletNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to load wallet")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"wallet": wallet})
}

type updateWalletPayload struct {
	Name             *string `json:"name"`
	Category         *string `json:"category"`
	TargetAmountKobo *int64  `json:"target_amount_kobo"`
	ClearTarget      bool    `json:"clear_target"`
	Description      *string `json:"description"`
}

func (h *DestinationsHandler) UpdateWallet(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req updateWalletPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	wallet, err := h.service.UpdateWallet(r.Context(), claims.UserID, r.PathValue("id"), req.Name, req.Category, req.TargetAmountKobo, req.ClearTarget, req.Description)
	if err != nil {
		if errors.Is(err, core.ErrWalletNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"wallet": wallet})
}

func (h *DestinationsHandler) DeleteWallet(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	err := h.service.DeleteWallet(r.Context(), claims.UserID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, core.ErrWalletNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, core.ErrWalletHasBalance) {
			WriteError(w, http.StatusConflict, err.Error())
			return
		}
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"message": "Wallet deleted"})
}

func (h *DestinationsHandler) ListBanks(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	banks, err := h.service.ListBanks(r.Context(), claims.UserID)
	if err != nil {
		WriteError(w, http.StatusBadGateway, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"banks": banks})
}

type resolveBankRequest struct {
	AccountNumber string `json:"account_number"`
	BankCode      string `json:"bank_code"`
}

func (h *DestinationsHandler) ResolveBankAccount(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req resolveBankRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	res, err := h.service.ResolveBankAccount(r.Context(), claims.UserID, req.AccountNumber, req.BankCode)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

type beneficiaryPayload struct {
	Name          string  `json:"name"`
	Category      string  `json:"category"`
	BankCode      string  `json:"bank_code"`
	BankName      string  `json:"bank_name"`
	AccountNumber string  `json:"account_number"`
	AccountName   string  `json:"account_name"`
	Narration     *string `json:"narration"`
}

func (h *DestinationsHandler) CreateBeneficiary(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req beneficiaryPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	b, err := h.service.CreateBeneficiary(r.Context(), claims.UserID, req.Name, req.Category, req.BankCode, req.BankName, req.AccountNumber, req.AccountName, req.Narration)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"beneficiary": b})
}

func (h *DestinationsHandler) ListBeneficiaries(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	list, err := h.service.ListBeneficiaries(r.Context(), claims.UserID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to fetch beneficiaries")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"beneficiaries": list})
}

func (h *DestinationsHandler) GetBeneficiary(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	b, err := h.service.GetBeneficiary(r.Context(), claims.UserID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, core.ErrBeneficiaryNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to load beneficiary")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"beneficiary": b})
}

type updateBeneficiaryPayload struct {
	Name          *string `json:"name"`
	Category      *string `json:"category"`
	BankCode      *string `json:"bank_code"`
	BankName      *string `json:"bank_name"`
	AccountNumber *string `json:"account_number"`
	Narration     *string `json:"narration"`
}

func (h *DestinationsHandler) UpdateBeneficiary(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req updateBeneficiaryPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	b, err := h.service.UpdateBeneficiary(r.Context(), claims.UserID, r.PathValue("id"), req.Name, req.Category, req.BankCode, req.BankName, req.AccountNumber, req.Narration)
	if err != nil {
		if errors.Is(err, core.ErrBeneficiaryNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"beneficiary": b})
}

func (h *DestinationsHandler) DeleteBeneficiary(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	err := h.service.DeleteBeneficiary(r.Context(), claims.UserID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, core.ErrBeneficiaryNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"message": "Beneficiary removed"})
}
