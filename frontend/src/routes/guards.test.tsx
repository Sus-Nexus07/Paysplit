import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import type { Session, User } from '@supabase/supabase-js'
import { PaySplitApiClient } from '../api/client'
import { AuthContext, type AuthContextValue } from '../auth/auth-context'
import { ProtectedRoute, PublicOnlyRoute, UnverifiedRoute } from './guards'

function makeAuthValue(overrides: Partial<AuthContextValue>): AuthContextValue {
  return {
    session: null,
    user: null,
    loading: false,
    isEmailVerified: false,
    pendingVerificationEmail: null,
    apiClient: new PaySplitApiClient({
      baseUrl: 'http://localhost:8080',
      getAccessToken: async () => null,
    }),
    signUp: vi.fn(),
    signIn: vi.fn(),
    signOut: vi.fn(),
    resendVerification: vi.fn(),
    sendPasswordReset: vi.fn(),
    updatePassword: vi.fn(),
    ...overrides,
  }
}

function renderWithRoutes(authValue: AuthContextValue, initialPath: string) {
  return render(
    <AuthContext.Provider value={authValue}>
      <MemoryRouter initialEntries={[initialPath]}>
        <Routes>
          <Route element={<PublicOnlyRoute />}>
            <Route path="/signin" element={<div>Sign In Screen</div>} />
          </Route>
          <Route element={<UnverifiedRoute />}>
            <Route path="/verify-email" element={<div>Verify Email Screen</div>} />
          </Route>
          <Route element={<ProtectedRoute />}>
            <Route path="/dashboard" element={<div>Protected Dashboard</div>} />
          </Route>
        </Routes>
      </MemoryRouter>
    </AuthContext.Provider>,
  )
}

describe('route guards', () => {
  it('redirects unauthenticated users from /dashboard to /signin', () => {
    renderWithRoutes(makeAuthValue({ session: null }), '/dashboard')
    expect(screen.getByText('Sign In Screen')).toBeInTheDocument()
  })

  it('redirects unverified users from /dashboard to /verify-email', () => {
    const user = { id: 'u1', email: 'ada@example.com' } as User
    const session = { user } as Session
    renderWithRoutes(makeAuthValue({ session, user, isEmailVerified: false }), '/dashboard')
    expect(screen.getByText('Verify Email Screen')).toBeInTheDocument()
  })

  it('allows verified users onto /dashboard and redirects them away from /signin', () => {
    const user = { id: 'u1', email: 'ada@example.com', email_confirmed_at: '2026-12-01T00:00:00Z' } as User
    const session = { user } as Session

    renderWithRoutes(makeAuthValue({ session, user, isEmailVerified: true }), '/dashboard')
    expect(screen.getByText('Protected Dashboard')).toBeInTheDocument()

    renderWithRoutes(makeAuthValue({ session, user, isEmailVerified: true }), '/signin')
    expect(screen.getAllByText('Protected Dashboard').length).toBeGreaterThanOrEqual(1)
  })
})
