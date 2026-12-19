import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import type { Session, User } from '@supabase/supabase-js'
import { PaySplitApiClient } from '../../api/client'
import type { SalaryAccount } from '../../api/types'
import { AuthContext, type AuthContextValue } from '../../auth/auth-context'
import { ToastProvider } from '../../components/ui/Toast'
import { SalaryAccountPage } from './SalaryAccountPage'

function renderSalaryAccount(salaryAccount: SalaryAccount | null) {
  const client = new PaySplitApiClient({
    baseUrl: 'http://localhost:8080',
    getAccessToken: async () => 'token',
  })
  vi.spyOn(client, 'listNotifications').mockResolvedValue({ notifications: [] })
  vi.spyOn(client, 'getMe').mockResolvedValue({
    profile: {
      id: 'u1',
      email: 'ada@example.com',
      full_name: 'Ada Obi',
      phone: '+2348012345678',
      role: 'user',
      country: 'NG',
      kyc_status: 'approved',
      created_at: '2026-12-19T00:00:00Z',
      updated_at: '2026-12-19T00:00:00Z',
    },
    salary_account: salaryAccount,
  })

  const user = { id: 'u1', email: 'ada@example.com', email_confirmed_at: '2026-12-19T00:00:00Z' } as User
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

  return render(
    <AuthContext.Provider value={authValue}>
      <ToastProvider>
        <MemoryRouter>
          <SalaryAccountPage />
        </MemoryRouter>
      </ToastProvider>
    </AuthContext.Provider>,
  )
}

describe('SalaryAccountPage', () => {
  it('renders two Monnify accounts and supports copy-to-clipboard', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.assign(navigator, { clipboard: { writeText } })

    renderSalaryAccount({
      id: 'ca1',
      user_id: 'u1',
      provider: 'monnify',
      account_number: '4424603572',
      bank_name: 'Sterling bank',
      bank_code: '232',
      account_name: 'Pay',
      provider_reference: 'ref-1',
      status: 'active',
      accounts: [
        { bank_code: '232', bank_name: 'Sterling bank', account_name: 'Pay', account_number: '4424603572' },
        { bank_code: '035', bank_name: 'Wema bank', account_name: 'Pay', account_number: '0014411029' },
      ],
      created_at: '2026-12-19T00:00:00Z',
      updated_at: '2026-12-19T00:00:00Z',
    })

    expect(await screen.findByText('Sterling bank')).toBeInTheDocument()
    expect(screen.getByText('4424603572')).toBeInTheDocument()
    expect(screen.getByText('Wema bank')).toBeInTheDocument()
    expect(screen.getByText('0014411029')).toBeInTheDocument()
    expect(screen.getByText('ACTIVE')).toBeInTheDocument()

    const copyButtons = screen.getAllByRole('button', { name: 'Copy number' })
    fireEvent.click(copyButtons[0])
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('4424603572')
    })
  })

  it('renders single fallback account when accounts is empty or null', async () => {
    renderSalaryAccount({
      id: 'ca2',
      user_id: 'u1',
      provider: 'monnify',
      account_number: '4424603572',
      bank_name: 'Sterling bank',
      bank_code: '232',
      account_name: 'Pay',
      provider_reference: 'ref-2',
      status: 'active',
      accounts: null as unknown as undefined,
      created_at: '2026-12-19T00:00:00Z',
      updated_at: '2026-12-19T00:00:00Z',
    })

    expect(await screen.findByText('Sterling bank')).toBeInTheDocument()
    expect(screen.getByText('4424603572')).toBeInTheDocument()
  })

  it('renders pending and failed statuses calmly without crashing', async () => {
    renderSalaryAccount({
      id: 'ca3',
      user_id: 'u1',
      provider: 'monnify',
      account_number: '',
      bank_name: '',
      bank_code: '',
      account_name: '',
      provider_reference: 'ref-3',
      status: 'pending',
      accounts: [],
      created_at: '2026-12-19T00:00:00Z',
      updated_at: '2026-12-19T00:00:00Z',
    })

    expect(await screen.findByText(/being provisioned/i)).toBeInTheDocument()

    renderSalaryAccount({
      id: 'ca4',
      user_id: 'u1',
      provider: 'monnify',
      account_number: '',
      bank_name: '',
      bank_code: '',
      account_name: '',
      provider_reference: 'ref-4',
      status: 'failed',
      accounts: [],
      created_at: '2026-12-19T00:00:00Z',
      updated_at: '2026-12-19T00:00:00Z',
    })

    expect(await screen.findByText(/couldn't provision/i)).toBeInTheDocument()
  })
})
