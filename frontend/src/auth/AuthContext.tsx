import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import type { Session } from '@supabase/supabase-js'
import { PaySplitApiClient } from '../api/client'
import { getSupabaseClient } from '../lib/supabase'
import { AuthContext, type AuthContextValue, type SignUpInput } from './auth-context'

export function AuthProvider({ children }: { children: ReactNode }) {
  const supabase = useMemo(() => getSupabaseClient(), [])
  const [session, setSession] = useState<Session | null>(null)
  const [loading, setLoading] = useState(true)
  const [pendingVerificationEmail, setPendingVerificationEmail] = useState<string | null>(null)

  useEffect(() => {
    let mounted = true
    supabase.auth.getSession().then(({ data }) => {
      if (!mounted) return
      setSession(data.session ?? null)
      setLoading(false)
    })

    const { data: sub } = supabase.auth.onAuthStateChange((_event, nextSession) => {
      setSession(nextSession ?? null)
      setLoading(false)
      if (nextSession?.user?.email_confirmed_at) {
        setPendingVerificationEmail(null)
      }
    })

    return () => {
      mounted = false
      sub.subscription.unsubscribe()
    }
  }, [supabase])

  const signOut = useCallback(async () => {
    setPendingVerificationEmail(null)
    await supabase.auth.signOut()
  }, [supabase])

  const getAccessToken = useCallback(async () => {
    const { data } = await supabase.auth.getSession()
    return data.session?.access_token ?? null
  }, [supabase])

  const apiClient = useMemo(
    () =>
      new PaySplitApiClient({
        getAccessToken,
        onUnauthorized: signOut,
      }),
    [getAccessToken, signOut],
  )

  const signUp = useCallback(
    async ({ firstName, lastName, email, password }: SignUpInput) => {
      const trimmedEmail = email.trim().toLowerCase()
      const { data, error } = await supabase.auth.signUp({
        email: trimmedEmail,
        password,
        options: {
          data: {
            first_name: firstName.trim(),
            last_name: lastName.trim(),
          },
          emailRedirectTo: `${window.location.origin}/signin`,
        },
      })
      if (error) {
        if (/rate limit|too many/i.test(error.message)) {
          throw new Error('Too many sign-up attempts. Please wait a few minutes and try again.')
        }
        throw new Error('Unable to complete registration. Please check your details and try again.')
      }
      // Supabase returns an empty identities array for duplicate unconfirmed/confirmed emails
      // when email enumeration protection is enabled; handle safely without leaking existence.
      if (data.user && Array.isArray(data.user.identities) && data.user.identities.length === 0) {
        setPendingVerificationEmail(trimmedEmail)
        return { needsVerification: true }
      }
      setPendingVerificationEmail(trimmedEmail)
      return { needsVerification: !data.session?.user?.email_confirmed_at }
    },
    [supabase],
  )

  const signIn = useCallback(
    async (email: string, password: string) => {
      const trimmedEmail = email.trim().toLowerCase()
      const { data, error } = await supabase.auth.signInWithPassword({
        email: trimmedEmail,
        password,
      })
      if (error) {
        if (/email not confirmed/i.test(error.message)) {
          setPendingVerificationEmail(trimmedEmail)
          throw new Error('Please verify your email address before signing in.')
        }
        if (/rate limit|too many/i.test(error.message)) {
          throw new Error('Too many sign-in attempts. Please wait a moment and try again.')
        }
        throw new Error('Invalid email or password.')
      }
      if (data.user && !data.user.email_confirmed_at) {
        setPendingVerificationEmail(trimmedEmail)
      }
    },
    [supabase],
  )

  const resendVerification = useCallback(
    async (email: string) => {
      const { error } = await supabase.auth.resend({
        type: 'signup',
        email: email.trim().toLowerCase(),
      })
      if (error) {
        if (/rate limit|too many|once every/i.test(error.message)) {
          throw new Error('Please wait before requesting another verification email.')
        }
        throw new Error('Could not resend verification email right now. Please try again.')
      }
    },
    [supabase],
  )

  const sendPasswordReset = useCallback(
    async (email: string) => {
      const { error } = await supabase.auth.resetPasswordForEmail(email.trim().toLowerCase(), {
        redirectTo: `${window.location.origin}/reset-password`,
      })
      if (error) {
        if (/rate limit|too many/i.test(error.message)) {
          throw new Error('Too many reset requests. Please wait a moment and try again.')
        }
        throw new Error('Unable to send reset email right now. Please try again.')
      }
    },
    [supabase],
  )

  const updatePassword = useCallback(
    async (newPassword: string) => {
      const { error } = await supabase.auth.updateUser({ password: newPassword })
      if (error) {
        throw new Error('Unable to update password. Please request a fresh reset link.')
      }
    },
    [supabase],
  )

  const user = session?.user ?? null
  const isEmailVerified = Boolean(user?.email_confirmed_at)

  const value: AuthContextValue = {
    session,
    user,
    loading,
    isEmailVerified,
    pendingVerificationEmail,
    apiClient,
    signUp,
    signIn,
    signOut,
    resendVerification,
    sendPasswordReset,
    updatePassword,
  }

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
