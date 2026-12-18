import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '../../auth/auth-context'
import { AuthLayout } from '../../components/auth/AuthLayout'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { checkPasswordRequirements } from '../../lib/password'

export function ResetPasswordPage() {
  const { updatePassword } = useAuth()
  const navigate = useNavigate()
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const check = checkPasswordRequirements(password)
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
    if (!check.isValid) {
      setError('Password does not meet all security requirements.')
      return
    }
    if (password !== confirmPassword) {
      setError('Passwords do not match.')
      return
    }
    setSubmitting(true)
    try {
      await updatePassword(password)
      navigate('/signin', { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to update password.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AuthLayout title="Set a new password" subtitle="Choose a strong password for your PaySplit account">
      <form onSubmit={handleSubmit} noValidate style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
        {error ? (
          <div role="alert" className="ps-alert ps-alert-error">
            {error}
          </div>
        ) : null}

        <Input
          label="New password"
          type="password"
          autoComplete="new-password"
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
            <li key={r.id} style={{ color: r.met ? 'var(--color-green-700)' : 'var(--color-gray-700)' }}>
              <span aria-hidden="true">{r.met ? '✓ ' : '○ '}</span>
              {r.label}
            </li>
          ))}
        </ul>

        <Input
          label="Confirm new password"
          type="password"
          autoComplete="new-password"
          value={confirmPassword}
          onChange={(e) => setConfirmPassword(e.target.value)}
          required
        />

        <Button type="submit" size="lg" loading={submitting}>
          Update password
        </Button>
      </form>
    </AuthLayout>
  )
}
