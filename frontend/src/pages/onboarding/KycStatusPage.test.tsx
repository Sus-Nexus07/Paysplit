import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { PaySplitApiClient } from '../../api/client'
import { AuthContext, type AuthContextValue } from '../../auth/auth-context'
import { ToastProvider } from '../../components/ui/Toast'
import { KycStatusPage } from './KycStatusPage'

vi.mock('../../lib/image', () => ({
  compressBlobToJpegDataUrl: vi.fn().mockResolvedValue('data:image/jpeg;base64,/9j/4AAQ'),
  captureVideoFrameToJpegDataUrl: vi.fn().mockReturnValue('data:image/jpeg;base64,/9j/4AAQ'),
}))

describe('KycStatusPage', () => {
  it('submits BVN + uploaded selfie, clears raw number, and displays approved state', async () => {
    const user = userEvent.setup()

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.endsWith('/api/v1/me')) {
        return new Response(
          JSON.stringify({
            success: true,
            data: {
              profile: {
                id: 'u1',
                email: 'ada@example.com',
                full_name: 'Ada Obi',
                phone: '+2348012345678',
                role: 'user',
                country: 'NG',
                kyc_status: 'unverified',
                created_at: '2026-01-01T00:00:00Z',
                updated_at: '2026-01-01T00:00:00Z',
              },
              salary_account: null,
            },
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/kyc/start') && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            success: true,
            data: {
              verification_id: 'kyc-1',
              status: 'approved',
              display_status: 'Approved',
              masked_id: '*******2222',
              liveness_passed: true,
              selfie_match: true,
              salary_account_provisioned: true,
              salary_account: {
                id: 'sa-1',
                user_id: 'u1',
                provider: 'monnify',
                account_number: '5029384756',
                bank_name: 'Wema bank',
                bank_code: '035',
                account_name: 'Ada Obi',
                provider_reference: 'ps-va-u1',
                status: 'active',
                created_at: '2026-01-01T00:00:00Z',
                updated_at: '2026-01-01T00:00:00Z',
              },
            },
          }),
          { status: 200 },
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

    const { container } = render(
      <AuthContext.Provider value={authValue}>
        <ToastProvider>
          <MemoryRouter>
            <KycStatusPage />
          </MemoryRouter>
        </ToastProvider>
      </AuthContext.Provider>,
    )

    const idInput = await screen.findByLabelText('11-digit BVN')
    await user.type(idInput, '22222222222')

    const fileInput = container.querySelector('input[type="file"]') as HTMLInputElement
    const file = new File(['jpeg'], 'selfie.jpg', { type: 'image/jpeg' })
    await user.upload(fileInput, file)

    await user.click(screen.getByRole('button', { name: 'Verify Identity' }))

    expect(await screen.findByText(/Wema bank/i)).toBeInTheDocument()
    expect(screen.getByText(/\*\*\*\*\*\*\*2222/)).toBeInTheDocument()
    expect(screen.queryByDisplayValue('22222222222')).not.toBeInTheDocument()
  })
})
