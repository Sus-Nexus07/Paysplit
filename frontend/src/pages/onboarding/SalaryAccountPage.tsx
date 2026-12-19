import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { KYCStatus, SalaryAccount } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'

export function SalaryAccountPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [kycStatus, setKycStatus] = useState<KYCStatus>('unverified')
  const [account, setAccount] = useState<SalaryAccount | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)

  const [identityType, setIdentityType] = useState<'bvn' | 'nin'>('bvn')
  const [identityNumber, setIdentityNumber] = useState('')
  const [provisioning, setProvisioning] = useState(false)
  const [provisionError, setProvisionError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(null)
    try {
      const me = await apiClient.getMe()
      setKycStatus(me.latest_kyc?.Status ?? me.profile?.kyc_status ?? 'unverified')
      setAccount(me.salary_account ?? null)
    } catch (err) {
      setLoadError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    apiClient
      .getMe()
      .then((me) => {
        if (active) {
          setKycStatus(me.latest_kyc?.Status ?? me.profile?.kyc_status ?? 'unverified')
          setAccount(me.salary_account ?? null)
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
  }, [apiClient])

  async function handleProvision(e: FormEvent) {
    e.preventDefault()
    setProvisionError(null)
    const trimmed = identityNumber.trim()
    if (!/^\d{11}$/.test(trimmed)) {
      setProvisionError('Enter a valid 11-digit BVN or NIN.')
      return
    }
    setProvisioning(true)
    try {
      const created = await apiClient.provisionSalaryAccount({
        identity_type: identityType,
        identity_number: trimmed,
      })
      setIdentityNumber('')
      setAccount(created)
      showToast('Salary account provisioned.', 'success')
    } catch (err) {
      setProvisionError(mapApiError(err).message)
    } finally {
      setProvisioning(false)
    }
  }

  async function handleCopy(text: string, label: string) {
    try {
      await navigator.clipboard.writeText(text)
      showToast(`${label} copied to clipboard.`, 'success')
    } catch {
      showToast('Could not access clipboard. Please copy manually.', 'warning')
    }
  }

  const accountStatus = (account?.status ?? 'pending').toLowerCase()
  const allBanks = (
    Array.isArray(account?.accounts) && account.accounts.length > 0
      ? account.accounts
      : account?.account_number
        ? [
            {
              bank_code: account.bank_code ?? '',
              bank_name: account.bank_name ?? '',
              account_number: account.account_number,
              account_name: account.account_name ?? '',
            },
          ]
        : []
  ).filter((b) => Boolean(b.account_number))

  return (
    <AppShell
      title="Dedicated Salary Account"
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Onboarding', to: '/onboarding/profile' },
        { label: 'Salary Account' },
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
      ) : account ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem', maxWidth: '720px' }}>
          <div className="ps-card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem', flexWrap: 'wrap', gap: '0.5rem' }}>
              <div>
                <h2 style={{ margin: 0, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
                  Share with your employer
                </h2>
                <p style={{ margin: '0.25rem 0 0', fontSize: '0.875rem', color: 'var(--color-gray-700)' }}>
                  Confirmed salary deposits into any account below automatically trigger your active split rules.
                </p>
              </div>
              <StatusBadge
                label={accountStatus.toUpperCase()}
                tone={accountStatus === 'active' ? 'success' : accountStatus === 'pending' ? 'warning' : 'danger'}
              />
            </div>

            {accountStatus === 'pending' && allBanks.length === 0 ? (
              <div className="ps-alert ps-alert-warning" role="status">
                Your salary account is being provisioned. Please check back shortly.
              </div>
            ) : accountStatus === 'failed' && allBanks.length === 0 ? (
              <div className="ps-alert ps-alert-error" role="alert">
                We couldn&apos;t provision your salary account right now. Please retry or contact support.
              </div>
            ) : null}

            <div style={{ display: 'grid', gap: '0.75rem' }}>
              {allBanks.map((bank) => (
                <div
                  key={`${bank.bank_code}-${bank.account_number}`}
                  className="ps-card-tint"
                  style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '1rem' }}
                >
                  <div>
                    <div style={{ fontSize: '0.8125rem', color: 'var(--color-gray-700)' }}>{bank.bank_name}</div>
                    <div style={{ fontSize: '1.375rem', fontWeight: 700, fontFamily: 'var(--font-mono)', color: 'var(--color-blue-850)' }}>
                      {bank.account_number}
                    </div>
                    <div style={{ fontSize: '0.875rem', color: 'var(--color-gray-800)' }}>{bank.account_name}</div>
                  </div>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => void handleCopy(bank.account_number, `${bank.bank_name} account number`)}
                  >
                    Copy number
                  </Button>
                </div>
              ))}
            </div>
          </div>
        </div>
      ) : (
        <div className="ps-card" style={{ maxWidth: '560px', display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          <h2 style={{ margin: 0, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
            Provision your Salary Account
          </h2>
          {kycStatus !== 'approved' && kycStatus !== 'verified' ? (
            <div className="ps-alert ps-alert-warning">
              <p style={{ margin: '0 0 0.5rem' }}>
                Identity verification (BVN/NIN + selfie) must be approved before you can provision a dedicated salary account.
              </p>
              <Link to="/onboarding/kyc" className="ps-btn ps-btn-primary ps-btn-sm">
                Complete KYC Verification
              </Link>
            </div>
          ) : (
            <form onSubmit={handleProvision} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
              {provisionError ? (
                <div className="ps-alert ps-alert-error" role="alert">
                  {provisionError}
                </div>
              ) : null}

              <Select
                label="Identity type"
                value={identityType}
                onChange={(e) => setIdentityType(e.target.value as 'bvn' | 'nin')}
                options={[
                  { value: 'bvn', label: 'Bank Verification Number (BVN)' },
                  { value: 'nin', label: 'National Identification Number (NIN)' },
                ]}
                required
              />

              <Input
                label="11-digit BVN or NIN"
                inputMode="numeric"
                maxLength={11}
                placeholder="22234918239"
                value={identityNumber}
                onChange={(e) => setIdentityNumber(e.target.value)}
                hint="Sent encrypted over TLS for virtual account verification only; never stored by PaySplit."
                required
              />

              <Button type="submit" loading={provisioning}>
                Provision Salary Account
              </Button>
            </form>
          )}
        </div>
      )}
    </AppShell>
  )
}
