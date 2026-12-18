import { createContext, useContext } from 'react'
import type { Session, User } from '@supabase/supabase-js'
import type { PaySplitApiClient } from '../api/client'

export interface SignUpInput {
  firstName: string
  lastName: string
  email: string
  password: string
}

export interface AuthContextValue {
  session: Session | null
  user: User | null
  loading: boolean
  isEmailVerified: boolean
  pendingVerificationEmail: string | null
  apiClient: PaySplitApiClient
  signUp: (input: SignUpInput) => Promise<{ needsVerification: boolean }>
  signIn: (email: string, password: string) => Promise<void>
  signOut: () => Promise<void>
  resendVerification: (email: string) => Promise<void>
  sendPasswordReset: (email: string) => Promise<void>
  updatePassword: (newPassword: string) => Promise<void>
}

export const AuthContext = createContext<AuthContextValue | null>(null)

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth must be used inside AuthProvider')
  }
  return ctx
}
