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
  recent_splits: unknown[]
  recent_transactions: unknown[]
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
