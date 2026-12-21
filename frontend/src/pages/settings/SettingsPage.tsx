import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { MeResponse, NotificationPreferencesUpdate } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { Select } from '../../components/ui/Select'
import { SignOutModal } from '../../components/ui/SignOutModal'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { mapStatusDisplay } from '../../lib/status'

export function SettingsPage() {
  const { apiClient, signOut } = useAuth()
  const { showToast } = useToast()
  const navigate = useNavigate()

  const [me, setMe] = useState<MeResponse | null>(null)
  const [country, setCountry] = useState('NG')
  const [phone, setPhone] = useState('')
  const [expectedDay, setExpectedDay] = useState('25')
  const [prefs, setPrefs] = useState<NotificationPreferencesUpdate>({
    email_enabled: true,
    salary_received_email: true,
    disbursement_receipt_email: true,
    failed_transfer_email: true,
    monthly_summary_email: true,
    in_app_enabled: true,
  })

  const [loading, setLoading] = useState(true)
  const [savingProfile, setSavingProfile] = useState(false)
  const [savingPrefs, setSavingPrefs] = useState(false)
  const [exportingData, setExportingData] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [signOutOpen, setSignOutOpen] = useState(false)
  const [signingOut, setSigningOut] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [meRes, prefRes] = await Promise.all([apiClient.getMe(), apiClient.getNotificationPreferences()])
      setMe(meRes)
      setCountry(meRes.profile.country || 'NG')
      setPhone(meRes.profile.phone || '')
      setExpectedDay(String(meRes.profile.expected_salary_day ?? 25))
      setPrefs({
        email_enabled: prefRes.EmailEnabled,
        salary_received_email: prefRes.SalaryReceivedEmail,
        disbursement_receipt_email: prefRes.DisbursementReceiptEmail,
        failed_transfer_email: prefRes.FailedTransferEmail,
        monthly_summary_email: prefRes.MonthlySummaryEmail,
        in_app_enabled: prefRes.InAppEnabled,
      })
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    Promise.all([apiClient.getMe(), apiClient.getNotificationPreferences()])
      .then(([meRes, prefRes]) => {
        if (!active) return
        setMe(meRes)
        setCountry(meRes.profile.country || 'NG')
        setPhone(meRes.profile.phone || '')
        setExpectedDay(String(meRes.profile.expected_salary_day ?? 25))
        setPrefs({
          email_enabled: prefRes.EmailEnabled,
          salary_received_email: prefRes.SalaryReceivedEmail,
          disbursement_receipt_email: prefRes.DisbursementReceiptEmail,
          failed_transfer_email: prefRes.FailedTransferEmail,
          monthly_summary_email: prefRes.MonthlySummaryEmail,
          in_app_enabled: prefRes.InAppEnabled,
        })
        setError(null)
      })
      .catch((err) => {
        if (active) setError(mapApiError(err).message)
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [apiClient])

  async function saveProfile(e: FormEvent) {
    e.preventDefault()
    setSavingProfile(true)
    try {
      const dayNum = Number(expectedDay)
      const updated = await apiClient.updateMyProfile({
        country: country.trim().toUpperCase(),
        phone: phone.trim(),
        expected_salary_day: Number.isInteger(dayNum) && dayNum >= 1 && dayNum <= 31 ? dayNum : undefined,
      })
      setMe((prev) => (prev ? { ...prev, profile: updated } : prev))
      showToast('Profile settings saved.', 'success')
    } catch (err) {
      showToast(mapApiError(err).message, 'error')
    } finally {
      setSavingProfile(false)
    }
  }

  async function savePreferences(e: FormEvent) {
    e.preventDefault()
    setSavingPrefs(true)
    try {
      await apiClient.updateNotificationPreferences(prefs)
      showToast('Notification preferences updated.', 'success')
    } catch (err) {
      showToast(mapApiError(err).message, 'error')
    } finally {
      setSavingPrefs(false)
    }
  }

  async function handleExportData() {
    setExportingData(true)
    try {
      const payload = await apiClient.exportUserData()
      const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'paysplit-user-export.json'
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
      showToast('Account data exported as JSON.', 'success')
    } catch (err) {
      showToast(mapApiError(err).message, 'error')
    } finally {
      setExportingData(false)
    }
  }

  async function handleConfirmSignOut() {
    setSigningOut(true)
    try {
      await signOut()
      navigate('/signin', { replace: true })
    } finally {
      setSigningOut(false)
      setSignOutOpen(false)
    }
  }

  const dayOptions = Array.from({ length: 31 }, (_, i) => ({
    value: String(i + 1),
    label: `Day ${i + 1}`,
  }))

  return (
    <AppShell
      title="Profile & Settings"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Settings' }]}
    >
      {loading ? (
        <PageSkeleton />
      ) : error ? (
        <div className="ps-alert ps-alert-error" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <span>{error}</span>
          <Button variant="outline" size="sm" onClick={() => void load()}>
            Retry
          </Button>
        </div>
      ) : me ? (
        <div style={{ display: 'grid', gap: '1.25rem', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 300px), 1fr))' }}>
          <aside style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            <section className="ps-card" style={{ background: 'var(--color-blue-50)' }} aria-label="Account summary">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.5rem' }}>
                <strong style={{ fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
                  {me.profile.full_name || me.profile.email}
                </strong>
                <StatusBadge
                  label={mapStatusDisplay(me.profile.kyc_status).label}
                  tone={mapStatusDisplay(me.profile.kyc_status).tone}
                />
              </div>
              <p style={{ margin: '0.25rem 0 0', fontSize: '0.875rem', color: 'var(--color-gray-700)' }}>
                {me.profile.email}
              </p>
              <div style={{ marginTop: '1rem', display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
                <Link to="/onboarding/kyc" className="ps-btn ps-btn-outline ps-btn-sm">
                  KYC Verification
                </Link>
                <Link to="/onboarding/salary-account" className="ps-btn ps-btn-outline ps-btn-sm">
                  Salary Account
                </Link>
              </div>
            </section>

            <section className="ps-card" aria-label="Data privacy and export">
              <h2 style={{ margin: '0 0 0.5rem', fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>Your Data</h2>
              <p className="ps-field-hint" style={{ margin: '0 0 1rem' }}>
                Download a JSON copy of your profile, wallets, masked beneficiaries, split rules, executions, and transactions.
              </p>
              <Button variant="outline" loading={exportingData} onClick={() => void handleExportData()}>
                Export My Data (JSON)
              </Button>
            </section>

            <section className="ps-card" aria-label="Session security">
              <h2 style={{ margin: '0 0 0.5rem', fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>Session</h2>
              <p className="ps-field-hint" style={{ margin: '0 0 1rem' }}>
                Sign out of your PaySplit session on this browser.
              </p>
              <Button variant="outline" onClick={() => setSignOutOpen(true)}>
                Sign out
              </Button>
            </section>
          </aside>

          <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
            <form className="ps-card" onSubmit={(e) => void saveProfile(e)} aria-label="Personal and salary details">
              <h2 style={{ margin: '0 0 1rem', fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
                Personal &amp; Salary Details
              </h2>
              <div style={{ display: 'grid', gap: '1rem' }}>
                <Input label="Email" value={me.profile.email} disabled />
                <Select
                  label="Country"
                  value={country}
                  onChange={(e) => setCountry(e.target.value)}
                  options={[
                    { value: 'NG', label: 'Nigeria (NG)' },
                    { value: 'GH', label: 'Ghana (GH)' },
                    { value: 'KE', label: 'Kenya (KE)' },
                  ]}
                />
                <Input
                  label="Phone Number"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  placeholder="+2348012345678"
                />
                <Select
                  label="Expected Payday Day of Month"
                  value={expectedDay}
                  onChange={(e) => setExpectedDay(e.target.value)}
                  options={dayOptions}
                  hint="Used for planning estimates only (expected, not confirmed)."
                />
                <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
                  <Button type="submit" variant="primary" loading={savingProfile}>
                    Save Profile
                  </Button>
                </div>
              </div>
            </form>

            <form className="ps-card" onSubmit={(e) => void savePreferences(e)} aria-label="Notification preferences">
              <h2 style={{ margin: '0 0 0.35rem', fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
                Notification Preferences
              </h2>
              <p className="ps-field-hint" style={{ margin: '0 0 1rem' }}>
                Mandatory security, verification, compliance, and service notices always send. Manage optional alerts below.
              </p>
              <div style={{ display: 'grid', gap: '0.75rem' }}>
                <PrefCheckbox
                  label="Enable email notifications"
                  checked={prefs.email_enabled}
                  onChange={(v) => setPrefs((p) => ({ ...p, email_enabled: v }))}
                />
                <PrefCheckbox
                  label="Salary received emails"
                  checked={prefs.salary_received_email}
                  onChange={(v) => setPrefs((p) => ({ ...p, salary_received_email: v }))}
                />
                <PrefCheckbox
                  label="Disbursement receipt emails"
                  checked={prefs.disbursement_receipt_email}
                  onChange={(v) => setPrefs((p) => ({ ...p, disbursement_receipt_email: v }))}
                />
                <PrefCheckbox
                  label="Failed transfer alerts (mandatory security notices always send)"
                  checked={prefs.failed_transfer_email}
                  onChange={(v) => setPrefs((p) => ({ ...p, failed_transfer_email: v }))}
                />
                <PrefCheckbox
                  label="Enable in-app notifications"
                  checked={prefs.in_app_enabled}
                  onChange={(v) => setPrefs((p) => ({ ...p, in_app_enabled: v }))}
                />
                <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: '0.5rem' }}>
                  <Button type="submit" variant="primary" loading={savingPrefs}>
                    Save Preferences
                  </Button>
                </div>
              </div>
            </form>
          </div>
        </div>
      ) : null}

      <SignOutModal
        open={signOutOpen}
        busy={signingOut}
        onCancel={() => setSignOutOpen(false)}
        onConfirm={() => void handleConfirmSignOut()}
      />
    </AppShell>
  )
}

function PrefCheckbox({
  label,
  checked,
  onChange,
}: {
  label: string
  checked: boolean
  onChange: (checked: boolean) => void
}) {
  return (
    <label style={{ display: 'flex', alignItems: 'center', gap: '0.625rem', cursor: 'pointer', fontSize: '0.9375rem' }}>
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>{label}</span>
    </label>
  )
}
