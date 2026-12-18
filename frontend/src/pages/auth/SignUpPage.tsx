import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '../../auth/auth-context'
import { checkPasswordRequirements } from '../../lib/password'

export function SignUpPage() {
  const { signUp } = useAuth()
  const navigate = useNavigate()
  const [firstName, setFirstName] = useState('')
  const [lastName, setLastName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const pwCheck = checkPasswordRequirements(password)

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)

    if (!firstName.trim() || !lastName.trim()) {
      setError('First name and last name are required.')
      return
    }
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) {
      setError('Enter a valid email address.')
      return
    }
    if (!pwCheck.isValid) {
      setError('Password does not meet all security requirements.')
      return
    }
    if (password !== confirmPassword) {
      setError('Passwords do not match.')
      return
    }

    setSubmitting(true)
    try {
      const { needsVerification } = await signUp({
        firstName,
        lastName,
        email,
        password,
      })
      navigate(needsVerification ? '/verify-email' : '/dashboard', { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to complete registration.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <main>
      <h1>Create PaySplit Account</h1>
      <form onSubmit={handleSubmit} noValidate>
        <div>
          <label htmlFor="signup-first-name">First name</label>
          <input
            id="signup-first-name"
            type="text"
            required
            value={firstName}
            onChange={(e) => setFirstName(e.target.value)}
            autoComplete="given-name"
          />
        </div>
        <div>
          <label htmlFor="signup-last-name">Last name</label>
          <input
            id="signup-last-name"
            type="text"
            required
            value={lastName}
            onChange={(e) => setLastName(e.target.value)}
            autoComplete="family-name"
          />
        </div>
        <div>
          <label htmlFor="signup-email">Email</label>
          <input
            id="signup-email"
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoComplete="email"
          />
        </div>
        <div>
          <label htmlFor="signup-password">Password</label>
          <input
            id="signup-password"
            type="password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="new-password"
            aria-describedby="password-requirements"
          />
          <ul id="password-requirements" aria-live="polite">
            <li data-met={pwCheck.minLength}>
              {pwCheck.minLength ? '[OK]' : '[ ]'} At least 10 characters
            </li>
            <li data-met={pwCheck.hasLowercase}>
              {pwCheck.hasLowercase ? '[OK]' : '[ ]'} At least one lowercase letter
            </li>
            <li data-met={pwCheck.hasUppercase}>
              {pwCheck.hasUppercase ? '[OK]' : '[ ]'} At least one uppercase letter
            </li>
            <li data-met={pwCheck.hasDigit}>
              {pwCheck.hasDigit ? '[OK]' : '[ ]'} At least one number
            </li>
            <li data-met={pwCheck.hasSymbol}>
              {pwCheck.hasSymbol ? '[OK]' : '[ ]'} At least one symbol
            </li>
          </ul>
        </div>
        <div>
          <label htmlFor="signup-confirm-password">Confirm password</label>
          <input
            id="signup-confirm-password"
            type="password"
            required
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            autoComplete="new-password"
          />
        </div>
        {error && (
          <p role="alert" aria-live="assertive">
            {error}
          </p>
        )}
        <button type="submit" disabled={submitting}>
          {submitting ? 'Creating account...' : 'Create account'}
        </button>
      </form>
      <p>
        Already have an account? <Link to="/signin">Sign in</Link>
      </p>
    </main>
  )
}
