import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import type { Session, User } from '@supabase/supabase-js'
import { PaySplitApiClient } from '../../api/client'
import { AuthContext, type AuthContextValue } from '../../auth/auth-context'
import { ToastProvider } from '../../components/ui/Toast'
import { SplitsPage } from './SplitsPage'

function makeClient() {
  const client = new PaySplitApiClient({
    baseUrl: 'http://localhost:8080',
    getAccessToken: async () => 'token',
  })
  vi.spyOn(client, 'listNotifications').mockResolvedValue({ notifications: [] })
  vi.spyOn(client, 'getMe').mockResolvedValue({
    profile: {
      id: 'u1',
      email: 'ada@example.com',
      full_name: 'Ada Lovelace',
      phone: '+2348012345678',
      role: 'user',
      country: 'NG',
      kyc_status: 'approved',
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    },
    salary_account: null,
  })
  vi.spyOn(client, 'listExecutions').mockResolvedValue({ executions: [], limit: 30, offset: 0 })
  vi.spyOn(client, 'previewRunNow').mockResolvedValue({
    GrossAmountKobo: 50000000,
    TotalAllocatedKobo: 15000000,
    UnallocatedKobo: 35000000,
    Status: 'completed',
    Allocations: [
      {
        RuleID: 'r1',
        RuleName: 'Emergency Savings',
        TargetType: 'savings',
        WalletID: 'w1',
        BeneficiaryID: '',
        AmountKobo: 15000000,
        Priority: 1,
      },
    ],
    Skipped: [],
  })
  vi.spyOn(client, 'executeRunNow').mockResolvedValue({
    PayCycle: {
      ID: 'pc-1',
      UserID: 'u1',
      IncomingPaymentID: 'ip-1',
      IdempotencyKey: 'key-1',
      TriggerType: 'manual',
      Status: 'completed',
      TotalAmountKobo: 50000000,
      AllocatedKobo: 15000000,
      UnallocatedKobo: 35000000,
      CreatedAt: '2026-12-01T00:00:00Z',
    },
    Plan: {
      GrossAmountKobo: 50000000,
      TotalAllocatedKobo: 15000000,
      UnallocatedKobo: 35000000,
      Status: 'completed',
      Allocations: [
        {
          RuleID: 'r1',
          RuleName: 'Emergency Savings',
          TargetType: 'savings',
          WalletID: 'w1',
          BeneficiaryID: '',
          AmountKobo: 15000000,
          Priority: 1,
        },
      ],
      Skipped: [],
    },
    Transfers: [],
    KYCBlockedCount: 0,
    AlreadyProcessed: false,
  })
  return client
}

describe('SplitsPage Run Now review flow', () => {
  it('previews expected allocations and confirms execution', async () => {
    const client = makeClient()
    const user = { id: 'u1', email: 'ada@example.com', email_confirmed_at: '2026-12-01T00:00:00Z' } as User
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
            <SplitsPage />
          </MemoryRouter>
        </ToastProvider>
      </AuthContext.Provider>,
    )

    fireEvent.click(await screen.findByRole('button', { name: 'Run Now' }))
    expect(await screen.findByText('Review Run Now')).toBeInTheDocument()
    expect(await screen.findByText(/Emergency Savings/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Confirm & Run Split/i }))
    await waitFor(() => {
      expect(screen.getByText('Split Execution Result')).toBeInTheDocument()
    })
  })
})
