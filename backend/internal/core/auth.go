package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrEmailAlreadyExists     = errors.New("an account with this email already exists")
	ErrInvalidCredentials     = errors.New("invalid email or password")
	ErrEmailNotVerified       = errors.New("please verify your email address before logging in")
	ErrInvalidVerifyCode      = errors.New("invalid or expired verification code")
	ErrInvalidResetCode       = errors.New("invalid or expired password reset code")
	ErrVerificationRateLimit  = errors.New("please wait at least 60 seconds before requesting another code")
	ErrWeakPassword           = errors.New("password must be at least 8 characters and include uppercase, lowercase, and a number")
	ErrInvalidPhoneNumber     = errors.New("please enter a valid phone number for the selected country")
	ErrInvalidPayDay          = errors.New("expected salary day must be between 1 and 31")
	ErrAlreadyVerified        = errors.New("email is already verified")
)

var (
	ngPhoneRegex   = regexp.MustCompile(`^(?:\+?234|0)[789][01]\d{8}$`)
	intlPhoneRegex = regexp.MustCompile(`^\+?[1-9]\d{6,14}$`)
	emailRegex     = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

// NotificationPreferences stores optional user email notification toggles (FR-24).
type NotificationPreferences struct {
	EmailSalaryReceived bool `json:"email_salary_received"`
	EmailSplitReceipt   bool `json:"email_split_receipt"`
	EmailTransferFailed bool `json:"email_transfer_failed"`
	EmailMonthlySummary bool `json:"email_monthly_summary"`
}

// UserProfile represents the authenticated user's profile returned by the API.
type UserProfile struct {
	ID                      string                  `json:"id"`
	Email                   string                  `json:"email"`
	FirstName               string                  `json:"first_name"`
	LastName                string                  `json:"last_name"`
	PhoneNumber             *string                 `json:"phone_number"`
	CountryCode             string                  `json:"country_code"`
	Role                    string                  `json:"role"`
	EmailVerified           bool                    `json:"email_verified"`
	KycStatus               string                  `json:"kyc_status"`
	PayDayOfMonth           int                     `json:"pay_day_of_month"`
	Timezone                string                  `json:"timezone"`
	NotificationPreferences NotificationPreferences `json:"notification_preferences"`
	CreatedAt               time.Time               `json:"created_at"`
}

// Claims defines the JWT payload signed by the Go backend.
type Claims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// ProfileUpdateInput holds editable profile fields for onboarding (FR-03) and settings (FR-25).
type ProfileUpdateInput struct {
	FirstName     *string
	LastName      *string
	CountryCode   *string
	PhoneNumber   *string
	PayDayOfMonth *int
	Timezone      *string
}

type AuthService struct {
	pool      *pgxpool.Pool
	jwtSecret string
}

func NewAuthService(pool *pgxpool.Pool, jwtSecret string) *AuthService {
	return &AuthService{pool: pool, jwtSecret: jwtSecret}
}

func ValidateEmail(email string) bool {
	return emailRegex.MatchString(strings.TrimSpace(email))
}

// ValidatePassword enforces FR-01 password policy: >=8 chars, upper, lower, digit.
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return ErrWeakPassword
	}
	var hasUpper, hasLower, hasDigit bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return ErrWeakPassword
	}
	return nil
}

func ValidatePhoneForCountry(countryCode, phone string) (string, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(phone), " ", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if cc == "NG" {
		if !ngPhoneRegex.MatchString(cleaned) {
			return "", ErrInvalidPhoneNumber
		}
		if strings.HasPrefix(cleaned, "0") {
			cleaned = "+234" + cleaned[1:]
		} else if strings.HasPrefix(cleaned, "234") {
			cleaned = "+" + cleaned
		}
		return cleaned, nil
	}
	if !intlPhoneRegex.MatchString(cleaned) {
		return "", ErrInvalidPhoneNumber
	}
	if !strings.HasPrefix(cleaned, "+") {
		cleaned = "+" + cleaned
	}
	return cleaned, nil
}

func generateSixDigitCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()+100000), nil
}

func defaultPrefs() NotificationPreferences {
	return NotificationPreferences{
		EmailSalaryReceived: true,
		EmailSplitReceipt:   true,
		EmailTransferFailed: true,
		EmailMonthlySummary: true,
	}
}

func decodePrefs(raw []byte) NotificationPreferences {
	prefs := defaultPrefs()
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &prefs)
	}
	return prefs
}

func (s *AuthService) Register(ctx context.Context, firstName, lastName, email, password string) (string, string, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if !ValidateEmail(cleanEmail) {
		return "", "", errors.New("please enter a valid email address")
	}
	if err := ValidatePassword(password); err != nil {
		return "", "", err
	}

	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", "", fmt.Errorf("failed to hash password: %w", err)
	}

	code, err := generateSixDigitCode()
	if err != nil {
		return "", "", fmt.Errorf("failed to generate verification code: %w", err)
	}
	now := time.Now().UTC()
	expiresAt := now.Add(15 * time.Minute)

	var userID string
	query := `
		INSERT INTO public.profiles (
			email, password_hash, first_name, last_name,
			verification_code, verification_expires_at, verification_last_sent_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`
	err = s.pool.QueryRow(ctx, query,
		cleanEmail,
		string(hashedBytes),
		strings.TrimSpace(firstName),
		strings.TrimSpace(lastName),
		code,
		expiresAt,
		now,
	).Scan(&userID)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", "", ErrEmailAlreadyExists
		}
		return "", "", fmt.Errorf("failed to create user: %w", err)
	}

	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id) VALUES ($1, 'USER_REGISTERED', 'profile', $1)`,
		userID,
	)

	return userID, code, nil
}

func (s *AuthService) ResendVerification(ctx context.Context, email string) (string, string, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	var userID string
	var emailVerified bool
	var lastSent *time.Time

	err := s.pool.QueryRow(ctx, `
		SELECT id, email_verified, verification_last_sent_at
		FROM public.profiles
		WHERE email = $1
	`, cleanEmail).Scan(&userID, &emailVerified, &lastSent)
	if errors.Is(err, pgx.ErrNoRows) {
		// Return silently without exposing account existence
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if emailVerified {
		return "", "", ErrAlreadyVerified
	}
	if lastSent != nil && time.Since(*lastSent) < 60*time.Second {
		return "", "", ErrVerificationRateLimit
	}

	code, err := generateSixDigitCode()
	if err != nil {
		return "", "", err
	}
	now := time.Now().UTC()
	_, err = s.pool.Exec(ctx, `
		UPDATE public.profiles
		SET verification_code = $1, verification_expires_at = $2, verification_last_sent_at = $3, updated_at = NOW()
		WHERE id = $4
	`, code, now.Add(15*time.Minute), now, userID)
	if err != nil {
		return "", "", err
	}

	return userID, code, nil
}

func (s *AuthService) VerifyEmail(ctx context.Context, email, code string) (string, UserProfile, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))

	var user UserProfile
	var storedCode *string
	var expiresAt *time.Time
	var prefsRaw []byte

	query := `
		SELECT id, email, first_name, last_name, phone_number, country_code, role,
		       email_verified, kyc_status, pay_day_of_month, timezone,
		       notification_preferences, created_at, verification_code, verification_expires_at
		FROM public.profiles
		WHERE email = $1
	`
	err := s.pool.QueryRow(ctx, query, cleanEmail).Scan(
		&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.PhoneNumber,
		&user.CountryCode, &user.Role, &user.EmailVerified, &user.KycStatus,
		&user.PayDayOfMonth, &user.Timezone, &prefsRaw, &user.CreatedAt,
		&storedCode, &expiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", UserProfile{}, ErrInvalidVerifyCode
	}
	if err != nil {
		return "", UserProfile{}, err
	}
	user.NotificationPreferences = decodePrefs(prefsRaw)

	if storedCode == nil || expiresAt == nil || *storedCode != strings.TrimSpace(code) || time.Now().UTC().After(*expiresAt) {
		return "", UserProfile{}, ErrInvalidVerifyCode
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE public.profiles
		SET email_verified = TRUE, verification_code = NULL, verification_expires_at = NULL, updated_at = NOW()
		WHERE id = $1
	`, user.ID)
	if err != nil {
		return "", UserProfile{}, err
	}

	user.EmailVerified = true
	token, err := s.GenerateToken(user.ID, user.Email, user.Role)
	if err != nil {
		return "", UserProfile{}, err
	}

	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id) VALUES ($1, 'EMAIL_VERIFIED', 'profile', $1)`,
		user.ID,
	)

	return token, user, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (string, UserProfile, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))

	var user UserProfile
	var passwordHash string
	var prefsRaw []byte

	query := `
		SELECT id, email, password_hash, first_name, last_name, phone_number, country_code,
		       role, email_verified, kyc_status, pay_day_of_month, timezone, notification_preferences, created_at
		FROM public.profiles
		WHERE email = $1
	`
	err := s.pool.QueryRow(ctx, query, cleanEmail).Scan(
		&user.ID, &user.Email, &passwordHash, &user.FirstName, &user.LastName,
		&user.PhoneNumber, &user.CountryCode, &user.Role, &user.EmailVerified,
		&user.KycStatus, &user.PayDayOfMonth, &user.Timezone, &prefsRaw, &user.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", UserProfile{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", UserProfile{}, err
	}
	user.NotificationPreferences = decodePrefs(prefsRaw)

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)); err != nil {
		return "", UserProfile{}, ErrInvalidCredentials
	}

	if !user.EmailVerified {
		return "", UserProfile{}, ErrEmailNotVerified
	}

	token, err := s.GenerateToken(user.ID, user.Email, user.Role)
	if err != nil {
		return "", UserProfile{}, err
	}

	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id) VALUES ($1, 'USER_LOGGED_IN', 'profile', $1)`,
		user.ID,
	)
	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.notifications (user_id, title, message, type) VALUES ($1, 'New sign-in detected', 'Your PaySplit account was just signed into. If this was not you, reset your password immediately.', 'security')`,
		user.ID,
	)

	return token, user, nil
}

func (s *AuthService) RequestPasswordReset(ctx context.Context, email string) (string, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	var userID string
	err := s.pool.QueryRow(ctx, `SELECT id FROM public.profiles WHERE email = $1`, cleanEmail).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	code, err := generateSixDigitCode()
	if err != nil {
		return "", err
	}
	expiresAt := time.Now().UTC().Add(15 * time.Minute)
	_, err = s.pool.Exec(ctx, `
		UPDATE public.profiles
		SET reset_code = $1, reset_expires_at = $2, updated_at = NOW()
		WHERE id = $3
	`, code, expiresAt, userID)
	if err != nil {
		return "", err
	}

	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id) VALUES ($1, 'PASSWORD_RESET_REQUESTED', 'profile', $1)`,
		userID,
	)
	return code, nil
}

func (s *AuthService) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	cleanEmail := strings.ToLower(strings.TrimSpace(email))

	var userID string
	var storedCode *string
	var expiresAt *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id, reset_code, reset_expires_at
		FROM public.profiles
		WHERE email = $1
	`, cleanEmail).Scan(&userID, &storedCode, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidResetCode
	}
	if err != nil {
		return err
	}

	if storedCode == nil || expiresAt == nil || *storedCode != strings.TrimSpace(code) || time.Now().UTC().After(*expiresAt) {
		return ErrInvalidResetCode
	}

	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE public.profiles
		SET password_hash = $1, reset_code = NULL, reset_expires_at = NULL, updated_at = NOW()
		WHERE id = $2
	`, string(hashedBytes), userID)
	if err != nil {
		return err
	}

	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id) VALUES ($1, 'PASSWORD_RESET_COMPLETED', 'profile', $1)`,
		userID,
	)
	return nil
}

func (s *AuthService) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	var passwordHash string
	err := s.pool.QueryRow(ctx, `SELECT password_hash FROM public.profiles WHERE id = $1`, userID).Scan(&passwordHash)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(currentPassword)); err != nil {
		return errors.New("current password is incorrect")
	}

	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE public.profiles
		SET password_hash = $1, updated_at = NOW()
		WHERE id = $2
	`, string(hashedBytes), userID)
	if err != nil {
		return err
	}

	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id) VALUES ($1, 'PASSWORD_CHANGED', 'profile', $1)`,
		userID,
	)
	return nil
}

func (s *AuthService) GetProfileByID(ctx context.Context, userID string) (UserProfile, error) {
	var user UserProfile
	var prefsRaw []byte
	query := `
		SELECT id, email, first_name, last_name, phone_number, country_code,
		       role, email_verified, kyc_status, pay_day_of_month, timezone, notification_preferences, created_at
		FROM public.profiles
		WHERE id = $1
	`
	err := s.pool.QueryRow(ctx, query, userID).Scan(
		&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.PhoneNumber,
		&user.CountryCode, &user.Role, &user.EmailVerified, &user.KycStatus,
		&user.PayDayOfMonth, &user.Timezone, &prefsRaw, &user.CreatedAt,
	)
	if err == nil {
		user.NotificationPreferences = decodePrefs(prefsRaw)
	}
	return user, err
}

func (s *AuthService) UpdateProfile(ctx context.Context, userID string, input ProfileUpdateInput) (UserProfile, error) {
	current, err := s.GetProfileByID(ctx, userID)
	if err != nil {
		return UserProfile{}, err
	}

	firstName := current.FirstName
	if input.FirstName != nil && strings.TrimSpace(*input.FirstName) != "" {
		firstName = strings.TrimSpace(*input.FirstName)
	}
	lastName := current.LastName
	if input.LastName != nil && strings.TrimSpace(*input.LastName) != "" {
		lastName = strings.TrimSpace(*input.LastName)
	}
	countryCode := current.CountryCode
	if input.CountryCode != nil && strings.TrimSpace(*input.CountryCode) != "" {
		countryCode = strings.ToUpper(strings.TrimSpace(*input.CountryCode))
	}

	phoneNumber := current.PhoneNumber
	if input.PhoneNumber != nil {
		formatted, err := ValidatePhoneForCountry(countryCode, *input.PhoneNumber)
		if err != nil {
			return UserProfile{}, err
		}
		phoneNumber = &formatted
	} else if input.CountryCode != nil && current.PhoneNumber != nil {
		formatted, err := ValidatePhoneForCountry(countryCode, *current.PhoneNumber)
		if err != nil {
			return UserProfile{}, err
		}
		phoneNumber = &formatted
	}

	payDay := current.PayDayOfMonth
	if input.PayDayOfMonth != nil {
		if *input.PayDayOfMonth < 1 || *input.PayDayOfMonth > 31 {
			return UserProfile{}, ErrInvalidPayDay
		}
		payDay = *input.PayDayOfMonth
	}

	timezone := current.Timezone
	if input.Timezone != nil && strings.TrimSpace(*input.Timezone) != "" {
		if _, err := time.LoadLocation(strings.TrimSpace(*input.Timezone)); err != nil {
			return UserProfile{}, errors.New("invalid IANA timezone")
		}
		timezone = strings.TrimSpace(*input.Timezone)
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE public.profiles
		SET first_name = $1, last_name = $2, country_code = $3, phone_number = $4,
		    pay_day_of_month = $5, timezone = $6, updated_at = NOW()
		WHERE id = $7
	`, firstName, lastName, countryCode, phoneNumber, payDay, timezone, userID)
	if err != nil {
		return UserProfile{}, err
	}

	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id) VALUES ($1, 'PROFILE_UPDATED', 'profile', $1)`,
		userID,
	)

	return s.GetProfileByID(ctx, userID)
}

func (s *AuthService) UpdateNotificationPreferences(ctx context.Context, userID string, prefs NotificationPreferences) (UserProfile, error) {
	raw, err := json.Marshal(prefs)
	if err != nil {
		return UserProfile{}, err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE public.profiles
		SET notification_preferences = $1, updated_at = NOW()
		WHERE id = $2
	`, raw, userID)
	if err != nil {
		return UserProfile{}, err
	}

	_, _ = s.pool.Exec(ctx,
		`INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id) VALUES ($1, 'NOTIFICATION_PREFS_UPDATED', 'profile', $1)`,
		userID,
	)
	return s.GetProfileByID(ctx, userID)
}

func (s *AuthService) GenerateToken(userID, email, role string) (string, error) {
	claims := Claims{
		UserID: userID,
		Email:  email,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().UTC().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.jwtSecret))
}

func (s *AuthService) ParseToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(s.jwtSecret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
