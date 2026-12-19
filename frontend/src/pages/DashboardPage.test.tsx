import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import type { Session, User } from '@supabase/supabase-js'
import { PaySplitApiClient } from '../api/client'
import type { DashboardData } from '../api/types'
import { AuthContext, type AuthContextValue } from '../auth/auth-context'
import { ToastProvider } from '../components/ui/Toast'
import { DashboardPage } from './DashboardPage'

describe('DashboardPage & AppShell null list resilience', () => {
  it('renders cleanly when API returns null list payloads and normalizes at client boundary', async () => {
    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url = String(input)
      if (url.endsWith('/api/v1/notifications?limit=20&offset=0')) {
        return new Response(JSON.stringify({ success: true, data: { notifications: null } }), { status: 200 })
      }
      if (url.endsWith('/api/v1/me')) {
        return new Response(
          JSON.stringify({
            success: true,
            data: {
              profile: {
                id: 'u1',
                email: 'newuser@example.com',
                full_name: 'New User',
                phone: '',
                role: 'user',
                country: 'NG',
                kyc_status: 'unverified',
                created_at: '2026-12-19T00:00:00Z',
                updated_at: '2026-12-19T00:00:00Z',
              },
              salary_account: null,
            },
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/dashboard')) {
        return new Response(
          JSON.stringify({
            success: true,
            data: {
              profile: {
                id: 'u1',
                email: 'newuser@example.com',
                full_name: 'New User',
                phone: '',
                role: 'user',
                country: 'NG',
                kyc_status: 'unverified',
                created_at: '2026-12-19T00:00:00Z',
                updated_at: '2026-12-19T00:00:00Z',
              },
              salary_account: null,
              main_balance_kobo: 0,
              main_reserved_kobo: 0,
              period_label: 'December 2026',
              salary_received_kobo: 0,
              total_allocated_kobo: 0,
              total_wallet_balance_kobo: 0,
              remaining_salary_kobo: 0,
              unallocated_salary_kobo: 0,
              next_expected_salary_date: null,
              next_expected_split_date: null,
              wallets: null,
              recent_splits: null,
              recent_transactions: null,
              setup_prompts: null,
            },
          }),
          { status: 200 },
        )
      }
      return new Response(JSON.stringify({ success: true, data: {} }), { status: 200 })
    })

    const client = new PaySplitApiClient({
      baseUrl: 'http://localhost:8080',
      getAccessToken: async () => 'token',
      fetchImpl: fetchMock,
    })

    // Also test component-level resilience if a stub returns null directly.
    const rawNullDashboard = {
      profile: {
        id: 'u1',
        email: 'newuser@example.com',
        full_name: 'New User',
        phone: '',
        role: 'user',
        country: 'NG',
        kyc_status: 'unverified',
        created_at: '2026-12-19T00:00:00Z',
        updated_at: '2026-12-19T00:00:00Z',
      },
      salary_account: null,
      main_balance_kobo: 0,
      main_reserved_kobo: 0,
      period_label: 'December 2026',
      salary_received_kobo: 0,
      total_allocated_kobo: 0,
      total_wallet_balance_kobo: 0,
      remaining_salary_kobo: 0,
      unallocated_salary_kobo: 0,
      next_expected_salary_date: null,
      next_expected_split_date: null,
      wallets: null,
      recent_splits: null,
      recent_transactions: null,
      setup_prompts: null,
    } as unknown as DashboardData

    const normalized = await client.getDashboard()
    expect(normalized.wallets).toEqual([])
    expect(normalized.recent_splits).toEqual([])
    expect(normalized.recent_transactions).toEqual([])
    expect(normalized.setup_prompts).toEqual([])

    vi.spyOn(client, 'getDashboard').mockResolvedValueOnce(rawNullDashboard)
    vi.spyOn(client, 'listNotifications').mockResolvedValueOnce({ notifications: null } as unknown as { notifications: [] })

    const user = { id: 'u1', email: 'newuser@example.com', email_confirmed_at: '2026-12-19T00:00:00Z' } as User
    const authValue: AuthContextValue = {
      session: { user } as Session,
      user,
      loading: false,
      isEmailVerified: true,
      pendingVerificationEmail: null,
      apiClient: client,
      signUp: vi.fn(),
      signIn: vi.fn(),
      signOut: vi.fn(),
      resendVerification: vi.fn(),
      sendPasswordReset: vi.fn(),
      updatePassword: vi.fn(),
    }

    render(
      <AuthContext.Provider value={authValue}>
        <ToastProvider>
          <MemoryRouter>
            <DashboardPage />
          </MemoryRouter>
        </ToastProvider>
      </AuthContext.Provider>,
    )

    await waitFor(() => {
      expect(screen.getByText(/Welcome back, New!/)).toBeInTheDocument()
    })
    expect(screen.getByText(/No goal wallets yet/)).toBeInTheDocument()
  })
})
