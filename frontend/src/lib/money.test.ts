import { describe, expect, it } from 'vitest'
import {
  MoneyParseError,
  formatBpsToPercent,
  formatKoboToNaira,
  parseNairaToKobo,
  parsePercentToBps,
} from './money'

describe('money module (integer kobo, zero floats)', () => {
  it('parses integer and decimal naira inputs accurately without float drift', () => {
    expect(parseNairaToKobo('5000')).toBe(500000)
    expect(parseNairaToKobo('₦600,000.00')).toBe(60000000)
    expect(parseNairaToKobo('19.99')).toBe(1999)
    expect(parseNairaToKobo('0.1')).toBe(10)
    expect(parseNairaToKobo('0.01')).toBe(1)
    expect(parseNairaToKobo('100000.55')).toBe(10000055)
  })

  it('rejects over-precision, negative values, and non-numeric input', () => {
    expect(() => parseNairaToKobo('10.123')).toThrow(MoneyParseError)
    expect(() => parseNairaToKobo('-500')).toThrow(MoneyParseError)
    expect(() => parseNairaToKobo('')).toThrow(MoneyParseError)
    expect(() => parseNairaToKobo('abc')).toThrow(MoneyParseError)
  })

  it('formats kobo to NGN cleanly', () => {
    expect(formatKoboToNaira(0)).toBe('₦0.00')
    expect(formatKoboToNaira(500000)).toBe('₦5,000.00')
    expect(formatKoboToNaira(60000055)).toBe('₦600,000.55')
    expect(formatKoboToNaira(-150)).toBe('-₦1.50')
    expect(() => formatKoboToNaira(10.5)).toThrow(MoneyParseError)
  })

  it('parses and formats basis points without floats', () => {
    expect(parsePercentToBps('10')).toBe(1000)
    expect(parsePercentToBps('12.5%')).toBe(1250)
    expect(parsePercentToBps('100')).toBe(10000)
    expect(() => parsePercentToBps('12.345')).toThrow(MoneyParseError)
    expect(() => parsePercentToBps('101')).toThrow(MoneyParseError)
    expect(formatBpsToPercent(1000)).toBe('10%')
    expect(formatBpsToPercent(1250)).toBe('12.5%')
    expect(formatBpsToPercent(1205)).toBe('12.05%')
  })
})
