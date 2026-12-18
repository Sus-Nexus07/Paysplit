export interface PasswordCheck {
  minLength: boolean
  hasLowercase: boolean
  hasUppercase: boolean
  hasDigit: boolean
  hasSymbol: boolean
  isValid: boolean
}

export function checkPasswordRequirements(password: string): PasswordCheck {
  const minLength = password.length >= 10
  const hasLowercase = /[a-z]/.test(password)
  const hasUppercase = /[A-Z]/.test(password)
  const hasDigit = /\d/.test(password)
  const hasSymbol = /[^A-Za-z0-9]/.test(password)
  return {
    minLength,
    hasLowercase,
    hasUppercase,
    hasDigit,
    hasSymbol,
    isValid: minLength && hasLowercase && hasUppercase && hasDigit && hasSymbol,
  }
}
