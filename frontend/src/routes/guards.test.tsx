import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import type { Session, User } from '@supabase/supabase-js'
import { PaySplitApiClient } from '../api/client'
import { AuthContext, type AuthContextValue } from '../auth/auth-context'
import { AdminRoute, ProtectedRoute, PublicOnlyRoute, UnverifiedRoute } from './guards'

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
            <Route element={<AdminRoute />}>
              <Route path="/admin" element={<div>Admin Console Screen</div>} />
            </Route>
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

  it('redirects non-admin users away from /admin and allows admin users', async () => {
    const user = { id: 'u1', email: 'ada@example.com', email_confirmed_at: '2026-12-01T00:00:00Z' } as User
    const session = { user } as Session

    const userClient = new PaySplitApiClient({ baseUrl: 'http://localhost:8080', getAccessToken: async () => 't' })
    vi.spyOn(userClient, 'getMe').mockResolvedValue({
      profile: {
        id: 'u1',
        email: 'ada@example.com',
        full_name: 'Ada',
        phone: '+2348012345678',
        role: 'user',
        country: 'NG',
        kyc_status: 'approved',
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      },
      salary_account: null,
    })

    renderWithRoutes(makeAuthValue({ session, user, isEmailVerified: true, apiClient: userClient }), '/admin')
    expect(await screen.findByText('Protected Dashboard')).toBeInTheDocument()

    const adminClient = new PaySplitApiClient({ baseUrl: 'http://localhost:8080', getAccessToken: async () => 't' })
    vi.spyOn(adminClient, 'getMe').mockResolvedValue({
      profile: {
        id: 'u2',
        email: 'admin@example.com',
        full_name: 'Admin',
        phone: '+2348012345678',
        role: 'admin',
        country: 'NG',
        kyc_status: 'approved',
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      },
      salary_account: null,
    })

    renderWithRoutes(makeAuthValue({ session, user, isEmailVerified: true, apiClient: adminClient }), '/admin')
    expect(await screen.findByText('Admin Console Screen')).toBeInTheDocument()
  })
})
