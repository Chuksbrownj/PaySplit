package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"paysplit-backend/internal/core"
)

type RulesHandler struct {
	service *core.RuleService
}

func NewRulesHandler(service *core.RuleService) *RulesHandler {
	return &RulesHandler{service: service}
}

type createRuleRequest struct {
	Name            string `json:"name"`
	DestinationType string `json:"destination_type"`
	DestinationID   string `json:"destination_id"`
	RuleType        string `json:"rule_type"`
	FixedAmountKobo *int64 `json:"fixed_amount_kobo"`
	PercentageBps   *int   `json:"percentage_bps"`
	Priority        int    `json:"priority"`
	Status          string `json:"status"`
}

func (h *RulesHandler) CreateRule(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req createRuleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	rule, err := h.service.CreateRule(r.Context(), claims.UserID, core.RuleInput{
		Name:            req.Name,
		DestinationType: req.DestinationType,
		DestinationID:   req.DestinationID,
		RuleType:        req.RuleType,
		FixedAmountKobo: req.FixedAmountKobo,
		PercentageBps:   req.PercentageBps,
		Priority:        req.Priority,
		Status:          req.Status,
	})
	if err != nil {
		if errors.Is(err, core.ErrRuleAlreadyExists) || errors.Is(err, core.ErrPriorityAlreadyUsed) {
			WriteError(w, http.StatusConflict, err.Error())
			return
		}
		if errors.Is(err, core.ErrRuleKycRequired) {
			WriteError(w, http.StatusForbidden, err.Error())
			return
		}
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"rule": rule})
}

func (h *RulesHandler) ListRules(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	statusFilter := r.URL.Query().Get("status")
	rules, err := h.service.ListRules(r.Context(), claims.UserID, statusFilter)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to fetch split rules")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (h *RulesHandler) GetRule(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	rule, err := h.service.GetRule(r.Context(), claims.UserID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, core.ErrRuleNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to load split rule")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

type updateRuleRequest struct {
	Name            *string `json:"name"`
	RuleType        *string `json:"rule_type"`
	FixedAmountKobo *int64  `json:"fixed_amount_kobo"`
	PercentageBps   *int    `json:"percentage_bps"`
	Priority        *int    `json:"priority"`
	Status          *string `json:"status"`
}

func (h *RulesHandler) UpdateRule(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req updateRuleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	rule, err := h.service.UpdateRule(r.Context(), claims.UserID, r.PathValue("id"), req.Name, req.RuleType, req.FixedAmountKobo, req.PercentageBps, req.Priority, req.Status)
	if err != nil {
		if errors.Is(err, core.ErrRuleNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, core.ErrPriorityAlreadyUsed) {
			WriteError(w, http.StatusConflict, err.Error())
			return
		}
		if errors.Is(err, core.ErrRuleKycRequired) {
			WriteError(w, http.StatusForbidden, err.Error())
			return
		}
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

func (h *RulesHandler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	err := h.service.DeleteRule(r.Context(), claims.UserID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, core.ErrRuleNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to delete rule")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"message": "Split rule deleted"})
}
