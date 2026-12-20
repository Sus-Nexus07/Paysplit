package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

// RuleConflictError is returned when a destination already has a split rule (HTTP 409).
type RuleConflictError struct {
	ExistingRuleID string
	Err            error
}

func (e *RuleConflictError) Error() string {
	return fmt.Sprintf("destination already has split rule %s", e.ExistingRuleID)
}

func (e *RuleConflictError) Unwrap() error {
	return e.Err
}

// AccountLookupPort is the service-layer port for beneficiary account name resolution.
type AccountLookupPort interface {
	LookupAccountName(ctx context.Context, countryCode, bankCode, accountNumber string) (string, error)
}

// APIService orchestrates customer, admin, and dev API operations over PaySplitStore.
type APIService struct {
	store                           repository.PaySplitStore
	payCycleSvc                     *PayCycleService
	accountLookup                   AccountLookupPort
	kycVerifier                     KYCVerifierPort
	emailSender                     EmailSenderPort
	logger                          *slog.Logger
	enableManualKYCReview           bool
	allowUnverifiedBeneficiaryNames bool
	limits                          TierLimitsConfig
	appEnv                          string
}

func (s *APIService) SetKYCVerifier(v KYCVerifierPort) {
	s.kycVerifier = v
}

func (s *APIService) SetManualKYCReview(enabled bool) {
	s.enableManualKYCReview = enabled
}

func (s *APIService) SetAllowUnverifiedBeneficiaryNames(enabled bool) {
	s.allowUnverifiedBeneficiaryNames = enabled
}

func (s *APIService) SetEmailSender(sender EmailSenderPort, logger *slog.Logger) {
	s.emailSender = sender
	s.logger = logger
}

func NewAPIService(
	store repository.PaySplitStore,
	payCycleSvc *PayCycleService,
	accountLookup AccountLookupPort,
	limits TierLimitsConfig,
	appEnv string,
) *APIService {
	return &APIService{
		store:         store,
		payCycleSvc:   payCycleSvc,
		accountLookup: accountLookup,
		limits:        limits,
		appEnv:        strings.ToLower(strings.TrimSpace(appEnv)),
	}
}

func (s *APIService) GetOrCreateMe(ctx context.Context, userID, email string) (domain.Profile, *domain.CollectionAccount, error) {
	var profile domain.Profile
	var collAcct *domain.CollectionAccount
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		p, err := tx.GetOrCreateProfile(ctx, userID, email)
		if err != nil {
			return err
		}
		profile = p
		if ca, err := tx.GetCollectionAccount(ctx, userID); err == nil {
			collAcct = &ca
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return nil
	})
	return profile, collAcct, err
}

func (s *APIService) UpdateMyProfile(ctx context.Context, userID, country, phone string, expectedSalaryDay *int) (domain.Profile, error) {
	c, p, err := domain.ValidateCountryAndPhone(country, phone)
	if err != nil {
		return domain.Profile{}, err
	}
	if expectedSalaryDay != nil && (*expectedSalaryDay < 1 || *expectedSalaryDay > 31) {
		return domain.Profile{}, fmt.Errorf("%w: expected_salary_day must be between 1 and 31", domain.ErrValidation)
	}

	var updated domain.Profile
	err = s.store.WithTx(ctx, func(tx repository.TxStore) error {
		prof, err := tx.UpdateProfileSettings(ctx, userID, c, p, expectedSalaryDay)
		if err != nil {
			return err
		}
		updated = prof
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       userID,
			ActorType:    "user",
			Action:       "profile_updated",
			ResourceType: "profile",
			ResourceID:   userID,
			Metadata:     map[string]any{"country": c, "expected_salary_day": expectedSalaryDay},
		})
	})
	return updated, err
}

func (s *APIService) GetUserRole(ctx context.Context, userID string) (domain.UserRole, error) {
	var role domain.UserRole
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		r, err := tx.GetUserRole(ctx, userID)
		if err != nil {
			return err
		}
		role = r
		return nil
	})
	return role, err
}

type DashboardData struct {
	Profile                domain.Profile
	SalaryAccount          *domain.CollectionAccount
	MainBalanceKobo        domain.Kobo
	MainReservedKobo       domain.Kobo
	PeriodLabel            string
	SalaryReceivedKobo     domain.Kobo
	SimulatedSalaryKobo    domain.Kobo
	SalarySourceLabel      string
	TotalAllocatedKobo     domain.Kobo
	TotalWalletBalanceKobo domain.Kobo
	RemainingSalaryKobo    domain.Kobo
	UnallocatedSalaryKobo  domain.Kobo
	NextExpectedSalaryDate *time.Time
	NextExpectedSplitDate  *time.Time
	Wallets                []domain.Wallet
	RecentSplits           []domain.PayCycle
	RecentTransactions     []domain.TransactionRecord
	SetupPrompts           []string
}

func (s *APIService) GetDashboard(ctx context.Context, userID string) (DashboardData, error) {
	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	periodLabel := now.Format("January 2006")

	var data DashboardData
	data.PeriodLabel = periodLabel

	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		profile, err := tx.GetProfile(ctx, userID)
		if err != nil {
			return err
		}
		data.Profile = profile

		if ca, err := tx.GetCollectionAccount(ctx, userID); err == nil {
			data.SalaryAccount = &ca
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		mainWallet, err := tx.GetOrCreateMainWallet(ctx, userID)
		if err != nil {
			return err
		}
		data.MainBalanceKobo = mainWallet.AvailableKobo
		data.MainReservedKobo = mainWallet.ReservedKobo
		data.RemainingSalaryKobo = mainWallet.AvailableKobo

		allWallets, err := tx.ListWallets(ctx, userID)
		if err != nil {
			return err
		}
		for _, w := range allWallets {
			if w.WalletType != domain.WalletMain {
				data.Wallets = append(data.Wallets, w)
				data.TotalWalletBalanceKobo += w.AvailableKobo
			}
		}

		salarySum, err := tx.SumConfirmedSalary(ctx, userID, &monthStart, &now)
		if err != nil {
			return err
		}
		data.SalaryReceivedKobo = salarySum

		unallocPayments, err := tx.ListConfirmedUnallocatedPayments(ctx, userID)
		if err != nil {
			return err
		}
		for _, p := range unallocPayments {
			data.UnallocatedSalaryKobo += p.AmountKobo - p.AllocatedKobo
		}

		cycles, err := tx.ListPayCycles(ctx, userID, 5, 0)
		if err != nil {
			return err
		}
		data.RecentSplits = cycles
		for _, c := range cycles {
			if !c.CreatedAt.Before(monthStart) {
				data.TotalAllocatedKobo += c.AllocatedKobo
			}
		}

		txs, _, err := tx.ListTransactions(ctx, userID, repository.TransactionFilter{Limit: 5})
		if err != nil {
			return err
		}
		data.RecentTransactions = txs
		for _, tr := range txs {
			if tr.Type == "salary_received" && tr.IsSimulated && !tr.CreatedAt.Before(monthStart) {
				data.SimulatedSalaryKobo += tr.AmountKobo
			}
		}
		if data.SimulatedSalaryKobo > 0 {
			data.SalarySourceLabel = "Simulated (sandbox)"
		}

		if profile.ExpectedSalaryDay != nil {
			nextDate := domain.ComputeNextExpectedDate(*profile.ExpectedSalaryDay, now)
			data.NextExpectedSalaryDate = nextDate
			data.NextExpectedSplitDate = nextDate
		}

		if profile.Phone == "" {
			data.SetupPrompts = append(data.SetupPrompts, "complete_profile")
		}
		if !profile.KYCStatus.IsApproved() {
			data.SetupPrompts = append(data.SetupPrompts, "complete_kyc")
		}
		if data.SalaryAccount == nil {
			data.SetupPrompts = append(data.SetupPrompts, "provision_salary_account")
		}
		if len(data.Wallets) == 0 {
			data.SetupPrompts = append(data.SetupPrompts, "create_wallet")
		}
		if data.UnallocatedSalaryKobo > 0 && profile.KYCStatus.IsApproved() {
			data.SetupPrompts = append(data.SetupPrompts, "run_now_available")
		}
		return nil
	})
	return data, err
}

// --- Wallets (FR-09, FR-10) ---

func (s *APIService) CreateWallet(ctx context.Context, userID, name, category, description string, targetKobo *domain.Kobo) (domain.Wallet, error) {
	name = strings.TrimSpace(name)
	category = strings.TrimSpace(category)
	if name == "" || len(name) > 80 {
		return domain.Wallet{}, fmt.Errorf("%w: wallet name must be 1-80 characters", domain.ErrInvalidWallet)
	}
	if !domain.ValidWalletCategories[category] {
		return domain.Wallet{}, fmt.Errorf("%w: unsupported wallet category %q", domain.ErrInvalidWallet, category)
	}
	if targetKobo != nil && (*targetKobo <= 0 || *targetKobo > domain.MaxKoboAmount) {
		return domain.Wallet{}, fmt.Errorf("%w: target_amount_kobo must be positive", domain.ErrInvalidAmount)
	}
	if len(description) > 250 {
		return domain.Wallet{}, fmt.Errorf("%w: description exceeds 250 characters", domain.ErrInvalidWallet)
	}

	var out domain.Wallet
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		w, err := tx.CreateWallet(ctx, domain.Wallet{
			UserID:           userID,
			WalletType:       domain.WalletSavings,
			Name:             name,
			Category:         category,
			TargetAmountKobo: targetKobo,
			Description:      strings.TrimSpace(description),
		})
		if err != nil {
			return err
		}
		out = w
		return nil
	})
	return out, err
}

func (s *APIService) ListWallets(ctx context.Context, userID string) ([]domain.Wallet, error) {
	var out []domain.Wallet
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		ws, err := tx.ListWallets(ctx, userID)
		if err != nil {
			return err
		}
		out = ws
		return nil
	})
	return out, err
}

func (s *APIService) GetWallet(ctx context.Context, userID, walletID string) (domain.Wallet, *domain.SplitRule, error) {
	var w domain.Wallet
	var rule *domain.SplitRule
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		found, err := tx.GetWalletByID(ctx, userID, walletID)
		if err != nil {
			return err
		}
		w = found
		if r, err := tx.FindSplitRuleByDestination(ctx, userID, domain.TargetSavings, walletID, ""); err == nil {
			rule = &r
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return nil
	})
	return w, rule, err
}

func (s *APIService) UpdateWallet(ctx context.Context, userID, walletID, name, category, description string, targetKobo *domain.Kobo) (domain.Wallet, error) {
	name = strings.TrimSpace(name)
	category = strings.TrimSpace(category)
	var out domain.Wallet
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		// Check ownership BEFORE validating request payload so cross-user calls always return 404.
		if _, err := tx.GetWalletByID(ctx, userID, walletID); err != nil {
			return err
		}
		if name == "" || len(name) > 80 {
			return fmt.Errorf("%w: wallet name must be 1-80 characters", domain.ErrInvalidWallet)
		}
		if !domain.ValidWalletCategories[category] {
			return fmt.Errorf("%w: unsupported wallet category %q", domain.ErrInvalidWallet, category)
		}
		if targetKobo != nil && (*targetKobo <= 0 || *targetKobo > domain.MaxKoboAmount) {
			return fmt.Errorf("%w: target_amount_kobo must be positive", domain.ErrInvalidAmount)
		}
		w, err := tx.UpdateWalletDetails(ctx, domain.Wallet{
			ID:               walletID,
			UserID:           userID,
			Name:             name,
			Category:         category,
			TargetAmountKobo: targetKobo,
			Description:      strings.TrimSpace(description),
		})
		if err != nil {
			return err
		}
		out = w
		return nil
	})
	return out, err
}

func (s *APIService) DeleteWallet(ctx context.Context, userID, walletID string) error {
	return s.store.WithTx(ctx, func(tx repository.TxStore) error {
		return tx.DeleteWallet(ctx, userID, walletID)
	})
}

// --- Beneficiaries (FR-12, FR-13) ---

func (s *APIService) CreateBeneficiary(ctx context.Context, userID string, b domain.Beneficiary) (domain.Beneficiary, error) {
	b.UserID = userID
	b.Name = strings.TrimSpace(b.Name)
	b.Category = strings.TrimSpace(b.Category)
	b.BankName = strings.TrimSpace(b.BankName)
	b.BankCode = strings.TrimSpace(b.BankCode)
	b.AccountNumber = strings.TrimSpace(b.AccountNumber)
	b.Narration = strings.TrimSpace(b.Narration)

	if b.Name == "" || len(b.Name) > 80 {
		return domain.Beneficiary{}, fmt.Errorf("%w: beneficiary name must be 1-80 characters", domain.ErrInvalidBeneficiary)
	}
	if !domain.ValidBeneficiaryCategories[b.Category] {
		return domain.Beneficiary{}, fmt.Errorf("%w: unsupported beneficiary category %q", domain.ErrInvalidBeneficiary, b.Category)
	}
	if b.BankName == "" || b.BankCode == "" {
		return domain.Beneficiary{}, fmt.Errorf("%w: bank_name and bank_code are required", domain.ErrInvalidBeneficiary)
	}
	if err := domain.ValidateBankAccountNumber(b.AccountNumber); err != nil {
		return domain.Beneficiary{}, err
	}
	if !b.NameVerified && !s.allowUnverifiedBeneficiaryNames {
		return domain.Beneficiary{}, fmt.Errorf("%w: unverified beneficiary names are not permitted in this mode", domain.ErrInvalidBeneficiary)
	}
	if !b.NameVerified && strings.TrimSpace(b.AccountName) == "" {
		b.AccountName = b.Name
	}

	var out domain.Beneficiary
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		created, err := tx.CreateBeneficiary(ctx, b)
		if err != nil {
			return err
		}
		out = created
		return nil
	})
	return out, err
}

func (s *APIService) ListBeneficiaries(ctx context.Context, userID string) ([]domain.Beneficiary, error) {
	var out []domain.Beneficiary
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		bs, err := tx.ListBeneficiaries(ctx, userID)
		if err != nil {
			return err
		}
		out = bs
		return nil
	})
	return out, err
}

func (s *APIService) GetBeneficiary(ctx context.Context, userID, beneficiaryID string) (domain.Beneficiary, *domain.SplitRule, error) {
	var b domain.Beneficiary
	var rule *domain.SplitRule
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		found, err := tx.GetBeneficiaryByID(ctx, userID, beneficiaryID)
		if err != nil {
			return err
		}
		b = found
		if r, err := tx.FindSplitRuleByDestination(ctx, userID, domain.TargetBeneficiary, "", beneficiaryID); err == nil {
			rule = &r
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return nil
	})
	return b, rule, err
}

func (s *APIService) UpdateBeneficiary(ctx context.Context, userID string, b domain.Beneficiary, nameVerified *bool) (domain.Beneficiary, error) {
	b.UserID = userID
	b.Name = strings.TrimSpace(b.Name)
	b.Category = strings.TrimSpace(b.Category)
	b.BankName = strings.TrimSpace(b.BankName)
	b.BankCode = strings.TrimSpace(b.BankCode)
	b.AccountNumber = strings.TrimSpace(b.AccountNumber)
	var out domain.Beneficiary
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		// Check ownership BEFORE validating request payload so cross-user calls always return 404.
		existing, err := tx.GetBeneficiaryByID(ctx, userID, b.ID)
		if err != nil {
			return err
		}
		if nameVerified != nil {
			b.NameVerified = *nameVerified
		} else {
			b.NameVerified = existing.NameVerified
		}
		if b.Name == "" || !domain.ValidBeneficiaryCategories[b.Category] || b.BankName == "" || b.BankCode == "" {
			return fmt.Errorf("%w: invalid beneficiary fields", domain.ErrInvalidBeneficiary)
		}
		if err := domain.ValidateBankAccountNumber(b.AccountNumber); err != nil {
			return err
		}
		if !b.NameVerified && !s.allowUnverifiedBeneficiaryNames {
			return fmt.Errorf("%w: unverified beneficiary names are not permitted in this mode", domain.ErrInvalidBeneficiary)
		}
		if !b.NameVerified && strings.TrimSpace(b.AccountName) == "" {
			b.AccountName = b.Name
		}
		updated, err := tx.UpdateBeneficiary(ctx, b)
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	return out, err
}

func (s *APIService) DeleteBeneficiary(ctx context.Context, userID, beneficiaryID string) error {
	return s.store.WithTx(ctx, func(tx repository.TxStore) error {
		return tx.DeleteBeneficiary(ctx, userID, beneficiaryID)
	})
}

// LookupBeneficiaryAccount delegates to the configured payment provider adapter.
// Returns ErrProviderNotConfigured (HTTP 503) until a real adapter is wired.
func (s *APIService) LookupBeneficiaryAccount(ctx context.Context, userID, bankCode, accountNumber string) (string, error) {
	if err := domain.ValidateBankAccountNumber(accountNumber); err != nil {
		return "", err
	}
	if strings.TrimSpace(bankCode) == "" {
		return "", fmt.Errorf("%w: bank_code is required", domain.ErrInvalidBeneficiary)
	}
	if s.accountLookup == nil {
		return "", domain.ErrProviderNotConfigured
	}
	var country string
	if err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		p, err := tx.GetProfile(ctx, userID)
		if err != nil {
			return err
		}
		country = p.Country
		return nil
	}); err != nil {
		return "", err
	}
	if country == "" {
		country = "NG"
	}
	name, err := s.accountLookup.LookupAccountName(ctx, country, bankCode, accountNumber)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("beneficiary_lookup_failed",
				"user_id", userID,
				"bank_code", bankCode,
				"masked_account", domain.MaskAccountNumber(accountNumber),
				"error", err,
			)
		}
		if errors.Is(err, domain.ErrInvalidRecipient) || errors.Is(err, domain.ErrProviderNotConfigured) {
			return "", err
		}
		return "", fmt.Errorf("%w: %v", domain.ErrBeneficiaryLookupUnavailable, err)
	}
	return name, nil
}

// --- Split Rules (FR-14..17) ---

func (s *APIService) CreateSplitRule(ctx context.Context, userID string, r domain.SplitRule, activate bool) (domain.SplitRule, error) {
	r.UserID = userID
	r.Name = strings.TrimSpace(r.Name)
	if r.TargetType == domain.TargetSavings && r.WalletID == "" {
		return domain.SplitRule{}, fmt.Errorf("%w: wallet_id is required for wallet split rule", domain.ErrInvalidRule)
	}
	if activate {
		r.Status = domain.RuleStatusActive
	} else {
		r.Status = domain.RuleStatusDraft
	}
	if err := domain.ValidateSplitRule(r); err != nil {
		return domain.SplitRule{}, err
	}

	var out domain.SplitRule
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		if activate {
			profile, err := tx.GetProfile(ctx, userID)
			if err != nil {
				return err
			}
			if err := CheckFinancialEligibility(profile, ActionActivateRule, 0, s.limits); err != nil {
				return err
			}
		}

		// Verify destination belongs to user.
		if r.TargetType == domain.TargetSavings {
			w, err := tx.GetWalletByID(ctx, userID, r.WalletID)
			if err != nil {
				return err
			}
			if w.WalletType == domain.WalletMain {
				return fmt.Errorf("%w: cannot target main salary wallet", domain.ErrInvalidRule)
			}
		} else {
			if _, err := tx.GetBeneficiaryByID(ctx, userID, r.BeneficiaryID); err != nil {
				return err
			}
		}

		// Enforce one rule per destination with 409 pointing to existing rule.
		if existing, err := tx.FindSplitRuleByDestination(ctx, userID, r.TargetType, r.WalletID, r.BeneficiaryID); err == nil {
			return &RuleConflictError{ExistingRuleID: existing.ID, Err: domain.ErrRuleAlreadyExists}
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		existingRules, err := tx.ListSplitRules(ctx, userID, "")
		if err != nil {
			return err
		}
		if err := domain.ValidateSplitRules(append(existingRules, r)); err != nil {
			return err
		}

		created, err := tx.CreateSplitRule(ctx, r)
		if err != nil {
			return err
		}
		out = created
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       userID,
			ActorType:    "user",
			Action:       "split_rule_created",
			ResourceType: "split_rule",
			ResourceID:   created.ID,
			Metadata:     map[string]any{"status": created.Status, "target_type": created.TargetType},
		})
	})
	return out, err
}

func (s *APIService) ListSplitRules(ctx context.Context, userID, statusFilter string) ([]domain.SplitRule, error) {
	var out []domain.SplitRule
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		rs, err := tx.ListSplitRules(ctx, userID, statusFilter)
		if err != nil {
			return err
		}
		out = rs
		return nil
	})
	return out, err
}

func (s *APIService) GetSplitRule(ctx context.Context, userID, ruleID string) (domain.SplitRule, error) {
	var out domain.SplitRule
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		r, err := tx.GetSplitRuleByID(ctx, userID, ruleID)
		if err != nil {
			return err
		}
		out = r
		return nil
	})
	return out, err
}

func (s *APIService) UpdateSplitRule(ctx context.Context, userID, ruleID string, patch domain.SplitRule) (domain.SplitRule, error) {
	var out domain.SplitRule
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		existing, err := tx.GetSplitRuleByID(ctx, userID, ruleID)
		if err != nil {
			return err
		}
		existing.Name = strings.TrimSpace(patch.Name)
		existing.AllocationType = patch.AllocationType
		existing.FixedAmountKobo = patch.FixedAmountKobo
		existing.PercentageBps = patch.PercentageBps
		existing.Priority = patch.Priority
		if err := domain.ValidateSplitRule(existing); err != nil {
			return err
		}
		allRules, err := tx.ListSplitRules(ctx, userID, "")
		if err != nil {
			return err
		}
		var updatedSlice []domain.SplitRule
		for _, r := range allRules {
			if r.ID == existing.ID {
				updatedSlice = append(updatedSlice, existing)
			} else {
				updatedSlice = append(updatedSlice, r)
			}
		}
		if err := domain.ValidateSplitRules(updatedSlice); err != nil {
			return err
		}
		saved, err := tx.UpdateSplitRule(ctx, existing)
		if err != nil {
			return err
		}
		out = saved
		return nil
	})
	return out, err
}

func (s *APIService) ChangeSplitRuleStatus(ctx context.Context, userID, ruleID string, newStatus domain.RuleStatus) (domain.SplitRule, error) {
	var out domain.SplitRule
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		existing, err := tx.GetSplitRuleByID(ctx, userID, ruleID)
		if err != nil {
			return err
		}
		if newStatus == domain.RuleStatusActive {
			profile, err := tx.GetProfile(ctx, userID)
			if err != nil {
				return err
			}
			if err := CheckFinancialEligibility(profile, ActionActivateRule, 0, s.limits); err != nil {
				return err
			}
		}
		existing.Status = newStatus
		allRules, err := tx.ListSplitRules(ctx, userID, "")
		if err != nil {
			return err
		}
		var updatedSlice []domain.SplitRule
		for _, r := range allRules {
			if r.ID == existing.ID {
				updatedSlice = append(updatedSlice, existing)
			} else {
				updatedSlice = append(updatedSlice, r)
			}
		}
		if err := domain.ValidateSplitRules(updatedSlice); err != nil {
			return err
		}
		saved, err := tx.UpdateSplitRule(ctx, existing)
		if err != nil {
			return err
		}
		out = saved
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       userID,
			ActorType:    "user",
			Action:       "split_rule_status_" + string(newStatus),
			ResourceType: "split_rule",
			ResourceID:   saved.ID,
		})
	})
	return out, err
}

func (s *APIService) DeleteSplitRule(ctx context.Context, userID, ruleID string) error {
	return s.store.WithTx(ctx, func(tx repository.TxStore) error {
		if err := tx.DeleteSplitRule(ctx, userID, ruleID); err != nil {
			return err
		}
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       userID,
			ActorType:    "user",
			Action:       "split_rule_deleted",
			ResourceType: "split_rule",
			ResourceID:   ruleID,
		})
	})
}

// --- Executions & Run Now (FR-18, FR-20) ---

func (s *APIService) ListExecutions(ctx context.Context, userID string, limit, offset int) ([]domain.PayCycle, error) {
	var out []domain.PayCycle
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		cs, err := tx.ListPayCycles(ctx, userID, limit, offset)
		if err != nil {
			return err
		}
		out = cs
		return nil
	})
	return out, err
}

func (s *APIService) GetExecutionDetail(ctx context.Context, userID, cycleID string) (domain.PayCycle, []domain.PayCycleAllocation, error) {
	var cycle domain.PayCycle
	var allocs []domain.PayCycleAllocation
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		c, err := tx.GetPayCycleByID(ctx, userID, cycleID)
		if err != nil {
			return err
		}
		as, err := tx.ListPayCycleAllocations(ctx, userID, cycleID)
		if err != nil {
			return err
		}
		cycle = c
		allocs = as
		return nil
	})
	return cycle, allocs, err
}

func (s *APIService) PreviewRunNow(ctx context.Context, userID string) (domain.AllocationPlan, error) {
	var plan domain.AllocationPlan
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		payments, err := tx.ListConfirmedUnallocatedPayments(ctx, userID)
		if err != nil {
			return err
		}
		var unallocated domain.Kobo
		for _, p := range payments {
			unallocated += p.AmountKobo - p.AllocatedKobo
		}
		if unallocated <= 0 {
			return domain.ErrNoUnallocatedFunds
		}
		rules, err := tx.ListActiveSplitRules(ctx, userID)
		if err != nil {
			return err
		}
		p, err := domain.CalculateAllocationPlan(unallocated, rules)
		if err != nil {
			return err
		}
		plan = p
		return nil
	})
	return plan, err
}

func (s *APIService) ExecuteRunNow(ctx context.Context, userID, idempotencyKey string) (ProcessSalaryResult, error) {
	if strings.TrimSpace(idempotencyKey) == "" {
		return ProcessSalaryResult{}, fmt.Errorf("%w: Idempotency-Key header is required", domain.ErrInvalidRule)
	}

	var result ProcessSalaryResult
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		res, err := s.ExecuteRunNowTx(ctx, tx, userID, idempotencyKey)
		if err != nil {
			return err
		}
		result = res
		return nil
	})
	return result, err
}

func (s *APIService) ExecuteRunNowTx(ctx context.Context, tx repository.TxStore, userID, idempotencyKey string) (ProcessSalaryResult, error) {
	var result ProcessSalaryResult
	profile, err := tx.GetProfile(ctx, userID)
	if err != nil {
		return result, err
	}
	if err := CheckFinancialEligibility(profile, ActionRunNow, 0, s.limits); err != nil {
		return result, err
	}

	if existing, err := tx.GetPayCycleByIdempotencyKey(ctx, idempotencyKey); err == nil {
		result.PayCycle = existing
		result.AlreadyProcessed = true
		return result, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}

	// Lock confirmed unallocated incoming_payments FOR UPDATE so concurrent Run Now calls serialize.
	payments, err := tx.ListConfirmedUnallocatedPayments(ctx, userID)
	if err != nil {
		return result, err
	}
	var available domain.Kobo
	for _, p := range payments {
		available += p.AmountKobo - p.AllocatedKobo
	}
	if available <= 0 {
		return result, domain.ErrNoUnallocatedFunds
	}
	if err := CheckFinancialEligibility(profile, ActionRunNow, available, s.limits); err != nil {
		return result, err
	}

	mainWallet, err := tx.GetOrCreateMainWallet(ctx, userID)
	if err != nil {
		return result, err
	}
	if mainWallet.AvailableKobo < available {
		available = mainWallet.AvailableKobo
	}
	if available <= 0 {
		return result, domain.ErrNoUnallocatedFunds
	}

	rules, err := tx.ListActiveSplitRules(ctx, userID)
	if err != nil {
		return result, err
	}
	plan, err := domain.CalculateAllocationPlan(available, rules)
	if err != nil {
		return result, err
	}

	mainAvailAcc, err := tx.GetOrCreateLedgerAccount(ctx, userID, domain.LedgerUserMainAvailable)
	if err != nil {
		return result, err
	}
	mainResAcc, err := tx.GetOrCreateLedgerAccount(ctx, userID, domain.LedgerUserMainReserved)
	if err != nil {
		return result, err
	}

	now := time.Now().UTC()
	var primaryPaymentID string
	if len(payments) == 1 {
		primaryPaymentID = payments[0].ID
	}
	cycle := domain.PayCycle{
		ID:                generateServiceID("pc"),
		UserID:            userID,
		IncomingPaymentID: primaryPaymentID,
		IdempotencyKey:    idempotencyKey,
		TriggerType:       domain.TriggerManual,
		Status:            domain.PayCycleProcessing,
		TotalAmountKobo:   available,
		CreatedAt:         now,
	}
	if err := tx.CreatePayCycle(ctx, cycle); err != nil {
		return result, err
	}

	links := make([]domain.PayCyclePayment, 0, len(payments))
	for _, p := range payments {
		unalloc := p.AmountKobo - p.AllocatedKobo
		if unalloc > 0 {
			links = append(links, domain.PayCyclePayment{
				PayCycleID:        cycle.ID,
				IncomingPaymentID: p.ID,
				UserID:            userID,
				AmountKobo:        unalloc,
			})
		}
	}
	if len(links) > 0 {
		if err := tx.CreatePayCyclePayments(ctx, links); err != nil {
			return result, err
		}
	}

	var allocatedKobo domain.Kobo
	var cycleAllocs []domain.PayCycleAllocation
	for _, alloc := range plan.Allocations {
		switch alloc.TargetType {
		case domain.TargetSavings:
			if alloc.WalletID == "" {
				return result, fmt.Errorf("%w: savings split rule %s has no wallet_id", domain.ErrInvalidRule, alloc.RuleID)
			}
			destWallet, err := tx.GetWalletByID(ctx, userID, alloc.WalletID)
			if err != nil {
				return result, err
			}
			if mainWallet.AvailableKobo < alloc.AmountKobo {
				return result, domain.ErrInsufficientFunds
			}
			mainWallet.AvailableKobo -= alloc.AmountKobo
			destWallet.AvailableKobo += alloc.AmountKobo
			allocatedKobo += alloc.AmountKobo
			if err := tx.UpdateWalletBalances(ctx, destWallet); err != nil {
				return result, err
			}
			walletLedgerAcc, err := tx.GetOrCreateWalletLedgerAccount(ctx, userID, destWallet.ID)
			if err != nil {
				return result, err
			}
			if err := tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
				UserID:         userID,
				PayCycleID:     cycle.ID,
				IdempotencyKey: fmt.Sprintf("alloc_savings:%s:%s", cycle.ID, alloc.RuleID),
				Description:    "Manual Run Now allocation to savings: " + alloc.RuleName,
				Reference:      cycle.ID,
				Entries: []domain.LedgerEntry{
					{LedgerAccountID: mainAvailAcc.ID, EntryType: domain.EntryDebit, AmountKobo: alloc.AmountKobo},
					{LedgerAccountID: walletLedgerAcc.ID, EntryType: domain.EntryCredit, AmountKobo: alloc.AmountKobo},
				},
				CreatedAt: now,
			}); err != nil {
				return result, err
			}
			cycleAllocs = append(cycleAllocs, domain.PayCycleAllocation{
				PayCycleID:     cycle.ID,
				UserID:         userID,
				SplitRuleID:    alloc.RuleID,
				RuleName:       alloc.RuleName,
				TargetType:     alloc.TargetType,
				WalletID:       alloc.WalletID,
				AllocationType: domain.AllocationFixed,
				RequestedKobo:  alloc.AmountKobo,
				ActualKobo:     alloc.AmountKobo,
				Priority:       alloc.Priority,
				Status:         "successful",
			})
		case domain.TargetBeneficiary:
			if err := CheckFinancialEligibility(profile, ActionTransfer, alloc.AmountKobo, s.limits); err != nil {
				result.KYCBlockedCount++
				continue
			}
			if mainWallet.AvailableKobo < alloc.AmountKobo {
				return result, domain.ErrInsufficientFunds
			}
			mainWallet.AvailableKobo -= alloc.AmountKobo
			mainWallet.ReservedKobo += alloc.AmountKobo
			allocatedKobo += alloc.AmountKobo
			if err := tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
				UserID:         userID,
				PayCycleID:     cycle.ID,
				IdempotencyKey: fmt.Sprintf("reserve_transfer:%s:%s", cycle.ID, alloc.RuleID),
				Description:    "Manual Run Now reserve for beneficiary transfer: " + alloc.RuleName,
				Reference:      cycle.ID,
				Entries: []domain.LedgerEntry{
					{LedgerAccountID: mainAvailAcc.ID, EntryType: domain.EntryDebit, AmountKobo: alloc.AmountKobo},
					{LedgerAccountID: mainResAcc.ID, EntryType: domain.EntryCredit, AmountKobo: alloc.AmountKobo},
				},
				CreatedAt: now,
			}); err != nil {
				return result, err
			}
			tr := domain.Transfer{
				ID:             generateServiceID("tr"),
				UserID:         userID,
				PayCycleID:     cycle.ID,
				BeneficiaryID:  alloc.BeneficiaryID,
				SplitRuleID:    alloc.RuleID,
				AmountKobo:     alloc.AmountKobo,
				IdempotencyKey: fmt.Sprintf("tr:%s:%s", cycle.ID, alloc.RuleID),
				Provider:       "hepaid",
				Status:         domain.TransferPending,
				CreatedAt:      now,
				UpdatedAt:      now,
			}
			if err := tx.CreateTransfer(ctx, tr); err != nil {
				return result, err
			}
			result.Transfers = append(result.Transfers, tr)
			cycleAllocs = append(cycleAllocs, domain.PayCycleAllocation{
				PayCycleID:     cycle.ID,
				UserID:         userID,
				SplitRuleID:    alloc.RuleID,
				RuleName:       alloc.RuleName,
				TargetType:     alloc.TargetType,
				BeneficiaryID:  alloc.BeneficiaryID,
				AllocationType: domain.AllocationFixed,
				RequestedKobo:  alloc.AmountKobo,
				ActualKobo:     alloc.AmountKobo,
				Priority:       alloc.Priority,
				Status:         "pending",
				TransferID:     tr.ID,
			})
		}
	}
	for _, skipped := range plan.Skipped {
		cycleAllocs = append(cycleAllocs, domain.PayCycleAllocation{
			PayCycleID:     cycle.ID,
			UserID:         userID,
			SplitRuleID:    skipped.RuleID,
			RuleName:       skipped.RuleName,
			TargetType:     skipped.TargetType,
			WalletID:       skipped.WalletID,
			BeneficiaryID:  skipped.BeneficiaryID,
			AllocationType: domain.AllocationFixed,
			RequestedKobo:  skipped.RequestedKobo,
			ActualKobo:     0,
			Priority:       skipped.Priority,
			Status:         "skipped",
			SkipReason:     skipped.Reason,
		})
	}
	if len(cycleAllocs) > 0 {
		if err := tx.CreatePayCycleAllocations(ctx, cycleAllocs); err != nil {
			return result, err
		}
	}

	// Mark all evaluated incoming_payments as split so concurrent/subsequent Run Now calls cannot re-split them.
	for _, p := range payments {
		if err := tx.UpdateIncomingPaymentAllocated(ctx, userID, p.ID, p.AmountKobo); err != nil {
			return result, err
		}
	}

	if err := tx.UpdateWalletBalances(ctx, mainWallet); err != nil {
		return result, err
	}

	completedAt := time.Now().UTC()
	cycle.AllocatedKobo = allocatedKobo
	cycle.UnallocatedKobo = available - allocatedKobo
	if len(result.Transfers) > 0 {
		cycle.Status = domain.PayCyclePending
	} else {
		cycle.Status = plan.Status
	}
	cycle.CompletedAt = &completedAt
	if err := tx.UpdatePayCycle(ctx, cycle); err != nil {
		return result, err
	}

	result.PayCycle = cycle
	result.Plan = plan
	return result, nil
}

// --- Transactions & Wallet->Main Move (FR-11, FR-22, FR-23) ---

func (s *APIService) ListTransactions(ctx context.Context, userID string, filter repository.TransactionFilter) ([]domain.TransactionRecord, int, error) {
	var out []domain.TransactionRecord
	var total int
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		recs, cnt, err := tx.ListTransactions(ctx, userID, filter)
		if err != nil {
			return err
		}
		out = recs
		total = cnt
		return nil
	})
	return out, total, err
}

func (s *APIService) GetTransactionDetail(ctx context.Context, userID, txID string) (domain.TransactionRecord, error) {
	var out domain.TransactionRecord
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		rec, err := tx.GetTransactionByID(ctx, userID, txID)
		if err != nil {
			return err
		}
		out = rec
		return nil
	})
	return out, err
}

func (s *APIService) MoveWalletToMain(ctx context.Context, userID, walletID string, amountKobo domain.Kobo, idempotencyKey string) (domain.LedgerTransaction, error) {
	if amountKobo <= 0 || amountKobo > domain.MaxKoboAmount {
		return domain.LedgerTransaction{}, fmt.Errorf("%w: amount must be positive", domain.ErrInvalidAmount)
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		return domain.LedgerTransaction{}, fmt.Errorf("%w: Idempotency-Key header is required", domain.ErrInvalidRule)
	}

	var out domain.LedgerTransaction
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		ltx, err := s.MoveWalletToMainTx(ctx, tx, userID, walletID, amountKobo, idempotencyKey)
		if err != nil {
			return err
		}
		out = ltx
		return nil
	})
	return out, err
}

func (s *APIService) MoveWalletToMainTx(ctx context.Context, tx repository.TxStore, userID, walletID string, amountKobo domain.Kobo, idempotencyKey string) (domain.LedgerTransaction, error) {
	// Check ownership BEFORE validating amount/eligibility so cross-user calls always return 404.
	srcWallet, err := tx.GetWalletByID(ctx, userID, walletID)
	if err != nil {
		return domain.LedgerTransaction{}, err
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		return domain.LedgerTransaction{}, fmt.Errorf("%w: Idempotency-Key header is required", domain.ErrValidation)
	}
	if amountKobo <= 0 || amountKobo > domain.MaxKoboAmount {
		return domain.LedgerTransaction{}, fmt.Errorf("%w: amount must be positive", domain.ErrInvalidAmount)
	}
	ledgerKey := "wallet_to_main:" + idempotencyKey

	profile, err := tx.GetProfile(ctx, userID)
	if err != nil {
		return domain.LedgerTransaction{}, err
	}
	if err := CheckFinancialEligibility(profile, ActionWalletToMain, amountKobo, s.limits); err != nil {
		return domain.LedgerTransaction{}, err
	}

	if existing, err := tx.GetLedgerTransactionByIdempotencyKey(ctx, ledgerKey); err == nil {
		return existing, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.LedgerTransaction{}, err
	}

	if srcWallet.WalletType == domain.WalletMain {
		return domain.LedgerTransaction{}, fmt.Errorf("%w: source wallet must be a goal/savings wallet", domain.ErrInvalidWallet)
	}
	if srcWallet.AvailableKobo < amountKobo {
		return domain.LedgerTransaction{}, domain.ErrInsufficientFunds
	}
	mainWallet, err := tx.GetOrCreateMainWallet(ctx, userID)
	if err != nil {
		return domain.LedgerTransaction{}, err
	}

	srcWallet.AvailableKobo -= amountKobo
	mainWallet.AvailableKobo += amountKobo
	if err := tx.UpdateWalletBalances(ctx, srcWallet); err != nil {
		return domain.LedgerTransaction{}, err
	}
	if err := tx.UpdateWalletBalances(ctx, mainWallet); err != nil {
		return domain.LedgerTransaction{}, err
	}

	walletLedgerAcc, err := tx.GetOrCreateWalletLedgerAccount(ctx, userID, srcWallet.ID)
	if err != nil {
		return domain.LedgerTransaction{}, err
	}
	mainAvailAcc, err := tx.GetOrCreateLedgerAccount(ctx, userID, domain.LedgerUserMainAvailable)
	if err != nil {
		return domain.LedgerTransaction{}, err
	}

	now := time.Now().UTC()
	ltx := domain.LedgerTransaction{
		ID:             generateServiceID("ltx"),
		UserID:         userID,
		IdempotencyKey: ledgerKey,
		Description:    "Internal move from wallet " + srcWallet.Name + " to main salary account",
		Reference:      srcWallet.ID,
		Entries: []domain.LedgerEntry{
			{LedgerAccountID: walletLedgerAcc.ID, EntryType: domain.EntryDebit, AmountKobo: amountKobo},
			{LedgerAccountID: mainAvailAcc.ID, EntryType: domain.EntryCredit, AmountKobo: amountKobo},
		},
		CreatedAt: now,
	}
	if err := tx.PostLedgerTransaction(ctx, ltx); err != nil {
		return domain.LedgerTransaction{}, err
	}
	if err := tx.CreateAuditLog(ctx, domain.AuditLog{
		UserID:       userID,
		ActorType:    "user",
		Action:       "wallet_moved_to_main",
		ResourceType: "wallet",
		ResourceID:   srcWallet.ID,
		Metadata:     map[string]any{"amount_kobo": amountKobo},
	}); err != nil {
		return domain.LedgerTransaction{}, err
	}
	return ltx, nil
}

// RunIdempotent executes fn atomically with DB-backed Idempotency-Key persistence and request-hash verification.
func (s *APIService) RunIdempotent(ctx context.Context, userID, endpoint, key, reqHash string, fn func(tx repository.TxStore) (int, []byte, error)) (int, []byte, bool, error) {
	if strings.TrimSpace(key) == "" {
		return 0, nil, false, fmt.Errorf("%w: Idempotency-Key header is required", domain.ErrInvalidRule)
	}
	var statusCode int
	var respBody []byte
	var replayed bool
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		if err := tx.AcquireIdempotencyLock(ctx, userID, endpoint, key); err != nil {
			return err
		}
		if existing, err := tx.GetIdempotencyRecord(ctx, userID, endpoint, key); err == nil {
			if existing.RequestHash != reqHash {
				return domain.ErrIdempotencyConflict
			}
			statusCode = existing.StatusCode
			respBody = existing.ResponseBody
			replayed = true
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		sc, body, err := fn(tx)
		if err != nil {
			return err
		}
		if err := tx.SaveIdempotencyRecord(ctx, domain.IdempotencyRecord{
			UserID:       userID,
			Endpoint:     endpoint,
			Key:          key,
			RequestHash:  reqHash,
			StatusCode:   sc,
			ResponseBody: body,
		}); err != nil {
			return err
		}
		statusCode = sc
		respBody = body
		return nil
	})
	return statusCode, respBody, replayed, err
}

// --- Notifications (FR-24) ---

func (s *APIService) ListNotifications(ctx context.Context, userID string, limit, offset int) ([]domain.Notification, error) {
	var out []domain.Notification
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		ns, err := tx.ListNotifications(ctx, userID, limit, offset)
		if err != nil {
			return err
		}
		out = ns
		return nil
	})
	return out, err
}

func (s *APIService) MarkNotificationRead(ctx context.Context, userID, notificationID string) error {
	return s.store.WithTx(ctx, func(tx repository.TxStore) error {
		return tx.MarkNotificationRead(ctx, userID, notificationID)
	})
}

func (s *APIService) GetNotificationPreferences(ctx context.Context, userID string) (domain.NotificationPreferences, error) {
	var out domain.NotificationPreferences
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		p, err := tx.GetNotificationPreferences(ctx, userID)
		if err != nil {
			return err
		}
		out = p
		return nil
	})
	return out, err
}

func (s *APIService) UpdateNotificationPreferences(ctx context.Context, prefs domain.NotificationPreferences) (domain.NotificationPreferences, error) {
	var out domain.NotificationPreferences
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		p, err := tx.UpsertNotificationPreferences(ctx, prefs)
		if err != nil {
			return err
		}
		out = p
		return nil
	})
	return out, err
}

// --- Admin (FR-29..32) ---

type AdminUserDetail struct {
	Profile       domain.Profile
	SalaryAccount *domain.CollectionAccount
	Wallets       []domain.Wallet
	Beneficiaries []domain.Beneficiary
	SplitRules    []domain.SplitRule
	Executions    []domain.PayCycle
}

func (s *APIService) AdminListUsers(ctx context.Context, adminID string, filter repository.AdminUserFilter) (domain.AdminPlatformStats, []domain.AdminUserSummary, int, error) {
	var stats domain.AdminPlatformStats
	var users []domain.AdminUserSummary
	var total int
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		st, err := tx.AdminGetPlatformStats(ctx)
		if err != nil {
			return err
		}
		us, cnt, err := tx.AdminListUsers(ctx, filter)
		if err != nil {
			return err
		}
		stats = st
		users = us
		total = cnt
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       adminID,
			ActorType:    "user",
			Action:       "admin_list_users",
			ResourceType: "profile",
			Metadata:     map[string]any{"result_count": len(us)},
		})
	})
	return stats, users, total, err
}

func (s *APIService) AdminGetUserDetail(ctx context.Context, adminID, targetUserID string) (AdminUserDetail, error) {
	var detail AdminUserDetail
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		p, err := tx.GetProfile(ctx, targetUserID)
		if err != nil {
			return err
		}
		detail.Profile = p
		if ca, err := tx.GetCollectionAccount(ctx, targetUserID); err == nil {
			detail.SalaryAccount = &ca
		}
		detail.Wallets, _ = tx.ListWallets(ctx, targetUserID)
		detail.Beneficiaries, _ = tx.ListBeneficiaries(ctx, targetUserID)
		detail.SplitRules, _ = tx.ListSplitRules(ctx, targetUserID, "")
		detail.Executions, _ = tx.ListPayCycles(ctx, targetUserID, 20, 0)
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       adminID,
			ActorType:    "user",
			Action:       "admin_view_user_detail",
			ResourceType: "profile",
			ResourceID:   targetUserID,
		})
	})
	return detail, err
}

func (s *APIService) AdminListSalaryTransactions(ctx context.Context, adminID string, filter repository.AdminSalaryFilter) ([]domain.IncomingPayment, int, error) {
	var out []domain.IncomingPayment
	var total int
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		ps, cnt, err := tx.AdminListSalaryTransactions(ctx, filter)
		if err != nil {
			return err
		}
		out = ps
		total = cnt
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       adminID,
			ActorType:    "user",
			Action:       "admin_list_salary_transactions",
			ResourceType: "incoming_payment",
			Metadata:     map[string]any{"result_count": len(ps)},
		})
	})
	return out, total, err
}

func (s *APIService) AdminReconcileLedger(ctx context.Context, adminID string) (domain.ReconciliationReport, error) {
	var report domain.ReconciliationReport
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		r, err := tx.ReconcileLedger(ctx)
		if err != nil {
			return err
		}
		if lastSweep, err := tx.GetLastSuccessfulSweepAt(ctx); err == nil {
			r.LastSuccessfulSweepAt = lastSweep
		}
		report = r
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       adminID,
			ActorType:    "user",
			Action:       "admin_reconcile_ledger",
			ResourceType: "ledger",
			Metadata: map[string]any{
				"checked_users":           r.CheckedUsers,
				"checked_wallets":         r.CheckedWallets,
				"unbalanced_transactions": r.UnbalancedTxCount,
				"mismatch_count":          r.MismatchCount,
			},
		})
	})
	return report, err
}

// --- Dev-only Simulate Pay-In Stub ---

// DevSimulatePayIn creates a confirmed incoming payment and triggers the automatic split.
// Only permitted when APP_ENV=development.
func (s *APIService) DevSimulatePayIn(ctx context.Context, userID string, amountKobo domain.Kobo, providerRef string) (ProcessSalaryResult, error) {
	if s.appEnv != "development" {
		return ProcessSalaryResult{}, domain.ErrNotFound
	}
	if amountKobo <= 0 || amountKobo > domain.MaxKoboAmount {
		return ProcessSalaryResult{}, fmt.Errorf("%w: amount_kobo must be positive", domain.ErrInvalidAmount)
	}
	if strings.TrimSpace(providerRef) == "" {
		providerRef = "dev_stub_" + generateServiceID("payin")
	}

	now := time.Now().UTC()
	paymentID := generateServiceID("inc")
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		ca, err := tx.GetCollectionAccount(ctx, userID)
		if err != nil {
			return fmt.Errorf("%w: user has no collection account", domain.ErrNotFound)
		}
		return tx.SaveIncomingPayment(ctx, domain.IncomingPayment{
			ID:                  paymentID,
			UserID:              userID,
			CollectionAccountID: ca.ID,
			Provider:            "dev_stub",
			ProviderReference:   providerRef,
			AmountKobo:          amountKobo,
			Currency:            "NGN",
			Status:              "confirmed",
			ConfirmedAt:         &now,
			CreatedAt:           now,
		})
	})
	if err != nil {
		return ProcessSalaryResult{}, err
	}

	return s.payCycleSvc.ProcessIncomingSalary(ctx, ProcessSalaryInput{
		UserID:            userID,
		IncomingPaymentID: paymentID,
		IdempotencyKey:    "auto:" + paymentID,
		TriggerType:       domain.TriggerAutomatic,
	})
}

// AdminSimulatePayIn creates a confirmed simulated incoming payment ("monnify-sandbox-simulated" / "SIM-<uuid>")
// for a KYC-approved user with a provisioned salary account and runs the standard automatic split pipeline.
func (s *APIService) AdminSimulatePayIn(ctx context.Context, adminID, targetUserID string, amountKobo domain.Kobo) (ProcessSalaryResult, error) {
	var res ProcessSalaryResult
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		var txErr error
		res, txErr = s.AdminSimulatePayInTx(ctx, tx, adminID, targetUserID, amountKobo)
		return txErr
	})
	return res, err
}

func (s *APIService) AdminSimulatePayInTx(ctx context.Context, tx repository.TxStore, adminID, targetUserID string, amountKobo domain.Kobo) (ProcessSalaryResult, error) {
	if strings.TrimSpace(targetUserID) == "" {
		return ProcessSalaryResult{}, fmt.Errorf("%w: user_id is required", domain.ErrInvalidAmount)
	}
	if amountKobo <= 0 || amountKobo > domain.MaxKoboAmount {
		return ProcessSalaryResult{}, fmt.Errorf("%w: amount_kobo must be between 1 and %d", domain.ErrInvalidAmount, domain.MaxKoboAmount)
	}

	now := time.Now().UTC()
	paymentID := generateServiceID("inc")
	providerRef := "SIM-" + repository.NewUUID()

	profile, err := tx.GetProfile(ctx, targetUserID)
	if err != nil {
		return ProcessSalaryResult{}, err
	}
	if !profile.KYCStatus.IsApproved() {
		return ProcessSalaryResult{}, domain.ErrKYCRequired
	}
	ca, err := tx.GetCollectionAccount(ctx, targetUserID)
	if err != nil {
		return ProcessSalaryResult{}, fmt.Errorf("%w: user must have a provisioned salary account", domain.ErrConflict)
	}
	if err := tx.SaveIncomingPayment(ctx, domain.IncomingPayment{
		ID:                  paymentID,
		UserID:              targetUserID,
		CollectionAccountID: ca.ID,
		Provider:            "monnify-sandbox-simulated",
		ProviderReference:   providerRef,
		AmountKobo:          amountKobo,
		Currency:            "NGN",
		Status:              "confirmed",
		ConfirmedAt:         &now,
		CreatedAt:           now,
	}); err != nil {
		return ProcessSalaryResult{}, err
	}
	if err := tx.CreateAuditLog(ctx, domain.AuditLog{
		UserID:       adminID,
		ActorType:    "user",
		Action:       "admin_simulate_payin",
		ResourceType: "incoming_payment",
		ResourceID:   paymentID,
		Metadata: map[string]any{
			"target_user_id":     targetUserID,
			"amount_kobo":        int64(amountKobo),
			"provider":           "monnify-sandbox-simulated",
			"provider_reference": providerRef,
		},
		CreatedAt: now,
	}); err != nil {
		return ProcessSalaryResult{}, err
	}

	return s.payCycleSvc.ProcessIncomingSalaryTx(ctx, tx, ProcessSalaryInput{
		UserID:            targetUserID,
		IncomingPaymentID: paymentID,
		IdempotencyKey:    "auto:" + paymentID,
		TriggerType:       domain.TriggerAutomatic,
	})
}

type SimulatedPayInRun struct {
	Payment     domain.IncomingPayment      `json:"payment"`
	PayCycle    *domain.PayCycle            `json:"pay_cycle,omitempty"`
	Allocations []domain.PayCycleAllocation `json:"allocations,omitempty"`
	Source      string                      `json:"source"`
	IsSimulated bool                        `json:"is_simulated"`
}

func (s *APIService) AdminListSimulatedPayIns(ctx context.Context, adminID string, limit, offset int) ([]SimulatedPayInRun, int, error) {
	var runs []SimulatedPayInRun
	var total int
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		payments, cnt, err := tx.AdminListSalaryTransactions(ctx, repository.AdminSalaryFilter{
			Provider: "monnify-sandbox-simulated",
			Limit:    limit,
			Offset:   offset,
		})
		if err != nil {
			return err
		}
		total = cnt
		runs = make([]SimulatedPayInRun, 0, len(payments))
		for _, p := range payments {
			run := SimulatedPayInRun{
				Payment:     p,
				Source:      "Simulated (sandbox)",
				IsSimulated: true,
			}
			if pc, pcErr := tx.GetPayCycleByIncomingPayment(ctx, p.ID); pcErr == nil {
				run.PayCycle = &pc
				if allocs, aErr := tx.ListPayCycleAllocations(ctx, p.UserID, pc.ID); aErr == nil {
					run.Allocations = allocs
				}
			}
			runs = append(runs, run)
		}
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       adminID,
			ActorType:    "user",
			Action:       "admin_list_simulated_payins",
			ResourceType: "incoming_payment",
			Metadata:     map[string]any{"result_count": len(runs)},
		})
	})
	return runs, total, err
}
