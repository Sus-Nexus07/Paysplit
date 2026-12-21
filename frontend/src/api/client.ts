import { getEnv } from '../config/env'
import { ApiClientError } from './errors'
import type {
  AdminPlatformStats,
  AdminSalaryTransaction,
  AdminSimulatePayInResponse,
  AdminSimulatedRun,
  AdminUserDetail,
  AdminUserSummary,
  AllocationPlan,
  ApiStatusResponse,
  BankInfo,
  Beneficiary,
  BeneficiaryCreateRequest,
  DashboardData,
  ErrorEnvelope,
  MeResponse,
  NotificationItem,
  NotificationPreferences,
  NotificationPreferencesUpdate,
  PayCycle,
  PayCycleAllocation,
  PendingKYCVerification,
  ProcessSalaryResult,
  ProfileUpdateRequest,
  ProvisionSalaryAccountRequest,
  ReconciliationReport,
  SalaryAccount,
  SplitRule,
  SplitRuleCreateRequest,
  StartKYCRequest,
  StartKYCResponse,
  SuccessEnvelope,
  TransactionListFilter,
  TransactionReceipt,
  TransactionRecord,
  UserProfile,
  Wallet,
  WalletCreateRequest,
} from './types'

const KNOWN_ARRAY_FIELDS = new Set([
  'wallets',
  'recent_splits',
  'recent_transactions',
  'setup_prompts',
  'accounts',
  'notifications',
  'transactions',
  'beneficiaries',
  'split_rules',
  'executions',
  'Allocations',
  'Skipped',
  'Transfers',
  'users',
  'salary_transactions',
  'findings',
  'verifications',
  'simulated_payins',
  'banks',
  'allocations',
])

function normalizeNullLists<T>(value: T): T {
  if (Array.isArray(value)) {
    return value.map((item) => normalizeNullLists(item)) as unknown as T
  }
  if (value && typeof value === 'object') {
    const obj = value as Record<string, unknown>
    const out: Record<string, unknown> = {}
    for (const [k, v] of Object.entries(obj)) {
      if (v === null && KNOWN_ARRAY_FIELDS.has(k)) {
        out[k] = []
      } else {
        out[k] = normalizeNullLists(v)
      }
    }
    return out as T
  }
  return value
}

export interface ApiClientOptions {
  baseUrl?: string
  getAccessToken: () => Promise<string | null>
  onUnauthorized?: () => Promise<void> | void
  fetchImpl?: typeof fetch
}

export class PaySplitApiClient {
  private readonly baseUrl: string
  private readonly getAccessToken: () => Promise<string | null>
  private readonly onUnauthorized?: () => Promise<void> | void
  private readonly fetchImpl: typeof fetch

  constructor(opts: ApiClientOptions) {
    this.baseUrl = (opts.baseUrl ?? getEnv().apiBaseUrl).replace(/\/+$/, '')
    this.getAccessToken = opts.getAccessToken
    this.onUnauthorized = opts.onUnauthorized
    this.fetchImpl = opts.fetchImpl ?? fetch.bind(globalThis)
  }

  private async request<T>(
    method: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE',
    path: string,
    body?: unknown,
    opts?: { idempotent?: boolean },
  ): Promise<T> {
    const token = await this.getAccessToken()
    const headers: Record<string, string> = {
      Accept: 'application/json',
    }
    if (token) {
      headers.Authorization = `Bearer ${token}`
    }
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json'
    }
    if (opts?.idempotent) {
      headers['Idempotency-Key'] = crypto.randomUUID()
    }

    const res = await this.fetchImpl(`${this.baseUrl}${path}`, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })

    if (res.status === 401 && this.onUnauthorized) {
      await this.onUnauthorized()
    }

    const text = await res.text()
    let parsed: SuccessEnvelope<T> | ErrorEnvelope | null = null
    if (text) {
      try {
        parsed = JSON.parse(text) as SuccessEnvelope<T> | ErrorEnvelope
      } catch {
        throw new ApiClientError('INVALID_RESPONSE', res.status, 'Unexpected response from server')
      }
    }

    if (!res.ok || !parsed || !parsed.success) {
      const errObj = parsed && !parsed.success ? parsed.error : undefined
      throw new ApiClientError(
        errObj?.code ?? `HTTP_${res.status}`,
        res.status,
        errObj?.message ?? `Request failed (${res.status})`,
        errObj?.details,
      )
    }

    return normalizeNullLists(parsed.data)
  }

  // Status
  getStatus() {
    return this.request<ApiStatusResponse>('GET', '/api/v1/status')
  }

  // Profile & Onboarding
  getMe() {
    return this.request<MeResponse>('GET', '/api/v1/me')
  }
  updateMyProfile(payload: ProfileUpdateRequest) {
    return this.request<UserProfile>('PATCH', '/api/v1/me/profile', payload)
  }
  startKyc(payload: StartKYCRequest) {
    return this.request<StartKYCResponse>('POST', '/api/v1/kyc/start', payload)
  }
  provisionSalaryAccount(payload: ProvisionSalaryAccountRequest) {
    return this.request<SalaryAccount>('POST', '/api/v1/salary-account/provision', payload)
  }
  getMySalaryAccount() {
    return this.request<SalaryAccount>('GET', '/api/v1/me/salary-account')
  }
  exportUserData() {
    return this.request<Record<string, unknown>>('GET', '/api/v1/me/export')
  }

  // Dashboard
  getDashboard() {
    return this.request<DashboardData>('GET', '/api/v1/dashboard')
  }

  // Wallets
  listWallets() {
    return this.request<{ wallets: Wallet[] }>('GET', '/api/v1/wallets')
  }
  createWallet(payload: WalletCreateRequest) {
    return this.request<Wallet>('POST', '/api/v1/wallets', payload)
  }
  getWallet(id: string) {
    return this.request<{ wallet: Wallet; split_rule: SplitRule | null }>('GET', `/api/v1/wallets/${encodeURIComponent(id)}`)
  }
  updateWallet(id: string, payload: WalletCreateRequest) {
    return this.request<Wallet>('PATCH', `/api/v1/wallets/${encodeURIComponent(id)}`, payload)
  }
  deleteWallet(id: string) {
    return this.request<{ deleted: boolean }>('DELETE', `/api/v1/wallets/${encodeURIComponent(id)}`)
  }
  moveWalletToMain(id: string, amountKobo: number) {
    return this.request<unknown>(
      'POST',
      `/api/v1/wallets/${encodeURIComponent(id)}/move-to-main`,
      { amount_kobo: amountKobo },
      { idempotent: true },
    )
  }

  // Banks & Beneficiaries
  listBanks(currency = 'NGN') {
    return this.request<{ banks: BankInfo[] }>('GET', `/api/v1/banks?currency=${encodeURIComponent(currency)}`)
  }
  lookupBeneficiary(bankCode: string, accountNumber: string) {
    return this.request<{ account_name: string }>('POST', '/api/v1/beneficiaries/lookup', {
      bank_code: bankCode,
      account_number: accountNumber,
    })
  }
  listBeneficiaries() {
    return this.request<{ beneficiaries: Beneficiary[] }>('GET', '/api/v1/beneficiaries')
  }
  createBeneficiary(payload: BeneficiaryCreateRequest) {
    return this.request<Beneficiary>('POST', '/api/v1/beneficiaries', payload)
  }
  getBeneficiary(id: string) {
    return this.request<{ beneficiary: Beneficiary; split_rule: SplitRule | null }>(
      'GET',
      `/api/v1/beneficiaries/${encodeURIComponent(id)}`,
    )
  }
  updateBeneficiary(id: string, payload: BeneficiaryCreateRequest) {
    return this.request<Beneficiary>('PATCH', `/api/v1/beneficiaries/${encodeURIComponent(id)}`, payload)
  }
  deleteBeneficiary(id: string) {
    return this.request<{ deleted: boolean }>('DELETE', `/api/v1/beneficiaries/${encodeURIComponent(id)}`)
  }

  // Split Rules
  listSplitRules(status?: 'draft' | 'active' | 'paused') {
    const qs = status ? `?status=${encodeURIComponent(status)}` : ''
    return this.request<{ split_rules: SplitRule[] }>('GET', `/api/v1/split-rules${qs}`)
  }
  createSplitRule(payload: SplitRuleCreateRequest) {
    return this.request<SplitRule>('POST', '/api/v1/split-rules', payload)
  }
  getSplitRule(id: string) {
    return this.request<SplitRule>('GET', `/api/v1/split-rules/${encodeURIComponent(id)}`)
  }
  updateSplitRule(id: string, payload: Partial<SplitRuleCreateRequest>) {
    return this.request<SplitRule>('PATCH', `/api/v1/split-rules/${encodeURIComponent(id)}`, payload)
  }
  activateSplitRule(id: string) {
    return this.request<SplitRule>('POST', `/api/v1/split-rules/${encodeURIComponent(id)}/activate`)
  }
  pauseSplitRule(id: string) {
    return this.request<SplitRule>('POST', `/api/v1/split-rules/${encodeURIComponent(id)}/pause`)
  }
  resumeSplitRule(id: string) {
    return this.request<SplitRule>('POST', `/api/v1/split-rules/${encodeURIComponent(id)}/resume`)
  }
  deleteSplitRule(id: string) {
    return this.request<{ deleted: boolean }>('DELETE', `/api/v1/split-rules/${encodeURIComponent(id)}`)
  }

  // Splits & Run Now
  listExecutions(limit = 20, offset = 0) {
    return this.request<{ executions: PayCycle[]; limit: number; offset: number }>(
      'GET',
      `/api/v1/splits/executions?limit=${limit}&offset=${offset}`,
    )
  }
  getExecutionDetail(id: string) {
    return this.request<{ execution: PayCycle; allocations: PayCycleAllocation[] }>(
      'GET',
      `/api/v1/splits/executions/${encodeURIComponent(id)}`,
    )
  }
  previewRunNow() {
    return this.request<AllocationPlan>('GET', '/api/v1/splits/run-now/preview')
  }
  executeRunNow() {
    return this.request<ProcessSalaryResult>('POST', '/api/v1/splits/run-now', {}, { idempotent: true })
  }

  // Transactions, Receipts & Statements
  listTransactions(filter: TransactionListFilter = {}) {
    const params = new URLSearchParams()
    if (filter.type) params.set('type', filter.type)
    if (filter.status) params.set('status', filter.status)
    if (filter.wallet_id) params.set('wallet_id', filter.wallet_id)
    if (filter.beneficiary_id) params.set('beneficiary_id', filter.beneficiary_id)
    if (filter.search) params.set('search', filter.search)
    if (filter.from) params.set('from', filter.from)
    if (filter.to) params.set('to', filter.to)
    if (filter.limit !== undefined) params.set('limit', String(filter.limit))
    if (filter.offset !== undefined) params.set('offset', String(filter.offset))
    const qs = params.toString()
    return this.request<{ transactions: TransactionRecord[]; total: number; limit: number; offset: number }>(
      'GET',
      `/api/v1/transactions${qs ? `?${qs}` : ''}`,
    )
  }
  getTransactionDetail(id: string) {
    return this.request<TransactionRecord>('GET', `/api/v1/transactions/${encodeURIComponent(id)}`)
  }
  getTransactionReceipt(id: string) {
    return this.request<TransactionReceipt>('GET', `/api/v1/transactions/${encodeURIComponent(id)}/receipt`)
  }
  async downloadStatementCsv(from?: string, to?: string): Promise<string> {
    const params = new URLSearchParams({ format: 'csv' })
    if (from) params.set('from', from)
    if (to) params.set('to', to)
    const token = await this.getAccessToken()
    const headers: Record<string, string> = { Accept: 'text/csv' }
    if (token) headers.Authorization = `Bearer ${token}`
    const res = await this.fetchImpl(`${this.baseUrl}/api/v1/statements?${params.toString()}`, {
      method: 'GET',
      headers,
    })
    if (res.status === 401 && this.onUnauthorized) {
      await this.onUnauthorized()
    }
    const text = await res.text()
    if (!res.ok) {
      try {
        const parsed = JSON.parse(text) as ErrorEnvelope
        throw new ApiClientError(
          parsed.error?.code ?? `HTTP_${res.status}`,
          res.status,
          parsed.error?.message ?? `Request failed (${res.status})`,
          parsed.error?.details,
        )
      } catch (err) {
        if (err instanceof ApiClientError) throw err
        throw new ApiClientError(`HTTP_${res.status}`, res.status, `Statement download failed (${res.status})`)
      }
    }
    return text
  }

  // Notifications & Preferences
  listNotifications(limit = 30, offset = 0) {
    return this.request<{ notifications: NotificationItem[] }>(
      'GET',
      `/api/v1/notifications?limit=${limit}&offset=${offset}`,
    )
  }
  markNotificationRead(id: string) {
    return this.request<{ read: boolean }>('POST', `/api/v1/notifications/${encodeURIComponent(id)}/read`)
  }
  getNotificationPreferences() {
    return this.request<NotificationPreferences>('GET', '/api/v1/notifications/preferences')
  }
  updateNotificationPreferences(payload: NotificationPreferencesUpdate) {
    return this.request<NotificationPreferences>('PUT', '/api/v1/notifications/preferences', payload)
  }

  // Admin
  adminListUsers(opts: { search?: string; kyc_status?: string; limit?: number; offset?: number } = {}) {
    const params = new URLSearchParams()
    if (opts.search) params.set('search', opts.search)
    if (opts.kyc_status) params.set('kyc_status', opts.kyc_status)
    if (opts.limit !== undefined) params.set('limit', String(opts.limit))
    if (opts.offset !== undefined) params.set('offset', String(opts.offset))
    const qs = params.toString()
    return this.request<{ stats: AdminPlatformStats; users: AdminUserSummary[]; total: number; limit: number; offset: number }>(
      'GET',
      `/api/v1/admin/users${qs ? `?${qs}` : ''}`,
    )
  }
  adminGetUserDetail(id: string) {
    return this.request<AdminUserDetail>('GET', `/api/v1/admin/users/${encodeURIComponent(id)}`)
  }
  adminListSalaryTransactions(opts: { user_id?: string; status?: string; limit?: number; offset?: number } = {}) {
    const params = new URLSearchParams()
    if (opts.user_id) params.set('user_id', opts.user_id)
    if (opts.status) params.set('status', opts.status)
    if (opts.limit !== undefined) params.set('limit', String(opts.limit))
    if (opts.offset !== undefined) params.set('offset', String(opts.offset))
    const qs = params.toString()
    return this.request<{ salary_transactions: AdminSalaryTransaction[]; total: number; limit: number; offset: number }>(
      'GET',
      `/api/v1/admin/salary-transactions${qs ? `?${qs}` : ''}`,
    )
  }
  adminReconcileLedger() {
    return this.request<ReconciliationReport>('GET', '/api/v1/admin/reconciliation')
  }
  adminListSimulatedPayIns(limit = 20, offset = 0) {
    return this.request<{ simulated_payins: AdminSimulatedRun[]; total: number; limit: number; offset: number }>(
      'GET',
      `/api/v1/admin/simulate-payin?limit=${limit}&offset=${offset}`,
    )
  }
  adminSimulatePayIn(userId: string, amountKobo: number) {
    return this.request<AdminSimulatePayInResponse>(
      'POST',
      '/api/v1/admin/simulate-payin',
      { user_id: userId, amount_kobo: amountKobo },
      { idempotent: true },
    )
  }
  adminListPendingKYC(limit = 20, offset = 0) {
    return this.request<{ verifications: PendingKYCVerification[]; total: number; limit: number; offset: number }>(
      'GET',
      `/api/v1/admin/kyc/pending?limit=${limit}&offset=${offset}`,
    )
  }
  adminApproveKYC(id: string) {
    return this.request<PendingKYCVerification>('POST', `/api/v1/admin/kyc/${encodeURIComponent(id)}/approve`)
  }
  adminRejectKYC(id: string, reason: string) {
    return this.request<PendingKYCVerification>('POST', `/api/v1/admin/kyc/${encodeURIComponent(id)}/reject`, {
      reason,
    })
  }
}
