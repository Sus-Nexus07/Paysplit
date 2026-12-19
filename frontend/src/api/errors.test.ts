import { describe, expect, it } from 'vitest'
import { ApiClientError, mapApiError } from './errors'

describe('central API error mapper', () => {
  it('maps KYC_REQUIRED to an actionable onboarding next step', () => {
    const mapped = mapApiError(new ApiClientError('KYC_REQUIRED', 403, 'kyc required'))
    expect(mapped.code).toBe('KYC_REQUIRED')
    expect(mapped.nextStep).toBe('/onboarding/kyc')
    expect(mapped.message).toMatch(/KYC/i)
  })

  it('maps RULE_ALREADY_EXISTS with existing_rule_id for 409 redirect', () => {
    const mapped = mapApiError(
      new ApiClientError('RULE_ALREADY_EXISTS', 409, 'duplicate', { existing_rule_id: 'rule_42' }),
    )
    expect(mapped.existingRuleId).toBe('rule_42')
    expect(mapped.nextStep).toBe('/rules/rule_42')
  })

  it('maps WALLET_NOT_EMPTY, PROVIDER_NOT_CONFIGURED, PROVIDER_UNAVAILABLE, IDENTITY_REQUIRED, GATEWAY_REFUSED, INVALID_RECIPIENT', () => {
    expect(mapApiError(new ApiClientError('WALLET_NOT_EMPTY', 409, '')).message).toMatch(/Move funds/i)
    expect(mapApiError(new ApiClientError('PROVIDER_NOT_CONFIGURED', 503, '')).message).toMatch(/not configured/i)
    const unavail = mapApiError(new ApiClientError('PROVIDER_UNAVAILABLE', 503, ''))
    expect(unavail.message).toMatch(/temporarily unavailable/i)
    expect(unavail.isRetryable).toBe(true)
    expect(mapApiError(new ApiClientError('IDENTITY_REQUIRED', 422, '')).message).toMatch(/11-digit BVN or NIN/i)
    expect(mapApiError(new ApiClientError('GATEWAY_REFUSED', 422, '')).message).toMatch(/check your BVN or NIN/i)
    expect(mapApiError(new ApiClientError('INVALID_RECIPIENT', 422, '')).message).toMatch(/No bank account matches/i)
  })

  it('maps 429 rate limiting and network errors as retryable', () => {
    const rateLimited = mapApiError(new ApiClientError('RATE_LIMIT_EXCEEDED', 429, 'slow down'))
    expect(rateLimited.isRetryable).toBe(true)
    expect(rateLimited.status).toBe(429)

    const netErr = mapApiError(new TypeError('Failed to fetch'))
    expect(netErr.code).toBe('NETWORK_ERROR')
    expect(netErr.isRetryable).toBe(true)
  })
})
