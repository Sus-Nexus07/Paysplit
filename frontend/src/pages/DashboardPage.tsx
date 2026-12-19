import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../api/errors'
import type { DashboardData } from '../api/types'
import { useAuth } from '../auth/auth-context'
import { AppShell } from '../components/ui/AppShell'
import { Button } from '../components/ui/Button'
import { EmptyState } from '../components/ui/EmptyState'
import { PageSkeleton } from '../components/ui/Skeleton'
import { StatusBadge } from '../components/ui/StatusBadge'
import { useToast } from '../components/ui/toast-context'
import { formatKoboToNaira } from '../lib/money'
import { mapStatusDisplay } from '../lib/status'

const WALLET_TINTS = [
  'var(--color-wallet-green-bg)',
  'var(--color-wallet-orange-bg)',
  'var(--color-wallet-purple-bg)',
]

export function DashboardPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [data, setData] = useState<DashboardData | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await apiClient.getDashboard()
      setData(res)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    apiClient
      .getDashboard()
      .then((res) => {
        if (active) {
          setData(res)
          setError(null)
        }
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

  async function copyAccountNumber(accountNumber: string) {
    try {
      await navigator.clipboard.writeText(accountNumber)
      showToast('Salary account number copied.', 'success')
    } catch {
      showToast('Could not copy automatically.', 'warning')
    }
  }

  const wallets = data?.wallets ?? []
  const recentSplits = data?.recent_splits ?? []
  const recentTransactions = data?.recent_transactions ?? []
  const setupPrompts = data?.setup_prompts ?? []

  const firstName = data?.profile?.full_name?.split(' ')[0] || 'there'
  const kycStatus = data?.profile?.kyc_status
  const needsKyc = data ? kycStatus !== 'approved' && kycStatus !== 'verified' : false
  const kycActionRequired = kycStatus === 'rejected' || kycStatus === 'failed'
  const needsSalaryAccount = data ? !data.salary_account : false
  const provisioningPending = data?.salary_account?.status === 'pending'
  const providerUnavailable = setupPrompts.some((p) => /provider/i.test(p))

  return (
    <AppShell
      title="Dashboard"
      headerActions={
        <>
          <Link to="/wallets" className="ps-btn ps-btn-primary ps-btn-md">
            + Create Wallet
          </Link>
          <Link to="/rules/new" className="ps-btn ps-btn-outline ps-btn-md">
            + New Split Rule
          </Link>
        </>
      }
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
      ) : data ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
          <section className="ps-hero-dark" aria-label="Greeting and salary account summary">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', flexWrap: 'wrap', gap: '1rem' }}>
              <div>
                <h2 style={{ margin: 0, fontSize: '1.5rem', color: '#ffffff' }}>Welcome back, {firstName}!</h2>
                <p style={{ margin: '0.25rem 0 0', fontSize: '0.875rem', color: '#c2e5fc' }}>
                  Period: {data.period_label || 'Current cycle'} • Main available:{' '}
                  <strong>{formatKoboToNaira(data.main_balance_kobo)}</strong>
                  {data.main_reserved_kobo > 0
                    ? ` (${formatKoboToNaira(data.main_reserved_kobo)} reserved for pending transfers)`
                    : ''}
                </p>
              </div>
              {data.salary_account && (data.salary_account.account_number || data.salary_account.accounts?.[0]?.account_number) ? (
                <div
                  style={{
                    background: 'rgba(255,255,255,0.08)',
                    border: '1px solid rgba(255,255,255,0.16)',
                    borderRadius: 'var(--radius-md)',
                    padding: '0.75rem 1rem',
                    display: 'flex',
                    alignItems: 'center',
                    gap: '0.75rem',
                  }}
                >
                  <div>
                    <div style={{ fontSize: '0.75rem', color: '#c2e5fc' }}>
                      {data.salary_account.bank_name || data.salary_account.accounts?.[0]?.bank_name}
                    </div>
                    <div style={{ fontFamily: 'var(--font-mono)', fontWeight: 700, fontSize: '1rem' }}>
                      {data.salary_account.account_number || data.salary_account.accounts?.[0]?.account_number}
                    </div>
                  </div>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      void copyAccountNumber(
                        data.salary_account!.account_number || data.salary_account!.accounts?.[0]?.account_number || '',
                      )
                    }
                  >
                    Copy
                  </Button>
                </div>
              ) : null}
            </div>
          </section>

          {needsKyc || needsSalaryAccount || provisioningPending || providerUnavailable ? (
            <section className="ps-card" style={{ borderColor: 'var(--color-blue-200)', background: 'var(--color-blue-50)' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '1rem' }}>
                <div>
                  <strong style={{ color: 'var(--color-blue-850)' }}>
                    {kycActionRequired
                      ? 'KYC Action Required'
                      : kycStatus === 'in_review'
                        ? 'KYC Pending Review'
                        : needsKyc
                          ? 'Complete KYC Verification'
                          : provisioningPending
                            ? 'Salary Account Provisioning Pending'
                            : providerUnavailable
                              ? 'Payment Provider Unavailable'
                              : 'Provision your Salary Account'}
                  </strong>
                  <p style={{ margin: '0.25rem 0 0', fontSize: '0.875rem', color: 'var(--color-gray-700)' }}>
                    {kycActionRequired
                      ? 'Your previous verification attempt could not be approved. Please retry KYC with clear details.'
                      : kycStatus === 'in_review'
                        ? 'Your identity submission is awaiting review. Automated payouts stay paused until approved.'
                        : needsKyc
                          ? 'Verify your identity to unlock your dedicated salary account and activate automated split rules.'
                          : provisioningPending
                            ? 'Your dedicated salary account is being provisioned. Check back shortly.'
                            : providerUnavailable
                              ? 'Our payment provider is temporarily unavailable. Your existing balances are safe.'
                              : 'Generate your dedicated bank account number so incoming salary deposits trigger your splits.'}
                  </p>
                </div>
                <Link
                  to={needsKyc ? '/onboarding/kyc' : '/onboarding/salary-account'}
                  className="ps-btn ps-btn-primary ps-btn-sm"
                >
                  {needsKyc ? (kycActionRequired ? 'Retry KYC' : 'View KYC') : 'Salary Account'}
                </Link>
              </div>
            </section>
          ) : null}

          <section className="ps-grid-4" aria-label="Salary and balance metrics">
            <div className="ps-card">
              <div className="ps-field-hint" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.5rem' }}>
                <span>Salary Received ({data.period_label})</span>
                {data.salary_source_label ? <StatusBadge label={data.salary_source_label} tone="warning" /> : null}
              </div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)', marginTop: '0.25rem' }}>
                {formatKoboToNaira(data.salary_received_kobo)}
              </div>
              <div className="ps-field-hint" style={{ marginTop: '0.25rem' }}>
                External salary inflows only
              </div>
            </div>

            <div className="ps-card">
              <div className="ps-field-hint">Total Allocated</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)', marginTop: '0.25rem' }}>
                {formatKoboToNaira(data.total_allocated_kobo)}
              </div>
              <div className="ps-field-hint" style={{ marginTop: '0.25rem' }}>
                Internal splits &amp; payouts
              </div>
            </div>

            <div className="ps-card">
              <div className="ps-field-hint">Total in Wallets</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)', marginTop: '0.25rem' }}>
                {formatKoboToNaira(data.total_wallet_balance_kobo)}
              </div>
              <div className="ps-field-hint" style={{ marginTop: '0.25rem' }}>
                {wallets.length} active {wallets.length === 1 ? 'wallet' : 'wallets'}
              </div>
            </div>

            <div className="ps-card">
              <div className="ps-field-hint">Remaining in Main</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)', marginTop: '0.25rem' }}>
                {formatKoboToNaira(data.remaining_salary_kobo)}
              </div>
              <div className="ps-field-hint" style={{ marginTop: '0.25rem' }}>
                Next payday: {data.next_expected_salary_date || 'Not set'}{' '}
                <StatusBadge label="expected, not confirmed" tone="info" />
              </div>
            </div>
          </section>

          <section className="ps-grid-2" aria-label="Next split and recent activity">
            <div className="ps-card">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.5rem' }}>
                <h2 style={{ margin: 0, fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>Next Split</h2>
                <StatusBadge label="expected, not confirmed" tone="info" />
              </div>
              <p style={{ margin: '0 0 0.75rem', fontSize: '0.9375rem', color: 'var(--color-gray-700)' }}>
                Expected date: <strong>{data.next_expected_split_date || 'Not set'}</strong>
              </p>
              {recentSplits.length > 0 ? (
                <p className="ps-field-hint" style={{ margin: '0 0 0.75rem' }}>
                  Last execution: {recentSplits[0].Status} ({formatKoboToNaira(recentSplits[0].AllocatedKobo)} allocated)
                </p>
              ) : null}
              <Link to="/splits" className="ps-btn ps-btn-outline ps-btn-sm">
                View Splits &amp; Run Now
              </Link>
            </div>

            <div className="ps-card">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.5rem' }}>
                <h2 style={{ margin: 0, fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>Recent Activity</h2>
                <Link to="/transactions" style={{ fontSize: '0.875rem', fontWeight: 600 }}>
                  View all →
                </Link>
              </div>
              {data.salary_received_kobo === 0 && recentTransactions.length === 0 ? (
                <p className="ps-field-hint" style={{ margin: 0 }}>
                  No salary received yet. Once your employer pays into your salary account, deposits and splits will appear here.
                </p>
              ) : (
                <ul style={{ margin: 0, padding: 0, listStyle: 'none', display: 'grid', gap: '0.5rem' }}>
                  {recentTransactions.slice(0, 4).map((tx) => {
                    const disp = mapStatusDisplay(tx.status, tx.sub_status)
                    return (
                      <li
                        key={tx.id}
                        style={{
                          display: 'flex',
                          justifyContent: 'space-between',
                          alignItems: 'center',
                          gap: '0.5rem',
                          borderBottom: '1px solid var(--color-gray-100)',
                          paddingBottom: '0.35rem',
                        }}
                      >
                        <div>
                          <div style={{ fontSize: '0.875rem', fontWeight: 600 }}>{tx.description || tx.type}</div>
                          <div className="ps-field-hint">{tx.reference}</div>
                        </div>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
                          <StatusBadge label={disp.label} tone={disp.tone} />
                          <strong>{formatKoboToNaira(tx.amount_kobo)}</strong>
                        </div>
                      </li>
                    )
                  })}
                </ul>
              )}
            </div>
          </section>

          <section aria-label="Goal wallets">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.75rem' }}>
              <h2 style={{ margin: 0, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>Wallets</h2>
              <Link to="/wallets" style={{ fontSize: '0.875rem', fontWeight: 600 }}>
                View all wallets →
              </Link>
            </div>

            {wallets.length === 0 ? (
              <EmptyState
                title="No goal wallets yet"
                description="Create a goal wallet (like Emergency Buffer or Rent) to automatically set aside part of every salary."
                action={
                  <Link to="/wallets" className="ps-btn ps-btn-primary ps-btn-md">
                    Create your first wallet
                  </Link>
                }
              />
            ) : (
              <div className="ps-grid-3">
                {wallets.slice(0, 3).map((w, idx) => (
                  <Link
                    key={w.id}
                    to={`/wallets/${w.id}`}
                    className="ps-card"
                    style={{
                      background: WALLET_TINTS[idx % WALLET_TINTS.length],
                      textDecoration: 'none',
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      gap: '1rem',
                    }}
                  >
                    <div>
                      <div style={{ fontWeight: 700, color: 'var(--color-blue-850)' }}>{w.name}</div>
                      <div className="ps-field-hint">{w.category}</div>
                    </div>
                    <div style={{ fontWeight: 700, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
                      {formatKoboToNaira(w.available_kobo)}
                    </div>
                  </Link>
                ))}
              </div>
            )}
          </section>
        </div>
      ) : null}
    </AppShell>
  )
}
