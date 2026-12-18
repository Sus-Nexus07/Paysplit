import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { PaySplitApiClient } from '../../api/client'
import { AuthContext, type AuthContextValue } from '../../auth/auth-context'
import { SignUpPage } from './SignUpPage'

function renderSignUp(signUpMock = vi.fn().mockResolvedValue({ needsVerification: true })) {
  const authValue: AuthContextValue = {
    session: null,
    user: null,
    loading: false,
    isEmailVerified: false,
    pendingVerificationEmail: null,
    apiClient: new PaySplitApiClient({
      baseUrl: 'http://localhost:8080',
      getAccessToken: async () => null,
    }),
    signUp: signUpMock,
    signIn: vi.fn(),
    signOut: vi.fn(),
    resendVerification: vi.fn(),
    sendPasswordReset: vi.fn(),
    updatePassword: vi.fn(),
  }

  return {
    signUpMock,
    ...render(
      <AuthContext.Provider value={authValue}>
        <MemoryRouter initialEntries={['/signup']}>
          <Routes>
            <Route path="/signup" element={<SignUpPage />} />
            <Route path="/verify-email" element={<div>Verify Email Screen</div>} />
          </Routes>
        </MemoryRouter>
      </AuthContext.Provider>,
    ),
  }
}

describe('SignUpPage validation and flow', () => {
  it('shows validation errors for weak password and mismatched confirm password', async () => {
    const user = userEvent.setup()
    const { signUpMock } = renderSignUp()

    await user.type(screen.getByLabelText('First name'), 'Ada')
    await user.type(screen.getByLabelText('Last name'), 'Obi')
    await user.type(screen.getByLabelText('Email'), 'ada@example.com')
    await user.type(screen.getByLabelText('Password'), 'weak')
    await user.type(screen.getByLabelText('Confirm password'), 'weak')
    await user.click(screen.getByRole('button', { name: 'Create account' }))

    expect(screen.getByRole('alert')).toHaveTextContent(/does not meet all security requirements/i)
    expect(signUpMock).not.toHaveBeenCalled()

    await user.clear(screen.getByLabelText('Password'))
    await user.type(screen.getByLabelText('Password'), 'PaySplit#2026')
    await user.click(screen.getByRole('button', { name: 'Create account' }))

    expect(screen.getByRole('alert')).toHaveTextContent(/Passwords do not match/i)
    expect(signUpMock).not.toHaveBeenCalled()
  })

  it('submits valid registration and navigates to /verify-email', async () => {
    const user = userEvent.setup()
    const { signUpMock } = renderSignUp()

    await user.type(screen.getByLabelText('First name'), 'Ada')
    await user.type(screen.getByLabelText('Last name'), 'Obi')
    await user.type(screen.getByLabelText('Email'), 'ada@example.com')
    await user.type(screen.getByLabelText('Password'), 'PaySplit#2026')
    await user.type(screen.getByLabelText('Confirm password'), 'PaySplit#2026')
    await user.click(screen.getByRole('button', { name: 'Create account' }))

    expect(signUpMock).toHaveBeenCalledWith({
      firstName: 'Ada',
      lastName: 'Obi',
      email: 'ada@example.com',
      password: 'PaySplit#2026',
    })
    expect(await screen.findByText('Verify Email Screen')).toBeInTheDocument()
  })
})
