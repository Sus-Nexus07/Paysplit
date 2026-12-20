export interface MappedApiError {
  code: string
  status: number
  message: string
  existingRuleId?: string
  nextStep?: string
  isRetryable: boolean
}

export class ApiClientError extends Error {
  readonly code: string
  readonly status: number
  readonly details?: Record<string, unknown> | null

  constructor(code: string, status: number, message: string, details?: Record<string, unknown> | null) {
    super(message)
    this.name = 'ApiClientError'
    this.code = code
    this.status = status
    this.details = details
  }
}

export function mapApiError(err: unknown): MappedApiError {
  if (err instanceof ApiClientError) {
    const existingRuleId =
      typeof err.details?.existing_rule_id === 'string' ? err.details.existing_rule_id : undefined

    if (err.status === 429 || err.code === 'RATE_LIMIT_EXCEEDED') {
      return {
        code: err.code || 'RATE_LIMIT_EXCEEDED',
        status: 429,
        message: 'Too many requests right now. Please wait a moment and try again.',
        isRetryable: true,
      }
    }

    switch (err.code) {
      case 'KYC_REQUIRED':
        return {
          code: err.code,
          status: err.status,
          message: 'Identity verification (KYC) must be approved before you can perform this action.',
          nextStep: '/onboarding/kyc',
          isRetryable: false,
        }
      case 'RULE_ALREADY_EXISTS':
        return {
          code: err.code,
          status: err.status,
          message: 'This destination already has a split rule. Update the existing rule instead.',
          existingRuleId,
          nextStep: existingRuleId ? `/rules/${existingRuleId}` : '/rules',
          isRetryable: false,
        }
      case 'WALLET_NOT_EMPTY':
        return {
          code: err.code,
          status: err.status,
          message: 'This wallet still has funds or pending allocations. Move funds to your salary account before deleting.',
          isRetryable: false,
        }
      case 'PROVIDER_NOT_CONFIGURED':
        return {
          code: err.code,
          status: err.status,
          message: 'Banking partner integration is not configured yet. You can still set up your profile, wallets, and draft rules.',
          isRetryable: false,
        }
      case 'PROVIDER_UNAVAILABLE':
        return {
          code: err.code,
          status: err.status,
          message: 'Verification is temporarily unavailable. Your account is safe—please try again shortly.',
          isRetryable: true,
        }
      case 'BENEFICIARY_LOOKUP_UNAVAILABLE':
        return {
          code: err.code,
          status: err.status,
          message: 'Bank account verification is temporarily unavailable. Please try again shortly.',
          isRetryable: true,
        }
      case 'IDENTITY_REQUIRED':
        return {
          code: err.code,
          status: err.status,
          message: 'A valid 11-digit BVN or NIN is required to provision your salary account.',
          isRetryable: false,
        }
      case 'GATEWAY_REFUSED':
        return {
          code: err.code,
          status: err.status,
          message: 'The banking partner could not verify your identity details. Please check your BVN or NIN and try again.',
          isRetryable: true,
        }
      case 'INVALID_RECIPIENT':
        return {
          code: err.code,
          status: err.status,
          message: 'No bank account matches that bank and account number. Check the details and try again.',
          isRetryable: false,
        }
      case 'VALIDATION_ERROR':
      case 'INVALID_JSON':
        return {
          code: err.code,
          status: err.status,
          message: err.message || 'Please check the highlighted fields and try again.',
          isRetryable: false,
        }
      case 'UNAUTHORIZED':
        return {
          code: err.code,
          status: 401,
          message: 'Your session has expired. Please sign in again.',
          nextStep: '/signin',
          isRetryable: false,
        }
      default:
        return {
          code: err.code || 'API_ERROR',
          status: err.status,
          message: err.message || 'Something went wrong. Please try again.',
          isRetryable: err.status >= 500,
        }
    }
  }

  return {
    code: 'NETWORK_ERROR',
    status: 0,
    message: 'Unable to reach PaySplit. Check your internet connection and try again.',
    isRetryable: true,
  }
}
