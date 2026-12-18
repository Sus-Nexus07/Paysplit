import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useAuth } from '../../auth/auth-context'

export function VerifyEmailPage() {
  const { user, pendingVerificationEmail, resendVerification, signOut } = useAuth()
  const email = user?.email ?? pendingVerificationEmail ?? ''
  const [status, setStatus] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [sending, setSending] = useState(false)

  async function handleResend() {
    if (!email) return
    setError(null)
    setStatus(null)
    setSending(true)
    try {
      await resendVerification(email)
      setStatus('Verification email sent. Check your inbox and spam folder.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to resend verification email.')
    } finally {
      setSending(false)
    }
  }

  return (
    <main>
      <h1>Verify your email</h1>
      <p>
        We sent a verification link to <strong>{email || 'your email address'}</strong>. Confirm your email before
        continuing to your PaySplit dashboard.
      </p>
      {status && (
        <p role="status" aria-live="polite">
          {status}
        </p>
      )}
      {error && (
        <p role="alert" aria-live="assertive">
          {error}
        </p>
      )}
      <button type="button" onClick={handleResend} disabled={sending || !email}>
        {sending ? 'Sending...' : 'Resend verification email'}
      </button>
      <div>
        <Link to="/signin">Back to sign in</Link>
        {user && (
          <button type="button" onClick={() => void signOut()}>
            Sign out
          </button>
        )}
      </div>
    </main>
  )
}
