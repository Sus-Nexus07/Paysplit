import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { PaySplitApiClient } from '../../api/client'
import { AuthContext, type AuthContextValue } from '../../auth/auth-context'
import { ToastProvider } from '../../components/ui/Toast'
import { SplitRuleFormPage } from './SplitRuleFormPage'

describe('SplitRuleFormPage 409 redirect', () => {
  it('redirects to existing rule when backend returns 409 RULE_ALREADY_EXISTS', async () => {
    const user = userEvent.setup()

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.endsWith('/api/v1/wallets')) {
        return new Response(
          JSON.stringify({
            success: true,
            data: {
              wallets: [
                {
                  id: 'wal-1',
                  user_id: 'u1',
                  wallet_type: 'savings',
                  name: 'Emergency',
                  category: 'Emergency',
                  description: '',
                  currency: 'NGN',
                  available_kobo: 0,
                  reserved_kobo: 0,
                  created_at: '2026-01-01T00:00:00Z',
                  updated_at: '2026-01-01T00:00:00Z',
                },
              ],
            },
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/beneficiaries')) {
        return new Response(JSON.stringify({ success: true, data: { beneficiaries: [] } }), { status: 200 })
      }
      if (url.endsWith('/api/v1/split-rules') && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            success: false,
            error: {
              code: 'RULE_ALREADY_EXISTS',
              message: 'Destination already has a rule',
              details: { existing_rule_id: 'rule-existing-123' },
            },
          }),
          { status: 409 },
        )
      }
      return new Response(JSON.stringify({ success: false, error: { code: 'NOT_FOUND', message: 'Not found' } }), {
        status: 404,
      })
    })

    const authValue: AuthContextValue = {
      session: null,
      user: null,
      loading: false,
      isEmailVerified: true,
      pendingVerificationEmail: null,
      apiClient: new PaySplitApiClient({
        baseUrl: 'http://localhost:8080',
        getAccessToken: async () => 'token',
        fetchImpl: fetchMock as typeof fetch,
      }),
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
          <MemoryRouter initialEntries={['/rules/new?target_type=savings&wallet_id=wal-1']}>
            <Routes>
              <Route path="/rules/new" element={<SplitRuleFormPage />} />
              <Route path="/rules/rule-existing-123" element={<div>Redirected to Existing Rule</div>} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </AuthContext.Provider>,
    )

    const nameInput = await screen.findByLabelText('Rule Name')
    await user.type(nameInput, 'Duplicate Emergency Rule')
    await user.type(screen.getByLabelText('Fixed Amount (₦)'), '50000')
    await user.click(screen.getByRole('button', { name: 'Save as Draft' }))

    expect(await screen.findByText('Redirected to Existing Rule')).toBeInTheDocument()
  })
})
