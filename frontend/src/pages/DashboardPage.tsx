import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../api/errors'
import type { DashboardData, NotificationItem } from '../api/types'
import { useAuth } from '../auth/auth-context'
import { SetupWizardModal } from '../components/onboarding/SetupWizardModal'
import { AppShell } from '../components/ui/AppShell'
import { Button } from '../components/ui/Button'
import { EmptyState } from '../components/ui/EmptyState'
import { BellIcon, ChevronRightIcon, DownloadIcon, EyeIcon, EyeOffIcon, PlusIcon, WalletIcon } from '../components/ui/Icons'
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

const MOBILE_STACK_STYLES = [
  { bg: '#0c0f14', text: '#ffffff', sub: '#94a3b8' },
  { bg: '#33a7f5', text: '#061523', sub: '#0f324a' },
  { bg: '#ffffff', text: '#0f324a', sub: '#5f5f5f' },
]

function formatLagosDate(d: Date): string {
  try {
    return new Intl.DateTimeFormat('en-US', {
      timeZone: 'Africa/Lagos',
      weekday: 'long',
      month: 'long',
      day: 'numeric',
      year: 'numeric',
    }).format(d)
  } catch {
    return d.toDateString()
  }
}

export function DashboardPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [data, setData] = useState<DashboardData | null>(null)
  const [latestNotification, setLatestNotification] = useState<NotificationItem | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [balanceHidden, setBalanceHidden] = useState(false)
  const [wizardOpen, setWizardOpen] = useState(false)
  const [txFilter, setTxFilter] = useState<'all' | 'wallet' | 'beneficiary'>('all')
  const [txSearch, setTxSearch] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [dashRes, notifRes] = await Promise.allSettled([apiClient.getDashboard(), apiClient.listNotifications(5, 0)])
      if (dashRes.status === 'fulfilled') {
        setData(dashRes.value)
      } else {
        throw dashRes.reason
      }
      if (notifRes.status === 'fulfilled') {
        const list = Array.isArray(notifRes.value?.notifications) ? notifRes.value.notifications : []
        setLatestNotification(list[0] ?? null)
      }
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    Promise.allSettled([apiClient.getDashboard(), apiClient.listNotifications(5, 0)])
      .then(([dashRes, notifRes]) => {
        if (!active) return
        if (dashRes.status === 'fulfilled') {
          setData(dashRes.value)
          setError(null)
        } else {
          setError(mapApiError(dashRes.reason).message)
        }
        if (notifRes.status === 'fulfilled') {
          const list = Array.isArray(notifRes.value?.notifications) ? notifRes.value.notifications : []
          setLatestNotification(list[0] ?? null)
        }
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
  const kycDone = kycStatus === 'approved' || kycStatus === 'verified'
  const needsKyc = data ? !kycDone : false
  const kycActionRequired = kycStatus === 'rejected' || kycStatus === 'failed'
  const needsSalaryAccount = data ? !data.salary_account : false
  const provisioningPending = data?.salary_account?.status === 'pending'
  const providerUnavailable = setupPrompts.some((p) => /provider/i.test(p))
  const setupDone = wallets.length > 0 && Boolean(data?.profile?.expected_salary_day)
  const onboardingPct = kycDone && setupDone ? 100 : kycDone ? 67 : 34

  const filteredTx = recentTransactions.filter((tx) => {
    if (txFilter === 'wallet' && tx.type !== 'wallet_allocation' && tx.type !== 'wallet_to_main') return false
    if (txFilter === 'beneficiary' && tx.type !== 'beneficiary_transfer') return false
    if (txSearch.trim()) {
      const q = txSearch.trim().toLowerCase()
      return (
        (tx.description || '').toLowerCase().includes(q) ||
        (tx.reference || '').toLowerCase().includes(q)
      )
    }
    return true
  })

  const acctNum = data?.salary_account?.account_number || data?.salary_account?.accounts?.[0]?.account_number || ''
  const acctBank = data?.salary_account?.bank_name || data?.salary_account?.accounts?.[0]?.bank_name || ''
  const maskedAcct = acctNum ? `*****${acctNum.slice(-4)}` : 'Not provisioned'

  return (
    <AppShell title="Dashboard" hidePageHeader>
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
          {/* Dark Hero Banner (Figma p-130 / p-103) */}
          <section className="ps-hero-dark" aria-label="Greeting and quick actions" style={{ marginBottom: 0 }}>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: '1.25rem', alignItems: 'center' }}>
              <div>
                <h1 style={{ margin: 0, fontSize: '1.65rem', fontWeight: 500, color: '#ffffff' }}>
                  Good Afternoon, {firstName}!
                </h1>
                <p style={{ margin: '0.25rem 0 0', fontSize: '0.8125rem', color: '#cbd5e1' }}>
                  {formatLagosDate(new Date())} · {data.period_label || 'Current cycle'}
                </p>
                {data.salary_source_label ? (
                  <div style={{ marginTop: '0.5rem' }}>
                    <StatusBadge label={data.salary_source_label} tone="warning" />
                  </div>
                ) : null}
              </div>

              <div
                style={{
                  background: 'rgba(255, 255, 255, 0.06)',
                  border: '1px solid rgba(255, 255, 255, 0.14)',
                  borderRadius: 'var(--radius-md)',
                  padding: '0.85rem 1rem',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: '0.4rem',
                }}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: '0.75rem', color: '#cbd5e1' }}>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
                    <BellIcon size={14} /> Notification
                  </span>
                  <Link to="/notifications" style={{ color: '#85caf9', fontWeight: 600 }}>
                    View ›
                  </Link>
                </div>
                <p style={{ margin: 0, fontSize: '0.8125rem', color: '#f8fafc', lineHeight: 1.4 }}>
                  {latestNotification
                    ? latestNotification.Message
                    : needsKyc
                      ? 'Welcome to PaySplit. Your next step is to complete identity verification.'
                      : 'All split rules are active and ready for your next confirmed salary deposit.'}
                </p>
              </div>

              <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.65rem', flexWrap: 'wrap' }}>
                <Link
                  to="/transactions"
                  className="ps-btn ps-btn-outline ps-btn-md"
                  style={{ background: 'rgba(255,255,255,0.08)', color: '#ffffff', borderColor: 'rgba(255,255,255,0.22)' }}
                >
                  <DownloadIcon size={16} /> Export
                </Link>
                <Link to="/wallets" className="ps-btn ps-btn-primary ps-btn-md">
                  <PlusIcon size={16} /> Create Wallet
                </Link>
              </div>
            </div>
          </section>

          {/* Onboarding Checklist Card (Figma p-123) when KYC or setup incomplete */}
          {onboardingPct < 100 ? (
            <section className="ps-card" aria-label="Complete onboarding checklist" style={{ borderColor: 'var(--color-blue-150)' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '1rem', marginBottom: '1rem' }}>
                <div>
                  <h2 style={{ margin: 0, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>Complete your account setup</h2>
                  <p style={{ margin: '0.25rem 0 0', fontSize: '0.875rem', color: 'var(--color-gray-600)' }}>
                    {kycActionRequired
                      ? 'Your previous KYC attempt requires attention.'
                      : kycStatus === 'in_review'
                        ? 'Your KYC is pending review. Automated payouts remain paused until approved.'
                        : providerUnavailable
                          ? 'Payment provider temporarily unavailable. Existing balances are safe.'
                          : 'Verify your account to upgrade to Tier 2, unlock splitting, and get a dedicated salary account.'}
                  </p>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem' }}>
                  <div
                    aria-label={`Onboarding ${onboardingPct}% complete`}
                    style={{
                      width: '56px',
                      height: '56px',
                      borderRadius: '9999px',
                      background: `conic-gradient(#33A7F5 ${onboardingPct * 3.6}deg, #EBF6FE 0deg)`,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                    }}
                  >
                    <span
                      style={{
                        width: '42px',
                        height: '42px',
                        borderRadius: '9999px',
                        background: '#ffffff',
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        fontSize: '0.75rem',
                        fontWeight: 700,
                        color: 'var(--color-blue-850)',
                      }}
                    >
                      {onboardingPct}%
                    </span>
                  </div>
                </div>
              </div>

              <div className="ps-grid-3">
                <div className="ps-card" style={{ padding: '0.85rem', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <div>
                    <div style={{ fontWeight: 600, fontSize: '0.9375rem' }}>Signup Account</div>
                    <div className="ps-field-hint">Email verified</div>
                  </div>
                  <StatusBadge label="Done" tone="success" />
                </div>

                <div className="ps-card" style={{ padding: '0.85rem', display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.5rem' }}>
                  <div>
                    <div style={{ fontWeight: 600, fontSize: '0.9375rem' }}>Complete KYC</div>
                    <div className="ps-field-hint">BVN / NIN + liveness</div>
                  </div>
                  {kycDone ? (
                    <StatusBadge label="Done" tone="success" />
                  ) : (
                    <Link to="/onboarding/kyc" className="ps-btn ps-btn-primary ps-btn-sm">
                      {kycActionRequired ? 'Retry' : kycStatus === 'in_review' ? 'Pending' : 'Start'}
                    </Link>
                  )}
                </div>

                <div className="ps-card" style={{ padding: '0.85rem', display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.5rem' }}>
                  <div>
                    <div style={{ fontWeight: 600, fontSize: '0.9375rem' }}>Setup Checklist</div>
                    <div className="ps-field-hint">Payday, wallet &amp; rule</div>
                  </div>
                  {setupDone ? (
                    <StatusBadge label="Done" tone="success" />
                  ) : (
                    <Button size="sm" onClick={() => setWizardOpen(true)}>
                      Start
                    </Button>
                  )}
                </div>
              </div>
            </section>
          ) : null}

          {/* Balance & KPI Row (Figma p-103 / p-032 / p-035) */}
          <section className="ps-grid-4" aria-label="Salary and balance metrics">
            <div className="ps-card" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'space-between', gap: '0.4rem' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <span className="ps-field-hint" style={{ fontWeight: 600 }}>Salary Account Balance</span>
                <button
                  type="button"
                  className="ps-icon-btn"
                  style={{ width: '32px', height: '32px', border: 'none' }}
                  aria-label={balanceHidden ? 'Show balance' : 'Hide balance'}
                  onClick={() => setBalanceHidden((v) => !v)}
                >
                  {balanceHidden ? <EyeOffIcon size={16} /> : <EyeIcon size={16} />}
                </button>
              </div>
              <div style={{ fontSize: '1.65rem', fontWeight: 700, color: 'var(--color-black)' }}>
                {balanceHidden ? '****.**' : formatKoboToNaira(data.main_balance_kobo)}
              </div>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.5rem', flexWrap: 'wrap' }}>
                <span className="ps-field-hint">
                  {maskedAcct} {acctBank ? `· ${acctBank.split('/')[0].trim()}` : ''}
                </span>
                {acctNum ? (
                  <button
                    type="button"
                    onClick={() => void copyAccountNumber(acctNum)}
                    style={{ background: 'none', border: 'none', padding: 0, color: 'var(--color-blue-700)', fontSize: '0.75rem', fontWeight: 600, cursor: 'pointer' }}
                  >
                    Copy
                  </button>
                ) : (
                  <Link to={needsSalaryAccount ? '/onboarding/salary-account' : '/onboarding/kyc'} style={{ fontSize: '0.75rem', fontWeight: 600 }}>
                    {provisioningPending ? 'Pending' : 'View Account Details'}
                  </Link>
                )}
              </div>
            </div>

            <div className="ps-card-tint" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'space-between', gap: '0.4rem' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <span className="ps-field-hint" style={{ fontWeight: 600 }}>Split Allocation</span>
                <Link to="/splits" aria-label="View split executions" style={{ color: 'var(--color-gray-700)' }}>
                  <ChevronRightIcon size={16} />
                </Link>
              </div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>
                {balanceHidden ? '****.**' : formatKoboToNaira(data.total_allocated_kobo)}
              </div>
              <div className="ps-field-hint">
                Received: {balanceHidden ? '****.**' : formatKoboToNaira(data.salary_received_kobo)}
              </div>
            </div>

            <div className="ps-card-tint" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'space-between', gap: '0.4rem' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <span className="ps-field-hint" style={{ fontWeight: 600 }}>Total in Wallets</span>
                <Link to="/wallets" aria-label="View wallets" style={{ color: 'var(--color-gray-700)' }}>
                  <ChevronRightIcon size={16} />
                </Link>
              </div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>
                {balanceHidden ? '****.**' : formatKoboToNaira(data.total_wallet_balance_kobo)}
              </div>
              <div className="ps-field-hint">
                {wallets.length} active {wallets.length === 1 ? 'wallet' : 'wallets'}
              </div>
            </div>

            <div className="ps-card-tint" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'space-between', gap: '0.4rem' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <span className="ps-field-hint" style={{ fontWeight: 600 }}>Expected Next Split Run</span>
                <Link to="/splits" aria-label="View splits" style={{ color: 'var(--color-gray-700)' }}>
                  <ChevronRightIcon size={16} />
                </Link>
              </div>
              <div style={{ fontSize: '1.35rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>
                {data.next_expected_split_date || 'Not set'}
              </div>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '0.4rem', flexWrap: 'wrap' }}>
                <StatusBadge label="expected, not confirmed" tone="info" />
                {data.unallocated_salary_kobo > 0 ? (
                  <Link to="/splits" className="ps-btn ps-btn-primary ps-btn-sm">
                    Run Now
                  </Link>
                ) : null}
              </div>
            </div>
          </section>

          {/* Main Dashboard Grid: Recent Activity + Wallets */}
          <section style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 300px), 1fr))', gap: '1.25rem' }}>
            {/* Recent Activity & Splits */}
            <div className="ps-card" style={{ gridColumn: 'span 1' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '0.75rem', marginBottom: '0.85rem' }}>
                <h2 style={{ margin: 0, fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>Recent Activity &amp; Splits</h2>
                <div style={{ display: 'flex', gap: '0.4rem', flexWrap: 'wrap', alignItems: 'center' }}>
                  <input
                    type="search"
                    placeholder="Search"
                    aria-label="Search recent activity"
                    value={txSearch}
                    onChange={(e) => setTxSearch(e.target.value)}
                    className="ps-input"
                    style={{ width: '130px', minHeight: '34px', padding: '0.25rem 0.6rem', fontSize: '0.8125rem' }}
                  />
                  <div style={{ display: 'inline-flex', background: 'var(--color-gray-50)', borderRadius: 'var(--radius-sm)', padding: '2px', border: '1px solid var(--color-gray-150)' }}>
                    {(['all', 'wallet', 'beneficiary'] as const).map((tab) => (
                      <button
                        key={tab}
                        type="button"
                        onClick={() => setTxFilter(tab)}
                        style={{
                          border: 'none',
                          borderRadius: '6px',
                          padding: '0.25rem 0.55rem',
                          fontSize: '0.75rem',
                          fontWeight: 600,
                          cursor: 'pointer',
                          background: txFilter === tab ? '#ffffff' : 'transparent',
                          color: txFilter === tab ? 'var(--color-blue-850)' : 'var(--color-gray-600)',
                        }}
                      >
                        {tab === 'all' ? 'All' : tab === 'wallet' ? 'Wallets' : 'Beneficiaries'}
                      </button>
                    ))}
                  </div>
                </div>
              </div>

              {filteredTx.length === 0 ? (
                <div style={{ padding: '2rem 1rem', textAlign: 'center' }}>
                  <strong style={{ display: 'block', color: 'var(--color-gray-800)' }}>No activity yet</strong>
                  <p className="ps-field-hint" style={{ margin: '0.35rem 0 0' }}>
                    Activities will be displayed here once a salary deposit or split runs.
                  </p>
                </div>
              ) : (
                <>
                  <div className="ps-desktop-table">
                    <table className="ps-table">
                      <thead>
                        <tr>
                          <th>Destination / Rule</th>
                          <th>Date</th>
                          <th>Status</th>
                          <th style={{ textAlign: 'right' }}>Amount</th>
                        </tr>
                      </thead>
                      <tbody>
                        {filteredTx.slice(0, 5).map((tx) => {
                          const disp = mapStatusDisplay(tx.status, tx.sub_status)
                          return (
                            <tr key={tx.id}>
                              <td>
                                <div style={{ fontWeight: 600 }}>{tx.description || tx.type}</div>
                                <div className="ps-field-hint">{tx.reference}</div>
                              </td>
                              <td className="ps-field-hint">{new Date(tx.created_at).toLocaleDateString('en-NG', { timeZone: 'Africa/Lagos' })}</td>
                              <td>
                                <StatusBadge label={disp.label} tone={disp.tone} />
                              </td>
                              <td style={{ textAlign: 'right', fontWeight: 600 }}>
                                {balanceHidden ? '****.**' : formatKoboToNaira(tx.amount_kobo)}
                              </td>
                            </tr>
                          )
                        })}
                      </tbody>
                    </table>
                  </div>

                  <div className="ps-mobile-cards">
                    {filteredTx.slice(0, 5).map((tx) => {
                      const disp = mapStatusDisplay(tx.status, tx.sub_status)
                      return (
                        <div
                          key={tx.id}
                          style={{
                            border: '1px solid var(--color-gray-150)',
                            borderRadius: 'var(--radius-md)',
                            padding: '0.75rem',
                            display: 'flex',
                            justifyContent: 'space-between',
                            alignItems: 'center',
                            gap: '0.5rem',
                          }}
                        >
                          <div style={{ minWidth: 0 }}>
                            <div style={{ fontWeight: 600, fontSize: '0.875rem', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                              {tx.description || tx.type}
                            </div>
                            <div className="ps-field-hint">{tx.reference}</div>
                          </div>
                          <div style={{ textAlign: 'right', flexShrink: 0 }}>
                            <div style={{ fontWeight: 700, fontSize: '0.875rem' }}>
                              {balanceHidden ? '****.**' : formatKoboToNaira(tx.amount_kobo)}
                            </div>
                            <StatusBadge label={disp.label} tone={disp.tone} />
                          </div>
                        </div>
                      )
                    })}
                  </div>
                </>
              )}

              <div style={{ marginTop: '0.85rem', display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: '0.8125rem' }}>
                <span className="ps-field-hint">
                  {recentSplits.length > 0
                    ? `Last split: ${recentSplits[0].Status} (${formatKoboToNaira(recentSplits[0].AllocatedKobo)})`
                    : 'No splits executed yet'}
                </span>
                <Link to="/transactions" style={{ fontWeight: 600 }}>
                  View Full Ledger ›
                </Link>
              </div>
            </div>

            {/* Wallets Card (Desktop tinted list + Mobile stacked cards p-102) */}
            <div className="ps-card">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.85rem' }}>
                <h2 style={{ margin: 0, fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>Wallets</h2>
                <Link to="/wallets" aria-label="View all wallets" style={{ fontSize: '0.875rem', fontWeight: 600 }}>
                  All wallets ›
                </Link>
              </div>

              {wallets.length === 0 ? (
                <EmptyState
                  title="No wallet yet"
                  description="You have no wallet to display yet. Create a wallet."
                  action={
                    <Link to="/wallets" className="ps-btn ps-btn-primary ps-btn-sm">
                      Create Wallet
                    </Link>
                  }
                />
              ) : (
                <>
                  <div className="ps-desktop-table ps-wallet-list-desktop">
                    {wallets.slice(0, 3).map((w, idx) => (
                      <Link
                        key={w.id}
                        to={`/wallets/${w.id}`}
                        style={{
                          background: WALLET_TINTS[idx % WALLET_TINTS.length],
                          borderRadius: 'var(--radius-md)',
                          padding: '0.85rem 1rem',
                          textDecoration: 'none',
                          display: 'flex',
                          justifyContent: 'space-between',
                          alignItems: 'center',
                          gap: '0.75rem',
                        }}
                      >
                        <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                          <span
                            style={{
                              width: '36px',
                              height: '36px',
                              borderRadius: '10px',
                              background: '#ffffff',
                              display: 'inline-flex',
                              alignItems: 'center',
                              justifyContent: 'center',
                              color: 'var(--color-blue-850)',
                            }}
                          >
                            <WalletIcon size={18} />
                          </span>
                          <div>
                            <div style={{ fontWeight: 700, color: 'var(--color-blue-850)' }}>{w.name}</div>
                            <div className="ps-field-hint">{w.category}</div>
                          </div>
                        </div>
                        <div style={{ fontWeight: 700, fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>
                          {balanceHidden ? '****.**' : formatKoboToNaira(w.available_kobo)}
                        </div>
                      </Link>
                    ))}
                  </div>

                  {/* Mobile Stacked Wallet Cards (Figma p-102) */}
                  <div className="ps-mobile-cards" style={{ gap: 0 }}>
                    {wallets.slice(0, 3).map((w, idx) => {
                      const st = MOBILE_STACK_STYLES[idx % MOBILE_STACK_STYLES.length]
                      return (
                        <Link
                          key={w.id}
                          to={`/wallets/${w.id}`}
                          style={{
                            background: st.bg,
                            color: st.text,
                            border: '1px solid var(--color-gray-150)',
                            borderRadius: '18px',
                            padding: '1rem 1rem 1.35rem',
                            marginTop: idx > 0 ? '-14px' : 0,
                            textDecoration: 'none',
                            display: 'flex',
                            justifyContent: 'space-between',
                            alignItems: 'center',
                            boxShadow: '0 4px 12px rgba(0,0,0,0.08)',
                          }}
                        >
                          <div style={{ display: 'flex', alignItems: 'center', gap: '0.65rem' }}>
                            <span
                              style={{
                                width: '36px',
                                height: '36px',
                                borderRadius: '10px',
                                background: idx === 0 ? '#ffffff' : '#0f172a',
                                color: idx === 0 ? '#0f172a' : '#ffffff',
                                display: 'inline-flex',
                                alignItems: 'center',
                                justifyContent: 'center',
                              }}
                            >
                              <WalletIcon size={18} />
                            </span>
                            <div>
                              <div style={{ fontWeight: 700 }}>{w.name}</div>
                              <div style={{ fontSize: '0.75rem', color: st.sub }}>{w.category}</div>
                            </div>
                          </div>
                          <div style={{ fontWeight: 700, fontSize: '1.0625rem' }}>
                            {balanceHidden ? '****.**' : formatKoboToNaira(w.available_kobo)}
                          </div>
                        </Link>
                      )
                    })}
                  </div>
                </>
              )}
            </div>
          </section>
        </div>
      ) : null}

      <SetupWizardModal
        open={wizardOpen}
        initialCountry={data?.profile?.country}
        initialPhone={data?.profile?.phone}
        initialSalaryDay={data?.profile?.expected_salary_day}
        onClose={() => setWizardOpen(false)}
        onCompleted={() => void load()}
      />
    </AppShell>
  )
}
