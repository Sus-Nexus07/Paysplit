export const MAX_KOBO_AMOUNT = 1_000_000_000_000 // ₦10,000,000,000.00

export class MoneyParseError extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'MoneyParseError'
  }
}

/**
 * Parses a Naira string (e.g. "50000", "50,000.50", "₦1,200.05") into integer kobo
 * without using floating-point arithmetic. Rejects negative values and > 2 decimal places.
 */
export function parseNairaToKobo(input: string): number {
  const cleaned = input
    .trim()
    .replace(/^NGN\s*/i, '')
    .replace(/^₦\s*/, '')
    .replace(/,/g, '')
    .trim()

  if (!cleaned) {
    throw new MoneyParseError('Enter an amount in Naira')
  }
  if (cleaned.startsWith('-')) {
    throw new MoneyParseError('Amount cannot be negative')
  }
  if (!/^\d+(\.\d+)?$/.test(cleaned)) {
    throw new MoneyParseError('Enter a valid numeric amount')
  }

  const [wholeStr, fracStr = ''] = cleaned.split('.')
  if (fracStr.length > 2) {
    throw new MoneyParseError('Amount cannot have more than 2 decimal places')
  }

  const paddedFrac = (fracStr + '00').slice(0, 2)
  const koboBig = BigInt(wholeStr) * 100n + BigInt(paddedFrac)
  if (koboBig > BigInt(MAX_KOBO_AMOUNT)) {
    throw new MoneyParseError('Amount exceeds maximum supported limit')
  }
  return Number(koboBig)
}

/**
 * Formats integer kobo to a Nigerian Naira display string (e.g. 500000 -> "₦5,000.00")
 * using pure integer/BigInt arithmetic (no floats).
 */
export function formatKoboToNaira(kobo: number): string {
  if (!Number.isInteger(kobo)) {
    throw new MoneyParseError('Kobo amount must be an integer')
  }
  const negative = kobo < 0
  const abs = BigInt(negative ? -kobo : kobo)
  const whole = abs / 100n
  const frac = abs % 100n
  const wholeFormatted = whole.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  const fracFormatted = frac.toString().padStart(2, '0')
  return `${negative ? '-' : ''}₦${wholeFormatted}.${fracFormatted}`
}

/**
 * Parses a percentage string (e.g. "10", "12.5") to integer basis points (100% = 10000 bps)
 * without floating-point arithmetic.
 */
export function parsePercentToBps(input: string): number {
  const cleaned = input.trim().replace(/%$/, '').trim()
  if (!cleaned || !/^\d+(\.\d+)?$/.test(cleaned)) {
    throw new MoneyParseError('Enter a valid percentage')
  }
  const [wholeStr, fracStr = ''] = cleaned.split('.')
  if (fracStr.length > 2) {
    throw new MoneyParseError('Percentage cannot have more than 2 decimal places')
  }
  const paddedFrac = (fracStr + '00').slice(0, 2)
  const bps = Number(BigInt(wholeStr) * 100n + BigInt(paddedFrac))
  if (bps <= 0 || bps > 10000) {
    throw new MoneyParseError('Percentage must be between 0.01% and 100%')
  }
  return bps
}

export function formatBpsToPercent(bps: number): string {
  if (!Number.isInteger(bps) || bps < 0) {
    return '0%'
  }
  const whole = Math.floor(bps / 100)
  const frac = bps % 100
  if (frac === 0) return `${whole}%`
  if (frac % 10 === 0) return `${whole}.${frac / 10}%`
  return `${whole}.${frac.toString().padStart(2, '0')}%`
}
