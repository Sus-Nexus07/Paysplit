import { Navigate, Outlet } from 'react-router-dom'
import { useAuth } from '../auth/auth-context'

export function ProtectedRoute() {
  const { loading, session, isEmailVerified } = useAuth()

  if (loading) {
    return <div role="status" aria-live="polite">Loading session...</div>
  }
  if (!session) {
    return <Navigate to="/signin" replace />
  }
  if (!isEmailVerified) {
    return <Navigate to="/verify-email" replace />
  }
  return <Outlet />
}

export function UnverifiedRoute() {
  const { loading, session, isEmailVerified, pendingVerificationEmail } = useAuth()

  if (loading) {
    return <div role="status" aria-live="polite">Loading session...</div>
  }
  if (session && isEmailVerified) {
    return <Navigate to="/dashboard" replace />
  }
  if (!session && !pendingVerificationEmail) {
    return <Navigate to="/signin" replace />
  }
  return <Outlet />
}

export function PublicOnlyRoute() {
  const { loading, session, isEmailVerified } = useAuth()

  if (loading) {
    return <div role="status" aria-live="polite">Loading session...</div>
  }
  if (session && isEmailVerified) {
    return <Navigate to="/dashboard" replace />
  }
  return <Outlet />
}
