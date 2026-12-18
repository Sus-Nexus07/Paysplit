import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '../../auth/auth-context'
import { AuthLayout } from '../../components/auth/AuthLayout'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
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

  const check = checkPasswordRequirements(password)
  const passwordValid = check.isValid
  const rules = [
    { id: 'len', label: 'At least 10 characters', met: check.minLength },
    { id: 'lower', label: 'One lowercase letter', met: check.hasLowercase },
    { id: 'upper', label: 'One uppercase letter', met: check.hasUppercase },
    { id: 'digit', label: 'One number', met: check.hasDigit },
    { id: 'symbol', label: 'One symbol', met: check.hasSymbol },
  ]

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)

    if (!firstName.trim() || !lastName.trim() || !email.trim()) {
      setError('First name, last name, and email are required.')
      return
    }
    if (!passwordValid) {
      setError('Password does not meet all security requirements.')
      return
    }
    if (password !== confirmPassword) {
      setError('Passwords do not match.')
      return
    }

    setSubmitting(true)
    try {
      const result = await signUp({
        firstName: firstName.trim(),
        lastName: lastName.trim(),
        email: email.trim(),
        password,
      })
      if (result.needsVerification) {
        navigate('/verify-email', { replace: true })
      } else {
        navigate('/dashboard', { replace: true })
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to create account.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AuthLayout
      title="Create your PaySplit account"
      subtitle="Automate your salary partitions in minutes"
      footer={
        <>
          Already have an account? <Link to="/signin">Sign in</Link>
        </>
      }
    >
      <form onSubmit={handleSubmit} noValidate style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
        {error ? (
          <div role="alert" className="ps-alert ps-alert-error">
            {error}
          </div>
        ) : null}

        <div className="ps-grid-2">
          <Input
            label="First name"
            autoComplete="given-name"
            placeholder="Ada"
            value={firstName}
            onChange={(e) => setFirstName(e.target.value)}
            required
          />
          <Input
            label="Last name"
            autoComplete="family-name"
            placeholder="Obi"
            value={lastName}
            onChange={(e) => setLastName(e.target.value)}
            required
          />
        </div>

        <Input
          label="Email"
          type="email"
          autoComplete="email"
          placeholder="ada@example.com"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          required
        />

        <Input
          label="Password"
          type="password"
          autoComplete="new-password"
          placeholder="Create a strong password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          required
        />

        <ul
          aria-label="Password requirements"
          style={{
            listStyle: 'none',
            padding: '0.75rem',
            margin: 0,
            background: 'var(--color-surface-muted)',
            border: '1px solid var(--color-gray-150)',
            borderRadius: 'var(--radius-sm)',
            fontSize: '0.8125rem',
            display: 'grid',
            gap: '0.25rem',
          }}
        >
          {rules.map((r) => (
            <li
              key={r.id}
              style={{ color: r.met ? 'var(--color-green-700)' : 'var(--color-gray-700)' }}
            >
              <span aria-hidden="true">{r.met ? '✓ ' : '○ '}</span>
              {r.label}
            </li>
          ))}
        </ul>

        <Input
          label="Confirm password"
          type="password"
          autoComplete="new-password"
          placeholder="Re-enter your password"
          value={confirmPassword}
          onChange={(e) => setConfirmPassword(e.target.value)}
          required
        />

        <Button type="submit" size="lg" loading={submitting}>
          Create account
        </Button>
      </form>
    </AuthLayout>
  )
}
