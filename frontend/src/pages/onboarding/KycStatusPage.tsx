import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { KYCStatus } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'

export function KycStatusPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [kycStatus, setKycStatus] = useState<KYCStatus | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [starting, setStarting] = useState(false)

  const fetchKyc = useCallback(async () => {
    const data = await apiClient.getMe()
    return data.profile.kyc_status
  }, [apiClient])

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(null)
    try {
      const status = await fetchKyc()
      setKycStatus(status)
    } catch (err) {
      setLoadError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [fetchKyc])

  useEffect(() => {
    let active = true
    fetchKyc()
      .then((status) => {
        if (active) {
          setKycStatus(status)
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
  }, [fetchKyc])

  async function handleStartKyc() {
    setActionError(null)
    setStarting(true)
    try {
      await apiClient.startKyc()
      showToast('KYC verification started.', 'success')
      await load()
    } catch (err) {
      setActionError(mapApiError(err).message)
    } finally {
      setStarting(false)
    }
  }

  const tone =
    kycStatus === 'approved'
      ? 'success'
      : kycStatus === 'pending'
        ? 'warning'
        : kycStatus === 'rejected' || kycStatus === 'failed'
          ? 'danger'
          : 'neutral'

  return (
    <AppShell
      title="Identity Verification (KYC)"
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Onboarding', to: '/onboarding/profile' },
        { label: 'KYC Status' },
      ]}
    >
      {loading ? (
        <PageSkeleton />
      ) : loadError ? (
        <div className="ps-alert ps-alert-error" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <span>{loadError}</span>
          <Button variant="outline" size="sm" onClick={() => void load()}>
            Retry
          </Button>
        </div>
      ) : (
        <div className="ps-card" style={{ maxWidth: '680px', display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '0.75rem' }}>
            <div>
              <h2 style={{ margin: 0, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>Verification Status</h2>
              <p style={{ margin: '0.25rem 0 0', fontSize: '0.9375rem', color: 'var(--color-gray-700)' }}>
                KYC approval unlocks your dedicated salary account and active automated split rules.
              </p>
            </div>
            {kycStatus ? <StatusBadge label={kycStatus.toUpperCase()} tone={tone} /> : null}
          </div>

          {actionError ? (
            <div className="ps-alert ps-alert-warning" role="alert">
              {actionError}
            </div>
          ) : null}

          {kycStatus === 'approved' ? (
            <div className="ps-alert ps-alert-success">
              Your identity is approved. You can now provision your salary account and activate split rules.
            </div>
          ) : (
            <div className="ps-alert ps-alert-info">
              While verification is {kycStatus ?? 'incomplete'}, you can still create wallets, save beneficiaries, and prepare draft split rules.
            </div>
          )}

          <div style={{ display: 'flex', gap: '0.75rem', flexWrap: 'wrap' }}>
            {kycStatus !== 'approved' ? (
              <Button onClick={handleStartKyc} loading={starting}>
                Start / Refresh KYC Verification
              </Button>
            ) : null}
            <Link to="/onboarding/salary-account" className="ps-btn ps-btn-outline ps-btn-md">
              Go to Salary Account
            </Link>
          </div>
        </div>
      )}
    </AppShell>
  )
}
