package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"paysplit-backend/internal/core"
)

type AdminHandler struct {
	admin *core.AdminService
}

func NewAdminHandler(admin *core.AdminService) *AdminHandler {
	return &AdminHandler{admin: admin}
}

func (h *AdminHandler) Overview(w http.ResponseWriter, r *http.Request) {
	ov, err := h.admin.GetOverview(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to load admin overview")
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.admin.ListUsers(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to list users")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (h *AdminHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	detail, err := h.admin.GetUserDetail(r.Context(), r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, "User not found")
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

func (h *AdminHandler) ListSalaryTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.admin.ListSalaryTransactions(r.Context(), q.Get("q"), q.Get("status"), false)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to load salary transactions")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"salary_transactions": list})
}

type adminPayInRequest struct {
	UserID     string `json:"user_id"`
	AmountKobo int64  `json:"amount_kobo"`
}

func (h *AdminHandler) InitiatePayIn(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req adminPayInRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	execResult, err := h.admin.InitiateTestPayIn(r.Context(), claims.UserID, req.UserID, req.AmountKobo)
	if err != nil {
		if errors.Is(err, core.ErrUserIneligibleForPayIn) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"execution": execResult})
}

func (h *AdminHandler) ListTestRuns(w http.ResponseWriter, r *http.Request) {
	list, err := h.admin.ListSalaryTransactions(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("status"), true)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to load admin test runs")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"runs": list})
}

func (h *AdminHandler) GetTestRun(w http.ResponseWriter, r *http.Request) {
	ex, err := h.admin.GetAdminRun(r.Context(), r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"execution": ex})
}

func (h *AdminHandler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	logs, err := h.admin.ListAuditLogs(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to load audit logs")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"audit_logs": logs})
}
