package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"paysplit-backend/internal/core"
)

type LedgerHandler struct {
	ledger     *core.LedgerService
	dest       *core.DestinationService
	kyc        *core.KycService
	rules      *core.RuleService
	cronSecret string
}

func NewLedgerHandler(ledger *core.LedgerService, dest *core.DestinationService, kyc *core.KycService, rules *core.RuleService, cronSecret string) *LedgerHandler {
	return &LedgerHandler{ledger: ledger, dest: dest, kyc: kyc, rules: rules, cronSecret: cronSecret}
}

func (h *LedgerHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	summary, err := h.ledger.GetDashboard(r.Context(), claims.UserID, h.dest, h.kyc)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to load dashboard")
		return
	}
	WriteJSON(w, http.StatusOK, summary)
}

func (h *LedgerHandler) PreviewSplit(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	plan, err := h.ledger.PreviewRunNow(r.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, core.ErrSalaryAccountMissing) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to preview split")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"preview": plan})
}

func (h *LedgerHandler) RunNow(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	idemKey := r.Header.Get("Idempotency-Key")
	execResult, err := h.ledger.ExecuteRunNow(r.Context(), claims.UserID, idemKey)
	if err != nil {
		if errors.Is(err, core.ErrInsufficientFunds) || errors.Is(err, core.ErrSalaryAccountMissing) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, core.ErrKycNotApproved) {
			WriteError(w, http.StatusForbidden, err.Error())
			return
		}
		log.Printf("RunNow error: %v", err)
		WriteError(w, http.StatusInternalServerError, "Failed to execute split")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"execution": execResult})
}

func (h *LedgerHandler) ListSplits(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	list, err := h.ledger.ListSplitExecutions(r.Context(), claims.UserID, 50)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to fetch split history")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"executions": list})
}

func (h *LedgerHandler) GetSplit(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	ex, err := h.ledger.GetSplitExecution(r.Context(), claims.UserID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, core.ErrCycleNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to load split execution")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"execution": ex})
}

type moveWalletRequest struct {
	AmountKobo int64 `json:"amount_kobo"`
}

func (h *LedgerHandler) MoveWalletToSalary(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req moveWalletRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	idemKey := r.Header.Get("Idempotency-Key")
	walletBal, salaryBal, err := h.ledger.MoveWalletToSalary(r.Context(), claims.UserID, r.PathValue("id"), req.AmountKobo, idemKey)
	if err != nil {
		if errors.Is(err, core.ErrWalletNotFound) {
			WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, core.ErrKycNotApproved) {
			WriteError(w, http.StatusForbidden, err.Error())
			return
		}
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"message":             "Funds moved to your salary account",
		"wallet_balance_kobo": walletBal,
		"salary_balance_kobo": salaryBal,
	})
}

func (h *LedgerHandler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	var fromPtr, toPtr *time.Time
	if f := q.Get("from"); f != "" {
		if t, err := time.Parse("2006-01-02", f); err == nil {
			fromPtr = &t
		}
	}
	if to := q.Get("to"); to != "" {
		if t, err := time.Parse("2006-01-02", to); err == nil {
			end := t.Add(24*time.Hour - time.Second)
			toPtr = &end
		}
	}

	list, total, err := h.ledger.ListTransactions(r.Context(), claims.UserID, core.TxFilter{
		Category:      q.Get("category"),
		Status:        q.Get("status"),
		DestinationID: q.Get("destination_id"),
		Search:        q.Get("q"),
		From:          fromPtr,
		To:            toPtr,
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to load transactions")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"transactions": list, "total": total})
}

func (h *LedgerHandler) GetTransaction(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	tx, err := h.ledger.GetTransactionDetail(r.Context(), claims.UserID, r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"transaction": tx})
}

func (h *LedgerHandler) DownloadReceiptPDF(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	data, filename, err := h.ledger.GenerateTransactionReceiptPDF(r.Context(), claims.UserID, r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *LedgerHandler) DownloadStatementCSV(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	fromPtr, toPtr := parseDateRange(r)
	data, filename, err := h.ledger.GenerateStatementCSV(r.Context(), claims.UserID, fromPtr, toPtr)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to generate CSV statement")
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *LedgerHandler) DownloadStatementPDF(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	fromPtr, toPtr := parseDateRange(r)
	data, filename, err := h.ledger.GenerateStatementPDF(r.Context(), claims.UserID, fromPtr, toPtr)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to generate PDF statement")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *LedgerHandler) ReconcileTransfer(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	status, err := h.ledger.ReconcileOrRetryTransfer(r.Context(), claims.UserID, r.PathValue("id"), false)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": status})
}

func (h *LedgerHandler) RetryTransfer(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	status, err := h.ledger.ReconcileOrRetryTransfer(r.Context(), claims.UserID, r.PathValue("id"), true)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": status})
}

func (h *LedgerHandler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	items, err := h.ledger.ListNotifications(r.Context(), claims.UserID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to load notifications")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"notifications": items})
}

func (h *LedgerHandler) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if err := h.ledger.MarkNotificationRead(r.Context(), claims.UserID, r.PathValue("id")); err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to update notification")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *LedgerHandler) ExportUserData(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	bundle, err := h.ledger.ExportUserData(r.Context(), claims.UserID, h.dest, h.rules)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to export user data")
		return
	}
	WriteJSON(w, http.StatusOK, bundle)
}

func (h *LedgerHandler) PaystackWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "Failed to read request body")
		return
	}
	sig := r.Header.Get("x-paystack-signature")
	if err := h.ledger.HandlePaystackWebhook(r.Context(), raw, sig); err != nil {
		if errors.Is(err, core.ErrInvalidWebhookSig) {
			WriteError(w, http.StatusUnauthorized, err.Error())
			return
		}
		log.Printf("PaystackWebhook error: %v", err)
		WriteError(w, http.StatusInternalServerError, "Webhook processing failed")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *LedgerHandler) CronReconcile(w http.ResponseWriter, r *http.Request) {
	if h.cronSecret != "" && r.Header.Get("X-Cron-Secret") != h.cronSecret {
		WriteError(w, http.StatusUnauthorized, "Invalid cron secret")
		return
	}
	reconciled, reminded, statementsSent, err := h.ledger.ReconcilePendingAndNotifyUpcoming(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Cron job failed")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{
		"reconciled":      reconciled,
		"reminded":        reminded,
		"statements_sent": statementsSent,
	})
}

func parseDateRange(r *http.Request) (*time.Time, *time.Time) {
	q := r.URL.Query()
	var fromPtr, toPtr *time.Time
	if f := q.Get("from"); f != "" {
		if t, err := time.Parse("2006-01-02", f); err == nil {
			fromPtr = &t
		}
	}
	if to := q.Get("to"); to != "" {
		if t, err := time.Parse("2006-01-02", to); err == nil {
			end := t.Add(24*time.Hour - time.Second)
			toPtr = &end
		}
	}
	return fromPtr, toPtr
}
