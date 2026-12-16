package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrRuleNotFound           = errors.New("split rule not found")
	ErrRuleAlreadyExists      = errors.New("this destination already has a split rule; reconfigure the existing rule instead")
	ErrRuleKycRequired        = errors.New("identity verification (KYC) must be approved before activating a split rule")
	ErrPercentageOverAllocate = errors.New("total active percentage rules cannot exceed 100%")
	ErrPriorityAlreadyUsed    = errors.New("that priority is already assigned to another split rule")
)

type SplitRule struct {
	ID                 string    `json:"id"`
	UserID             string    `json:"user_id"`
	Name               string    `json:"name"`
	DestinationType    string    `json:"destination_type"`
	TargetAccountID    *string   `json:"target_account_id,omitempty"`
	BeneficiaryID      *string   `json:"beneficiary_id,omitempty"`
	DestinationLabel   string    `json:"destination_label"`
	DestinationCat     string    `json:"destination_category"`
	RuleType           string    `json:"rule_type"`
	FixedAmountKobo    *int64    `json:"fixed_amount_kobo,omitempty"`
	PercentageBps      *int      `json:"percentage_bps,omitempty"`
	Priority           int       `json:"priority"`
	Status             string    `json:"status"`
	IsActive           bool      `json:"is_active"`
	CreatedAt          time.Time `json:"created_at"`
}

type RuleInput struct {
	Name            string
	DestinationType string
	DestinationID   string
	RuleType        string
	FixedAmountKobo *int64
	PercentageBps   *int
	Priority        int
	Status          string
}

type RuleService struct {
	pool *pgxpool.Pool
	auth *AuthService
}

func NewRuleService(pool *pgxpool.Pool, auth *AuthService) *RuleService {
	return &RuleService{pool: pool, auth: auth}
}

func (s *RuleService) CreateRule(ctx context.Context, userID string, input RuleInput) (SplitRule, error) {
	if err := s.validateRuleInput(input); err != nil {
		return SplitRule{}, err
	}

	status := strings.ToLower(strings.TrimSpace(input.Status))
	if status == "" {
		status = "draft"
	}
	if status != "draft" && status != "active" && status != "paused" {
		return SplitRule{}, errors.New("status must be draft, active, or paused")
	}

	if status == "active" {
		profile, err := s.auth.GetProfileByID(ctx, userID)
		if err != nil {
			return SplitRule{}, err
		}
		if profile.KycStatus != "approved" {
			return SplitRule{}, ErrRuleKycRequired
		}
	}

	var targetWalletID, targetBeneficiaryID *string
	if input.DestinationType == "wallet" {
		var exists bool
		_ = s.pool.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM public.accounts WHERE id = $1 AND user_id = $2 AND account_type = 'wallet' AND is_archived = FALSE)
		`, input.DestinationID, userID).Scan(&exists)
		if !exists {
			return SplitRule{}, ErrWalletNotFound
		}
		targetWalletID = &input.DestinationID
	} else {
		var exists bool
		_ = s.pool.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM public.beneficiaries WHERE id = $1 AND user_id = $2 AND is_archived = FALSE)
		`, input.DestinationID, userID).Scan(&exists)
		if !exists {
			return SplitRule{}, ErrBeneficiaryNotFound
		}
		targetBeneficiaryID = &input.DestinationID
	}

	if err := s.checkPriorityAvailable(ctx, userID, "", input.Priority); err != nil {
		return SplitRule{}, err
	}

	if status == "active" && input.RuleType == "percentage" && input.PercentageBps != nil {
		if err := s.checkTotalPercentage(ctx, userID, "", *input.PercentageBps); err != nil {
			return SplitRule{}, err
		}
	}

	var fixedPtr *int64
	var pctPtr *int
	if input.RuleType == "fixed" {
		fixedPtr = input.FixedAmountKobo
	} else {
		pctPtr = input.PercentageBps
	}

	var ruleID string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO public.split_rules (
			user_id, name, destination_type, target_account_id, beneficiary_id,
			rule_type, fixed_amount_kobo, percentage_bps, priority, status, is_active
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id
	`, userID, strings.TrimSpace(input.Name), input.DestinationType, targetWalletID, targetBeneficiaryID,
		input.RuleType, fixedPtr, pctPtr, input.Priority, status, status == "active").Scan(&ruleID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return SplitRule{}, ErrRuleAlreadyExists
		}
		return SplitRule{}, fmt.Errorf("failed to create split rule: %w", err)
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'SPLIT_RULE_CREATED', 'split_rule', $2)
	`, userID, ruleID)

	return s.GetRule(ctx, userID, ruleID)
}

func (s *RuleService) ListRules(ctx context.Context, userID, statusFilter string) ([]SplitRule, error) {
	query := `
		SELECT sr.id, sr.user_id, sr.name, sr.destination_type, sr.target_account_id, sr.beneficiary_id,
		       COALESCE(a.label, b.name, 'Unknown Destination'),
		       COALESCE(a.category, b.category, 'Other'),
		       sr.rule_type, sr.fixed_amount_kobo, sr.percentage_bps, sr.priority, sr.status, sr.is_active, sr.created_at
		FROM public.split_rules sr
		LEFT JOIN public.accounts a ON a.id = sr.target_account_id
		LEFT JOIN public.beneficiaries b ON b.id = sr.beneficiary_id
		WHERE sr.user_id = $1
	`
	args := []any{userID}
	if statusFilter != "" && statusFilter != "all" {
		query += ` AND sr.status = $2`
		args = append(args, statusFilter)
	}
	query += ` ORDER BY sr.priority ASC, sr.created_at ASC`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	rules := make([]SplitRule, 0)
	for rows.Next() {
		r, err := scanSplitRuleRow(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

func (s *RuleService) GetRule(ctx context.Context, userID, ruleID string) (SplitRule, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT sr.id, sr.user_id, sr.name, sr.destination_type, sr.target_account_id, sr.beneficiary_id,
		       COALESCE(a.label, b.name, 'Unknown Destination'),
		       COALESCE(a.category, b.category, 'Other'),
		       sr.rule_type, sr.fixed_amount_kobo, sr.percentage_bps, sr.priority, sr.status, sr.is_active, sr.created_at
		FROM public.split_rules sr
		LEFT JOIN public.accounts a ON a.id = sr.target_account_id
		LEFT JOIN public.beneficiaries b ON b.id = sr.beneficiary_id
		WHERE sr.id = $1 AND sr.user_id = $2
	`, ruleID, userID)

	r, err := scanSplitRuleRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return SplitRule{}, ErrRuleNotFound
	}
	return r, err
}

func (s *RuleService) UpdateRule(ctx context.Context, userID, ruleID string, name *string, ruleType *string, fixedKobo *int64, pctBps *int, priority *int, status *string) (SplitRule, error) {
	current, err := s.GetRule(ctx, userID, ruleID)
	if err != nil {
		return SplitRule{}, err
	}

	newName := current.Name
	if name != nil && strings.TrimSpace(*name) != "" {
		newName = strings.TrimSpace(*name)
	}
	newType := current.RuleType
	if ruleType != nil {
		newType = *ruleType
	}
	newFixed := current.FixedAmountKobo
	newPct := current.PercentageBps
	if newType == "fixed" {
		if fixedKobo != nil {
			newFixed = fixedKobo
		}
		newPct = nil
		if newFixed == nil || *newFixed <= 0 {
			return SplitRule{}, errors.New("fixed amount must be greater than zero")
		}
	} else if newType == "percentage" {
		if pctBps != nil {
			newPct = pctBps
		}
		newFixed = nil
		if newPct == nil || *newPct <= 0 || *newPct > 10000 {
			return SplitRule{}, errors.New("percentage must be between 0.01% and 100%")
		}
	} else {
		return SplitRule{}, errors.New("rule_type must be fixed or percentage")
	}

	newPriority := current.Priority
	if priority != nil {
		if *priority < 1 || *priority > 10 {
			return SplitRule{}, errors.New("priority must be between 1 and 10")
		}
		if err := s.checkPriorityAvailable(ctx, userID, ruleID, *priority); err != nil {
			return SplitRule{}, err
		}
		newPriority = *priority
	}

	newStatus := current.Status
	if status != nil {
		st := strings.ToLower(strings.TrimSpace(*status))
		if st != "draft" && st != "active" && st != "paused" {
			return SplitRule{}, errors.New("status must be draft, active, or paused")
		}
		newStatus = st
	}

	if newStatus == "active" {
		profile, err := s.auth.GetProfileByID(ctx, userID)
		if err != nil {
			return SplitRule{}, err
		}
		if profile.KycStatus != "approved" {
			return SplitRule{}, ErrRuleKycRequired
		}
		if newType == "percentage" && newPct != nil {
			if err := s.checkTotalPercentage(ctx, userID, ruleID, *newPct); err != nil {
				return SplitRule{}, err
			}
		}
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE public.split_rules
		SET name = $1, rule_type = $2, fixed_amount_kobo = $3, percentage_bps = $4,
		    priority = $5, status = $6, is_active = $7
		WHERE id = $8 AND user_id = $9
	`, newName, newType, newFixed, newPct, newPriority, newStatus, newStatus == "active", ruleID, userID)
	if err != nil {
		return SplitRule{}, err
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'SPLIT_RULE_UPDATED', 'split_rule', $2)
	`, userID, ruleID)

	return s.GetRule(ctx, userID, ruleID)
}

func (s *RuleService) DeleteRule(ctx context.Context, userID, ruleID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM public.split_rules WHERE id = $1 AND user_id = $2`, ruleID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrRuleNotFound
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'SPLIT_RULE_DELETED', 'split_rule', $2)
	`, userID, ruleID)
	return nil
}

func (s *RuleService) validateRuleInput(input RuleInput) error {
	if strings.TrimSpace(input.Name) == "" {
		return errors.New("rule name is required")
	}
	if input.DestinationType != "wallet" && input.DestinationType != "beneficiary" {
		return errors.New("destination_type must be wallet or beneficiary")
	}
	if strings.TrimSpace(input.DestinationID) == "" {
		return errors.New("destination is required")
	}
	if input.Priority < 1 || input.Priority > 10 {
		return errors.New("priority must be between 1 and 10")
	}
	switch input.RuleType {
	case "fixed":
		if input.FixedAmountKobo == nil || *input.FixedAmountKobo <= 0 {
			return errors.New("fixed_amount_kobo must be greater than zero")
		}
	case "percentage":
		if input.PercentageBps == nil || *input.PercentageBps <= 0 || *input.PercentageBps > 10000 {
			return errors.New("percentage_bps must be between 1 and 10000")
		}
	default:
		return errors.New("rule_type must be fixed or percentage")
	}
	return nil
}

func (s *RuleService) checkTotalPercentage(ctx context.Context, userID, excludeRuleID string, addedBps int) error {
	var existingBps int
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(percentage_bps), 0)::INT
		FROM public.split_rules
		WHERE user_id = $1 AND status = 'active' AND rule_type = 'percentage' AND id::TEXT != $2
	`, userID, excludeRuleID).Scan(&existingBps)
	if err != nil {
		return err
	}
	if existingBps+addedBps > 10000 {
		return ErrPercentageOverAllocate
	}
	return nil
}

// Reject duplicate priority numbers across a user's split rules.
func (s *RuleService) checkPriorityAvailable(ctx context.Context, userID, excludeRuleID string, priority int) error {
	var taken bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM public.split_rules
			WHERE user_id = $1 AND priority = $2 AND id::TEXT != $3
		)
	`, userID, priority, excludeRuleID).Scan(&taken)
	if err != nil {
		return err
	}
	if taken {
		return ErrPriorityAlreadyUsed
	}
	return nil
}

func scanSplitRuleRow(row rowScanner) (SplitRule, error) {
	var r SplitRule
	err := row.Scan(
		&r.ID, &r.UserID, &r.Name, &r.DestinationType, &r.TargetAccountID, &r.BeneficiaryID,
		&r.DestinationLabel, &r.DestinationCat,
		&r.RuleType, &r.FixedAmountKobo, &r.PercentageBps, &r.Priority, &r.Status, &r.IsActive, &r.CreatedAt,
	)
	return r, err
}
