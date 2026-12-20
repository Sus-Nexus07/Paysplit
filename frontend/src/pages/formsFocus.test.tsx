import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import type { Session, User } from '@supabase/supabase-js'
import { PaySplitApiClient } from '../api/client'
import type { AuthContextValue } from '../auth/auth-context'
import { AuthContext } from '../auth/auth-context'
import { ToastProvider } from '../components/ui/Toast'
import { SignInPage } from './auth/SignInPage'
import { BeneficiariesPage } from './beneficiaries/BeneficiariesPage'
import { WalletsPage } from './wallets/WalletsPage'

function makeAuth(client: PaySplitApiClient): AuthContextValue {
  const user = { id: 'u1', email: 'ada@example.com', email_confirmed_at: '2026-12-20T00:00:00Z' } as User
  return {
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
}

async function typeAndAssertFocusRetained(user: ReturnType<typeof userEvent.setup>, input: HTMLElement, text: string) {
  await user.click(input)
  for (const ch of text) {
    await user.keyboard(ch)
    expect(document.activeElement).toBe(input)
  }
  expect((input as HTMLInputElement).value).toBe(text)
}

describe('Form input focus retention across renders', () => {
  it('retains focus on every keystroke in BeneficiariesPage modal inputs', async () => {
    const client = new PaySplitApiClient({ baseUrl: 'http://localhost:8080', getAccessToken: async () => 't' })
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
        created_at: '2026-12-20T00:00:00Z',
        updated_at: '2026-12-20T00:00:00Z',
      },
      salary_account: null,
    })
    vi.spyOn(client, 'listBeneficiaries').mockResolvedValue({ beneficiaries: [] })
    vi.spyOn(client, 'listBanks').mockResolvedValue({ banks: [{ code: '058', name: 'GTBank' }] })
    vi.spyOn(client, 'getStatus').mockResolvedValue({ api_version: 'v1', currency: 'NGN', unit: 'kobo' })

    const ue = userEvent.setup()
    render(
      <AuthContext.Provider value={makeAuth(client)}>
        <ToastProvider>
          <MemoryRouter>
            <BeneficiariesPage />
          </MemoryRouter>
        </ToastProvider>
      </AuthContext.Provider>,
    )

    const addBtn = await screen.findByRole('button', { name: '+ Add Beneficiary' })
    await ue.click(addBtn)

    const acctInput = await screen.findByLabelText(/Account Number/i)
    await typeAndAssertFocusRetained(ue, acctInput, '0123456789')

    const nameInput = screen.getByLabelText(/Recipient Name/i)
    await typeAndAssertFocusRetained(ue, nameInput, 'Funke Adebayo')
  })

  it('retains focus on every keystroke in WalletsPage modal inputs', async () => {
    const client = new PaySplitApiClient({ baseUrl: 'http://localhost:8080', getAccessToken: async () => 't' })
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
        created_at: '2026-12-20T00:00:00Z',
        updated_at: '2026-12-20T00:00:00Z',
      },
      salary_account: null,
    })
    vi.spyOn(client, 'listWallets').mockResolvedValue({ wallets: [] })

    const ue = userEvent.setup()
    render(
      <AuthContext.Provider value={makeAuth(client)}>
        <ToastProvider>
          <MemoryRouter>
            <WalletsPage />
          </MemoryRouter>
        </ToastProvider>
      </AuthContext.Provider>,
    )

    const createBtn = await screen.findByRole('button', { name: '+ Create Wallet' })
    await ue.click(createBtn)

    const walletNameInput = await screen.findByLabelText(/Wallet Name/i)
    await typeAndAssertFocusRetained(ue, walletNameInput, 'Emergency Fund')
  })

  it('retains focus on every keystroke in SignInPage inputs', async () => {
    const client = new PaySplitApiClient({ baseUrl: 'http://localhost:8080', getAccessToken: async () => null })
    const ue = userEvent.setup()
    render(
      <AuthContext.Provider value={makeAuth(client)}>
        <ToastProvider>
          <MemoryRouter>
            <SignInPage />
          </MemoryRouter>
        </ToastProvider>
      </AuthContext.Provider>,
    )

    const emailInput = screen.getByLabelText(/Email/i)
    await typeAndAssertFocusRetained(ue, emailInput, 'ada@example.com')

    const pwInput = screen.getByLabelText(/Password/i)
    await typeAndAssertFocusRetained(ue, pwInput, 'StrongPass1!')
  })
})
