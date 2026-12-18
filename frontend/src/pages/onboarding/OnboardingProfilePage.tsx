import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { MeResponse } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'

const SALARY_DAY_OPTIONS = Array.from({ length: 31 }, (_, idx) => {
  const day = String(idx + 1)
  return { value: day, label: `Day ${day} of the month` }
})

export function OnboardingProfilePage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [me, setMe] = useState<MeResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)

  const [country, setCountry] = useState('NG')
  const [phone, setPhone] = useState('')
  const [expectedSalaryDay, setExpectedSalaryDay] = useState('')
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState<string | null>(null)

  const applyMe = useCallback((data: MeResponse) => {
    setMe(data)
    setCountry(data.profile.country || 'NG')
    setPhone(data.profile.phone || '')
    setExpectedSalaryDay(
      data.profile.expected_salary_day ? String(data.profile.expected_salary_day) : '',
    )
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(null)
    try {
      const data = await apiClient.getMe()
      applyMe(data)
    } catch (err) {
      setLoadError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient, applyMe])

  useEffect(() => {
    let active = true
    apiClient
      .getMe()
      .then((data) => {
        if (active) {
          applyMe(data)
          setLoadError(null)
        }
      })
      .catch((err) => {
        if (active) setLoadError(mapApiError(err).message)
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [apiClient, applyMe])

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setSaveError(null)
    const dayNum = expectedSalaryDay ? Number(expectedSalaryDay) : null
    if (dayNum !== null && (!Number.isInteger(dayNum) || dayNum < 1 || dayNum > 31)) {
      setSaveError('Expected salary day must be between 1 and 31.')
      return
    }
    setSaving(true)
    try {
      const updated = await apiClient.updateMyProfile({
        country: country.trim().toUpperCase(),
        phone: phone.trim(),
        expected_salary_day: dayNum,
      })
      setMe((prev) => (prev ? { ...prev, profile: updated } : prev))
      showToast('Profile settings saved.', 'success')
    } catch (err) {
      setSaveError(mapApiError(err).message)
    } finally {
      setSaving(false)
    }
  }

  const kycTone =
    me?.profile.kyc_status === 'approved'
      ? 'success'
      : me?.profile.kyc_status === 'pending'
        ? 'warning'
        : me?.profile.kyc_status === 'rejected' || me?.profile.kyc_status === 'failed'
          ? 'danger'
          : 'neutral'

  return (
    <AppShell
      title="Profile & Onboarding"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Profile & Onboarding' }]}
      headerActions={
        <>
          <Link to="/onboarding/kyc" className="ps-btn ps-btn-outline ps-btn-md">
            KYC Verification
          </Link>
          <Link to="/onboarding/salary-account" className="ps-btn ps-btn-primary ps-btn-md">
            Salary Account
          </Link>
        </>
      }
    >
      {loading ? (
        <PageSkeleton />
      ) : loadError ? (
        <div className="ps-alert ps-alert-error" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '1rem' }}>
          <span>{loadError}</span>
          <Button variant="outline" size="sm" onClick={() => void load()}>
            Retry
          </Button>
        </div>
      ) : me ? (
        <div className="ps-grid-2" style={{ alignItems: 'start' }}>
          <section className="ps-card" aria-label="Account summary">
            <h2 style={{ margin: '0 0 0.75rem', fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
              Account Overview
            </h2>
            <dl style={{ margin: 0, display: 'grid', gap: '0.75rem' }}>
              <div>
                <dt className="ps-field-hint">Full name</dt>
                <dd style={{ margin: 0, fontWeight: 600 }}>{me.profile.full_name || '—'}</dd>
              </div>
              <div>
                <dt className="ps-field-hint">Email</dt>
                <dd style={{ margin: 0 }}>{me.profile.email}</dd>
              </div>
              <div>
                <dt className="ps-field-hint">Identity Verification (KYC)</dt>
                <dd style={{ margin: '0.25rem 0 0' }}>
                  <StatusBadge label={me.profile.kyc_status.toUpperCase()} tone={kycTone} />
                </dd>
              </div>
            </dl>
          </section>

          <section className="ps-card" aria-label="Profile preferences">
            <h2 style={{ margin: '0 0 0.75rem', fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
              Profile Details
            </h2>
            <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
              {saveError ? (
                <div className="ps-alert ps-alert-error" role="alert">
                  {saveError}
                </div>
              ) : null}

              <Select
                label="Country"
                value={country}
                onChange={(e) => setCountry(e.target.value)}
                options={[{ value: 'NG', label: 'Nigeria (NG)' }]}
                required
              />

              <Input
                label="Phone number"
                type="tel"
                placeholder="+2348012345678"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                hint="Used for verification and account notifications."
                required
              />

              <Select
                label="Expected payday"
                value={expectedSalaryDay}
                onChange={(e) => setExpectedSalaryDay(e.target.value)}
                placeholderOption="Not set"
                options={SALARY_DAY_OPTIONS}
                hint="Used as an expected date on your dashboard (never treated as confirmed income)."
              />

              <Button type="submit" loading={saving}>
                Save profile
              </Button>
            </form>
          </section>
        </div>
      ) : null}
    </AppShell>
  )
}
