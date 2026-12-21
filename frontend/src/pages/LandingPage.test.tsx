import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import type { Session, User } from '@supabase/supabase-js'
import { PaySplitApiClient } from '../api/client'
import { AuthContext, type AuthContextValue } from '../auth/auth-context'
import LandingPage from './LandingPage'

function makeAuth(authenticated: boolean): AuthContextValue {
  const user = authenticated
    ? ({ id: 'u1', email: 'ada@example.com', email_confirmed_at: '2026-12-20T00:00:00Z' } as User)
    : null
  return {
    session: user ? ({ user } as Session) : null,
    user,
    loading: false,
    isEmailVerified: authenticated,
    pendingVerificationEmail: null,
    apiClient: new PaySplitApiClient({ baseUrl: 'http://localhost:8080', getAccessToken: async () => null }),
    signUp: vi.fn(),
    signIn: vi.fn(),
    signOut: vi.fn(),
    resendVerification: vi.fn(),
    sendPasswordReset: vi.fn(),
    updatePassword: vi.fn(),
  }
}

describe('LandingPage', () => {
  it('renders marketing hero, landmarks, laptop mockup, and Login/Get Started when unauthenticated', () => {
    render(
      <AuthContext.Provider value={makeAuth(false)}>
        <MemoryRouter>
          <LandingPage />
        </MemoryRouter>
      </AuthContext.Provider>,
    )

    expect(screen.getByRole('heading', { level: 1, name: /automate salary partitions/i })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Primary' })).toBeInTheDocument()
    expect(screen.getByRole('main')).toBeInTheDocument()
    expect(screen.getByAltText('Illustration of the PaySplit dashboard, sample data')).toBeInTheDocument()
    expect(screen.getByLabelText('App Store coming soon')).toBeInTheDocument()
    expect(screen.getByLabelText('Google Play coming soon')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'About PaySplit' })).toHaveAttribute('href', '/about')
    expect(screen.getByRole('link', { name: 'Blog' })).toHaveAttribute('href', '/blog')
    expect(screen.getByRole('link', { name: 'Contact' })).toHaveAttribute('href', '/contact')

    const loginLinks = screen.getAllByRole('link', { name: /Login/i })
    expect(loginLinks.some((l) => l.getAttribute('href') === '/signin')).toBe(true)

    const startLinks = screen.getAllByRole('link', { name: /Get Started/i })
    expect(startLinks.some((l) => l.getAttribute('href') === '/signup')).toBe(true)
  })

  it('shows Go to dashboard CTA when authenticated', () => {
    render(
      <AuthContext.Provider value={makeAuth(true)}>
        <MemoryRouter>
          <LandingPage />
        </MemoryRouter>
      </AuthContext.Provider>,
    )

    const dashLinks = screen.getAllByRole('link', { name: /Go to dashboard/i })
    expect(dashLinks.length).toBeGreaterThanOrEqual(1)
    expect(dashLinks[0].getAttribute('href')).toBe('/dashboard')
    expect(screen.queryByRole('link', { name: /Get Started/i })).not.toBeInTheDocument()
  })
})
