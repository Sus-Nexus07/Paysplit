import { useEffect, useState } from 'react'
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

export function AdminRoute() {
  const { loading, session, isEmailVerified, apiClient } = useAuth()
  const [checkingRole, setCheckingRole] = useState(true)
  const [isAdmin, setIsAdmin] = useState(false)

  useEffect(() => {
    if (loading || !session || !isEmailVerified) return
    let active = true
    apiClient
      .getMe()
      .then((res) => {
        if (active) setIsAdmin(res.profile.role === 'admin')
      })
      .catch(() => {
        if (active) setIsAdmin(false)
      })
      .finally(() => {
        if (active) setCheckingRole(false)
      })
    return () => {
      active = false
    }
  }, [loading, session, isEmailVerified, apiClient])

  if (loading) {
    return <div role="status" aria-live="polite">Loading session...</div>
  }
  if (!session) {
    return <Navigate to="/signin" replace />
  }
  if (!isEmailVerified) {
    return <Navigate to="/verify-email" replace />
  }
  if (checkingRole) {
    return <div role="status" aria-live="polite">Checking admin access...</div>
  }
  if (!isAdmin) {
    return <Navigate to="/dashboard" replace />
  }
  return <Outlet />
}
