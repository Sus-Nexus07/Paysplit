import { getEnv } from '../config/env'
import { ApiClientError } from './errors'
import type {
  BankInfo,
  Beneficiary,
  BeneficiaryCreateRequest,
  DashboardData,
  ErrorEnvelope,
  MeResponse,
  ProfileUpdateRequest,
  ProvisionSalaryAccountRequest,
  SalaryAccount,
  SplitRule,
  SplitRuleCreateRequest,
  StartKYCRequest,
  StartKYCResponse,
  SuccessEnvelope,
  UserProfile,
  Wallet,
  WalletCreateRequest,
} from './types'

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

    return parsed.data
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
}
