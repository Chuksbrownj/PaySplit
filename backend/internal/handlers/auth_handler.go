package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"paysplit-backend/internal/core"
	"paysplit-backend/internal/ports"
)

type AuthHandler struct {
	authService *core.AuthService
	emails      ports.EmailProvider
}

func NewAuthHandler(authService *core.AuthService, emails ports.EmailProvider) *AuthHandler {
	return &AuthHandler{authService: authService, emails: emails}
}

type registerRequest struct {
	FirstName       string `json:"first_name"`
	LastName        string `json:"last_name"`
	Email           string `json:"email"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirm_password"`
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	if strings.TrimSpace(req.FirstName) == "" || strings.TrimSpace(req.LastName) == "" {
		WriteError(w, http.StatusBadRequest, "First name and last name are required")
		return
	}
	if !core.ValidateEmail(req.Email) {
		WriteError(w, http.StatusBadRequest, "Please enter a valid email address")
		return
	}
	if err := core.ValidatePassword(req.Password); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Password != req.ConfirmPassword {
		WriteError(w, http.StatusBadRequest, "Password and confirm password do not match")
		return
	}

	cleanEmail := strings.ToLower(strings.TrimSpace(req.Email))
	userID, code, err := h.authService.Register(r.Context(), req.FirstName, req.LastName, cleanEmail, req.Password)
	if err != nil {
		if errors.Is(err, core.ErrEmailAlreadyExists) {
			WriteError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("Register error: %v", err)
		WriteError(w, http.StatusInternalServerError, "Could not complete registration")
		return
	}

	log.Printf("[EMAIL VERIFICATION] Code for %s is: %s", cleanEmail, code)
	if h.emails != nil {
		_ = h.emails.SendEmail(r.Context(), cleanEmail, "Verify your PaySplit email",
			fmt.Sprintf("<p>Welcome to PaySplit, %s!</p><p>Your 6-digit verification code is: <strong>%s</strong></p><p>This code expires in 15 minutes.</p>", req.FirstName, code))
	}

	WriteJSON(w, http.StatusCreated, map[string]any{
		"message": "Registration successful. Please verify your email using the 6-digit code.",
		"user_id": userID,
		"email":   cleanEmail,
	})
}

type resendVerificationRequest struct {
	Email string `json:"email"`
}

func (h *AuthHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	var req resendVerificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	if !core.ValidateEmail(req.Email) {
		WriteError(w, http.StatusBadRequest, "Please enter a valid email address")
		return
	}

	cleanEmail := strings.ToLower(strings.TrimSpace(req.Email))
	_, code, err := h.authService.ResendVerification(r.Context(), cleanEmail)
	if err != nil {
		if errors.Is(err, core.ErrVerificationRateLimit) {
			WriteError(w, http.StatusTooManyRequests, err.Error())
			return
		}
		if errors.Is(err, core.ErrAlreadyVerified) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("ResendVerification error: %v", err)
		WriteError(w, http.StatusInternalServerError, "Could not resend verification code")
		return
	}

	if code != "" {
		log.Printf("[EMAIL VERIFICATION RESEND] Code for %s is: %s", cleanEmail, code)
		if h.emails != nil {
			_ = h.emails.SendEmail(r.Context(), cleanEmail, "Your new PaySplit verification code",
				fmt.Sprintf("<p>Your new 6-digit verification code is: <strong>%s</strong></p><p>This code expires in 15 minutes.</p>", code))
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"message": "If an unverified account matches that email, a new verification code has been sent.",
	})
}

type verifyEmailRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req verifyEmailRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	token, user, err := h.authService.VerifyEmail(r.Context(), req.Email, req.Code)
	if err != nil {
		if errors.Is(err, core.ErrInvalidVerifyCode) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("VerifyEmail error: %v", err)
		WriteError(w, http.StatusInternalServerError, "Failed to verify email")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Email verified successfully",
		"token":   token,
		"user":    user,
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	token, user, err := h.authService.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, core.ErrInvalidCredentials) {
			WriteError(w, http.StatusUnauthorized, err.Error())
			return
		}
		if errors.Is(err, core.ErrEmailNotVerified) {
			WriteError(w, http.StatusForbidden, err.Error())
			return
		}
		log.Printf("Login error: %v", err)
		WriteError(w, http.StatusInternalServerError, "Login failed")
		return
	}

	if h.emails != nil {
		_ = h.emails.SendEmail(
			r.Context(),
			user.Email,
			"New Sign-In to Your PaySplit Account",
			fmt.Sprintf(
				`<p>Hi %s,</p><p>A new sign-in to your PaySplit account was detected at <strong>%s UTC</strong>.</p><p>If this was not you, reset your password immediately.</p>`,
				user.FirstName,
				time.Now().UTC().Format("02 Jan 2006, 15:04"),
			),
		)
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  user,
	})
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	if !core.ValidateEmail(req.Email) {
		WriteError(w, http.StatusBadRequest, "Please enter a valid email address")
		return
	}

	cleanEmail := strings.ToLower(strings.TrimSpace(req.Email))
	code, err := h.authService.RequestPasswordReset(r.Context(), cleanEmail)
	if err != nil {
		log.Printf("ForgotPassword error: %v", err)
		WriteError(w, http.StatusInternalServerError, "Could not process password reset request")
		return
	}
	if code != "" {
		log.Printf("[PASSWORD RESET] Code for %s is: %s", cleanEmail, code)
		if h.emails != nil {
			_ = h.emails.SendEmail(r.Context(), cleanEmail, "PaySplit Password Reset Code",
				fmt.Sprintf("<p>Your 6-digit password reset code is: <strong>%s</strong></p><p>This code expires in 15 minutes.</p>", code))
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"message": "If an account exists for that email, a 6-digit password reset code has been sent.",
	})
}

type resetPasswordRequest struct {
	Email           string `json:"email"`
	Code            string `json:"code"`
	NewPassword     string `json:"new_password"`
	ConfirmPassword string `json:"confirm_password"`
}

func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	if req.NewPassword != req.ConfirmPassword {
		WriteError(w, http.StatusBadRequest, "New password and confirm password do not match")
		return
	}

	err := h.authService.ResetPassword(r.Context(), req.Email, req.Code, req.NewPassword)
	if err != nil {
		if errors.Is(err, core.ErrInvalidResetCode) || errors.Is(err, core.ErrWeakPassword) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("ResetPassword error: %v", err)
		WriteError(w, http.StatusInternalServerError, "Failed to reset password")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Password reset successfully. You can now sign in with your new password.",
	})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	ConfirmPassword string `json:"confirm_password"`
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req changePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}
	if req.NewPassword != req.ConfirmPassword {
		WriteError(w, http.StatusBadRequest, "New password and confirm password do not match")
		return
	}

	if err := h.authService.ChangePassword(r.Context(), claims.UserID, req.CurrentPassword, req.NewPassword); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Password updated successfully",
	})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	user, err := h.authService.GetProfileByID(r.Context(), claims.UserID)
	if err != nil {
		WriteError(w, http.StatusNotFound, "User profile not found")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{"user": user})
}

type updateProfileRequest struct {
	FirstName     *string `json:"first_name"`
	LastName      *string `json:"last_name"`
	CountryCode   *string `json:"country_code"`
	PhoneNumber   *string `json:"phone_number"`
	PayDayOfMonth *int    `json:"pay_day_of_month"`
	Timezone      *string `json:"timezone"`
}

func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req updateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	user, err := h.authService.UpdateProfile(r.Context(), claims.UserID, core.ProfileUpdateInput{
		FirstName:     req.FirstName,
		LastName:      req.LastName,
		CountryCode:   req.CountryCode,
		PhoneNumber:   req.PhoneNumber,
		PayDayOfMonth: req.PayDayOfMonth,
		Timezone:      req.Timezone,
	})
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Profile updated successfully",
		"user":    user,
	})
}

func (h *AuthHandler) UpdateNotifications(w http.ResponseWriter, r *http.Request) {
	claims, ok := GetUserClaims(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var prefs core.NotificationPreferences
	if err := json.NewDecoder(r.Body).Decode(&prefs); err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid JSON request body")
		return
	}

	user, err := h.authService.UpdateNotificationPreferences(r.Context(), claims.UserID, prefs)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to update notification preferences")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Notification preferences updated",
		"user":    user,
	})
}
