import { describe, expect, it } from 'vitest'
import { checkPasswordRequirements } from './password'

describe('password requirements (FR-01)', () => {
  it('accepts passwords with >= 10 chars, lower, upper, digit, and symbol', () => {
    const res = checkPasswordRequirements('PaySplit#2026')
    expect(res.isValid).toBe(true)
    expect(res.minLength).toBe(true)
    expect(res.hasLowercase).toBe(true)
    expect(res.hasUppercase).toBe(true)
    expect(res.hasDigit).toBe(true)
    expect(res.hasSymbol).toBe(true)
  })

  it('rejects passwords missing any required rule', () => {
    expect(checkPasswordRequirements('Short#1a').isValid).toBe(false)
    expect(checkPasswordRequirements('ALLUPPER#123').isValid).toBe(false)
    expect(checkPasswordRequirements('alllower#123').isValid).toBe(false)
    expect(checkPasswordRequirements('NoDigitsHere!').isValid).toBe(false)
    expect(checkPasswordRequirements('NoSymbols1234').isValid).toBe(false)
  })
})
