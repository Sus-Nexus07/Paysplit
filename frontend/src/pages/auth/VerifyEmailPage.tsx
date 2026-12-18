import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useAuth } from '../../auth/auth-context'
import { AuthLayout } from '../../components/auth/AuthLayout'
import { Button } from '../../components/ui/Button'

export function VerifyEmailPage() {
  const { pendingVerificationEmail, user, resendVerification, signOut } = useAuth()
  const email = user?.email ?? pendingVerificationEmail ?? ''
  const [status, setStatus] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [sending, setSending] = useState(false)

  async function handleResend() {
    if (!email) {
      setError('No email address is available. Please sign up or sign in again.')
      return
    }
    setError(null)
    setStatus(null)
    setSending(true)
    try {
      await resendVerification(email)
      setStatus('Verification email sent. Please check your inbox and spam folder.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to resend verification email.')
    } finally {
      setSending(false)
    }
  }

  return (
    <AuthLayout
      title="Confirm your email"
      subtitle="We sent a verification link to your inbox"
      footer={<Link to="/signin">Back to Sign in</Link>}
    >
      <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
        <p style={{ margin: 0, fontSize: '0.9375rem', color: 'var(--color-gray-700)', textAlign: 'center' }}>
          {email
            ? `Click the confirmation link sent to ${email} before accessing your dashboard.`
            : 'Click the confirmation link in your email before accessing your dashboard.'}
        </p>

        {status ? (
          <div role="status" aria-live="polite" className="ps-alert ps-alert-success">
            {status}
          </div>
        ) : null}
        {error ? (
          <div role="alert" className="ps-alert ps-alert-error">
            {error}
          </div>
        ) : null}

        <Button type="button" size="lg" onClick={handleResend} loading={sending}>
          Resend verification email
        </Button>

        {user ? (
          <Button type="button" variant="outline" onClick={() => void signOut()}>
            Sign out
          </Button>
        ) : null}
      </div>
    </AuthLayout>
  )
}
