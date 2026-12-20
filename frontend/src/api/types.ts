export type WalletCategory =
  | 'Savings'
  | 'Emergency'
  | 'Rent'
  | 'Bills'
  | 'Education'
  | 'Travel'
  | 'Investment'
  | 'Other'

export type BeneficiaryCategory =
  | 'Family'
  | 'Personal'
  | 'Rent'
  | 'Utilities'
  | 'Education'
  | 'Bills'
  | 'Other'

export type KYCStatus = 'unverified' | 'pending' | 'in_review' | 'approved' | 'verified' | 'rejected' | 'failed'

export interface StartKYCRequest {
  id_type: 'BVN' | 'NIN'
  id_number: string
  selfie: string
  provision?: boolean
}

export interface StartKYCResponse {
  verification_id: string
  status: KYCStatus
  display_status: string
  masked_id: string
  liveness_passed: boolean
  selfie_match: boolean
  failure_reason?: string
  salary_account_provisioned: boolean
  salary_account?: SalaryAccount
  provision_error?: string
}
export type RuleTargetType = 'savings' | 'beneficiary'
export type RuleAllocationType = 'fixed' | 'percentage'
export type RuleStatus = 'draft' | 'active' | 'paused'

export interface APIErrorPayload {
  code: string
  message: string
  details?: Record<string, unknown> | null
}

export interface SuccessEnvelope<T> {
  success: true
  data: T
}

export interface ErrorEnvelope {
  success: false
  error: APIErrorPayload
}

export interface UserProfile {
  id: string
  email: string
  full_name: string
  phone: string
  role: 'user' | 'admin'
  country: string
  expected_salary_day?: number | null
  kyc_status: KYCStatus
  kyc_display_status?: string
  created_at: string
  updated_at: string
}

export interface VirtualAccountBank {
  bank_code: string
  bank_name: string
  account_number: string
  account_name: string
}

export interface SalaryAccount {
  id: string
  user_id: string
  provider: string
  account_number: string
  bank_name: string
  bank_code: string
  account_name: string
  provider_reference: string
  status: 'pending' | 'active' | 'failed' | 'inactive' | 'suspended'
  accounts?: VirtualAccountBank[]
  created_at: string
  updated_at: string
}

export interface MeResponse {
  profile: UserProfile
  salary_account: SalaryAccount | null
  latest_kyc?: PendingKYCVerification | null
}

export interface Wallet {
  id: string
  user_id: string
  wallet_type: 'main' | 'savings'
  name: string
  category: string
  target_amount_kobo?: number | null
  description: string
  currency: 'NGN'
  available_kobo: number
  reserved_kobo: number
  created_at: string
  updated_at: string
}

export interface Beneficiary {
  id: string
  user_id: string
  name: string
  category: string
  bank_name: string
  bank_code: string
  account_number_masked: string
  account_name: string
  name_verified?: boolean
  narration: string
  status: string
  created_at: string
  updated_at: string
}

export interface SplitRule {
  id: string
  user_id: string
  name: string
  target_type: RuleTargetType
  wallet_id?: string | null
  beneficiary_id?: string | null
  allocation_type: RuleAllocationType
  fixed_amount_kobo?: number | null
  percentage_bps?: number | null
  priority: number
  status: RuleStatus
  created_at: string
  updated_at: string
}

export interface DashboardData {
  profile: UserProfile
  salary_account: SalaryAccount | null
  main_balance_kobo: number
  main_reserved_kobo: number
  period_label: string
  salary_received_kobo: number
  simulated_salary_kobo?: number
  salary_source_label?: string
  total_allocated_kobo: number
  total_wallet_balance_kobo: number
  remaining_salary_kobo: number
  unallocated_salary_kobo: number
  next_expected_salary_date: string | null
  next_expected_split_date: string | null
  wallets: Wallet[]
  recent_splits: PayCycle[]
  recent_transactions: TransactionRecord[]
  setup_prompts: string[]
}

export interface BankInfo {
  code: string
  name: string
  logo_url?: string
}

export interface ProvisionSalaryAccountRequest {
  identity_type: 'bvn' | 'nin'
  identity_number: string
}

export interface ProfileUpdateRequest {
  country: string
  phone: string
  expected_salary_day?: number | null
}

export interface WalletCreateRequest {
  name: string
  category: WalletCategory
  target_amount_kobo?: number | null
  description?: string
}

export interface BeneficiaryCreateRequest {
  name: string
  category: BeneficiaryCategory
  bank_name: string
  bank_code: string
  account_number: string
  account_name?: string
  name_verified?: boolean
  narration?: string
}

export interface SplitRuleCreateRequest {
  name: string
  target_type: RuleTargetType
  wallet_id?: string
  beneficiary_id?: string
  allocation_type: RuleAllocationType
  fixed_amount_kobo?: number
  percentage_bps?: number
  priority: number
  activate?: boolean
}

export interface TransactionRecord {
  id: string
  user_id: string
  pay_cycle_id?: string
  reference: string
  description: string
  type: string
  status: string
  sub_status?: string
  source?: string
  is_simulated?: boolean
  amount_kobo: number
  currency: string
  wallet_id?: string
  beneficiary_id?: string
  created_at: string
}

export interface TransactionListFilter {
  type?: string
  status?: string
  wallet_id?: string
  beneficiary_id?: string
  search?: string
  from?: string
  to?: string
  limit?: number
  offset?: number
}

export interface TransactionReceipt {
  transaction_id: string
  reference: string
  type: string
  description: string
  amount_kobo: number
  amount_naira: string
  currency: string
  status: string
  date: string
  source: string
  is_simulated: boolean
  destination?: string
  unverified_name?: boolean
  rule_name?: string
  pay_cycle_id?: string
  provider_reference?: string
  fee_kobo: number
}

export interface PayCycle {
  ID: string
  UserID: string
  IncomingPaymentID: string
  IdempotencyKey: string
  TriggerType: string
  Status: string
  TotalAmountKobo: number
  AllocatedKobo: number
  UnallocatedKobo: number
  CreatedAt: string
  CompletedAt?: string | null
}

export interface PayCycleAllocation {
  ID: string
  PayCycleID: string
  UserID: string
  SplitRuleID: string
  RuleName: string
  TargetType: RuleTargetType
  WalletID: string
  BeneficiaryID: string
  AllocationType: RuleAllocationType
  RequestedKobo: number
  ActualKobo: number
  Priority: number
  Status: string
  SkipReason: string
  TransferID: string
  CreatedAt: string
}

export interface PlannedAllocation {
  RuleID: string
  RuleName: string
  TargetType: RuleTargetType
  WalletID: string
  BeneficiaryID: string
  AmountKobo: number
  Priority: number
}

export interface SkippedAllocation {
  RuleID: string
  RuleName: string
  TargetType: RuleTargetType
  WalletID: string
  BeneficiaryID: string
  RequestedKobo: number
  AvailableKobo: number
  Reason: string
  Priority: number
}

export interface AllocationPlan {
  GrossAmountKobo: number
  TotalAllocatedKobo: number
  UnallocatedKobo: number
  Status: string
  Allocations: PlannedAllocation[]
  Skipped: SkippedAllocation[]
}

export interface TransferRecord {
  ID: string
  UserID: string
  PayCycleID: string
  BeneficiaryID: string
  SplitRuleID: string
  AmountKobo: number
  Provider: string
  ProviderReference: string
  FeeKobo: number
  Status: string
  SubStatus: string
  FailureReason: string
  CreatedAt: string
}

export interface ProcessSalaryResult {
  PayCycle: PayCycle
  Plan: AllocationPlan
  Transfers: TransferRecord[]
  KYCBlockedCount: number
  AlreadyProcessed: boolean
}

export interface NotificationItem {
  ID: string
  UserID: string
  Type: string
  Title: string
  Message: string
  Channel: string
  IsRead: boolean
  EmailSent: boolean
  CreatedAt: string
}

export interface NotificationPreferences {
  UserID: string
  EmailEnabled: boolean
  SalaryReceivedEmail: boolean
  DisbursementReceiptEmail: boolean
  FailedTransferEmail: boolean
  MonthlySummaryEmail: boolean
  InAppEnabled: boolean
  UpdatedAt: string
}

export interface NotificationPreferencesUpdate {
  email_enabled: boolean
  salary_received_email: boolean
  disbursement_receipt_email: boolean
  failed_transfer_email: boolean
  monthly_summary_email: boolean
  in_app_enabled: boolean
}

export interface AdminPlatformStats {
  TotalUsers: number
  VerifiedUsers: number
  UnverifiedUsers: number
  TotalConfirmedSalaryKobo: number
}

export interface AdminUserSummary {
  ID: string
  Email: string
  FullName: string
  Role: 'user' | 'admin'
  Country: string
  KYCStatus: KYCStatus
  HasSalaryAccount: boolean
  EligibleForPayIn: boolean
  CreatedAt: string
}

export interface AdminUserDetail {
  profile: UserProfile
  salary_account: SalaryAccount | null
  wallets: Wallet[]
  beneficiaries: Beneficiary[]
  split_rules: SplitRule[]
  executions: PayCycle[]
}

export interface AdminSalaryTransaction {
  ID: string
  UserID: string
  CollectionAccountID: string
  Provider: string
  ProviderReference: string
  AmountKobo: number
  FeeKobo: number
  AllocatedKobo: number
  Currency: string
  Status: string
  ConfirmedAt?: string | null
  CreatedAt: string
}

export interface ReconciliationFinding {
  user_id: string
  wallet_id?: string
  transfer_id?: string
  wallet_type: string
  field: string
  ledger_kobo: number
  projected_kobo: number
  difference_kobo: number
  note?: string
}

export interface ReconciliationReport {
  checked_users: number
  checked_wallets: number
  unbalanced_transactions: number
  mismatch_count: number
  total_provider_fees_kobo: number
  ledger_provider_fees_kobo: number
  polling_interval_seconds: number
  last_successful_sweep_at?: string | null
  findings: ReconciliationFinding[]
}

export interface AdminSimulatePayInResponse {
  source: string
  is_simulated: boolean
  provider: string
  pay_cycle_id: string
  incoming_payment_id: string
  allocated_kobo: number
  remaining_kobo: number
  status: string
}

export interface AdminSimulatedRun {
  IncomingPayment: AdminSalaryTransaction
  PayCycle?: PayCycle | null
  Allocations?: PayCycleAllocation[]
}

export interface PendingKYCVerification {
  ID: string
  UserID: string
  Provider: string
  VerificationType: string
  Status: KYCStatus
  ProviderReference: string
  MaskedIDNumber: string
  FailureReason: string
  CreatedAt: string
  UpdatedAt: string
}

export interface ApiStatusMode {
  payment_env: 'sandbox' | 'live'
  manual_kyc_review: boolean
  simulated_payins: boolean
  allow_unverified_beneficiary_names: boolean
}

export interface ApiStatusResponse {
  api_version: string
  currency: string
  unit: string
  mode?: ApiStatusMode
}
