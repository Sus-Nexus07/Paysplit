import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type {
  AdminPlatformStats,
  AdminSimulatePayInResponse,
  AdminSimulatedRun,
  AdminUserDetail,
  AdminUserSummary,
  PendingKYCVerification,
  ReconciliationReport,
} from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { DataTable } from '../../components/ui/DataTable'
import { EmptyState } from '../../components/ui/EmptyState'
import { Input } from '../../components/ui/Input'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { formatKoboToNaira, parseNairaToKobo } from '../../lib/money'
import { mapStatusDisplay } from '../../lib/status'

type AdminTab = 'users' | 'payin' | 'runs' | 'kyc' | 'reconciliation'

function eligibilityReason(u: AdminUserSummary): string | null {
  if (u.EligibleForPayIn) return null
  if (u.KYCStatus !== 'approved' && u.KYCStatus !== 'verified') {
    return `KYC status is ${u.KYCStatus} (must be approved)`
  }
  if (!u.HasSalaryAccount) {
    return 'Salary account not provisioned yet'
  }
  return 'Not eligible for simulated pay-in'
}

export function AdminPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [tab, setTab] = useState<AdminTab>('users')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [stats, setStats] = useState<AdminPlatformStats | null>(null)
  const [users, setUsers] = useState<AdminUserSummary[]>([])
  const [search, setSearch] = useState('')
  const [kycFilter, setKycFilter] = useState('')

  // Pay-in state
  const [selectedUserId, setSelectedUserId] = useState('')
  const [selectedUserDetail, setSelectedUserDetail] = useState<AdminUserDetail | null>(null)
  const [payinNaira, setPayinNaira] = useState('')
  const [payinBusy, setPayinBusy] = useState(false)
  const [payinResult, setPayinResult] = useState<AdminSimulatePayInResponse | null>(null)
  const [payinRunDetail, setPayinRunDetail] = useState<AdminSimulatedRun | null>(null)

  // Simulated runs
  const [simRuns, setSimRuns] = useState<AdminSimulatedRun[]>([])

  // KYC pending queue
  const [pendingKyc, setPendingKyc] = useState<PendingKYCVerification[]>([])
  const [rejectReason, setRejectReason] = useState<Record<string, string>>({})
  const [kycBusyId, setKycBusyId] = useState<string | null>(null)

  // Reconciliation
  const [recon, setRecon] = useState<ReconciliationReport | null>(null)

  useEffect(() => {
    let active = true
    apiClient
      .adminListUsers({
        search: search.trim() || undefined,
        kyc_status: kycFilter || undefined,
        limit: 50,
        offset: 0,
      })
      .then((res) => {
        if (!active) return
        setStats(res.stats)
        setUsers(res.users)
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
  }, [apiClient, search, kycFilter])

  const loadTabExtras = useCallback(
    async (targetTab: AdminTab) => {
      try {
        if (targetTab === 'runs') {
          const r = await apiClient.adminListSimulatedPayIns(30, 0)
          setSimRuns(r.simulated_payins)
        } else if (targetTab === 'kyc') {
          const k = await apiClient.adminListPendingKYC(30, 0)
          setPendingKyc(k.verifications)
        } else if (targetTab === 'reconciliation') {
          const rep = await apiClient.adminReconcileLedger()
          setRecon(rep)
        }
      } catch (err) {
        showToast(mapApiError(err).message, 'error')
      }
    },
    [apiClient, showToast],
  )

  useEffect(() => {
    if (tab !== 'runs' && tab !== 'kyc' && tab !== 'reconciliation') return
    let active = true
    if (tab === 'runs') {
      apiClient
        .adminListSimulatedPayIns(30, 0)
        .then((r) => {
          if (active) setSimRuns(r.simulated_payins)
        })
        .catch((err) => {
          if (active) showToast(mapApiError(err).message, 'error')
        })
    } else if (tab === 'kyc') {
      apiClient
        .adminListPendingKYC(30, 0)
        .then((k) => {
          if (active) setPendingKyc(k.verifications)
        })
        .catch((err) => {
          if (active) showToast(mapApiError(err).message, 'error')
        })
    } else if (tab === 'reconciliation') {
      apiClient
        .adminReconcileLedger()
        .then((rep) => {
          if (active) setRecon(rep)
        })
        .catch((err) => {
          if (active) showToast(mapApiError(err).message, 'error')
        })
    }
    return () => {
      active = false
    }
  }, [tab, apiClient, showToast])

  useEffect(() => {
    if (!selectedUserId) return
    let active = true
    apiClient
      .adminGetUserDetail(selectedUserId)
      .then((d) => {
        if (active) setSelectedUserDetail(d)
      })
      .catch((err) => {
        if (active) showToast(mapApiError(err).message, 'error')
      })
    return () => {
      active = false
    }
  }, [apiClient, selectedUserId, showToast])

  async function handleSimulatePayIn(e: FormEvent) {
    e.preventDefault()
    if (!selectedUserId) {
      showToast('Select an eligible user first.', 'warning')
      return
    }
    let amountKobo: number
    try {
      amountKobo = parseNairaToKobo(payinNaira)
    } catch (err) {
      showToast(err instanceof Error ? err.message : 'Enter a valid positive amount in Naira.', 'error')
      return
    }
    if (amountKobo <= 0) {
      showToast('Enter a valid positive amount in Naira.', 'error')
      return
    }
    setPayinBusy(true)
    setPayinResult(null)
    setPayinRunDetail(null)
    try {
      const res = await apiClient.adminSimulatePayIn(selectedUserId, amountKobo)
      setPayinResult(res)
      showToast('Simulated pay-in completed.', 'success')
      const runs = await apiClient.adminListSimulatedPayIns(10, 0)
      setSimRuns(runs.simulated_payins)
      const matched = runs.simulated_payins.find((r) => r.PayCycle?.ID === res.pay_cycle_id)
      if (matched) setPayinRunDetail(matched)
    } catch (err) {
      showToast(mapApiError(err).message, 'error')
    } finally {
      setPayinBusy(false)
    }
  }

  async function handleApproveKyc(id: string) {
    setKycBusyId(id)
    try {
      await apiClient.adminApproveKYC(id)
      setPendingKyc((prev) => prev.filter((k) => k.ID !== id))
      showToast('KYC approved.', 'success')
    } catch (err) {
      showToast(mapApiError(err).message, 'error')
    } finally {
      setKycBusyId(null)
    }
  }

  async function handleRejectKyc(id: string) {
    const reason = (rejectReason[id] || '').trim()
    if (!reason) {
      showToast('Enter a rejection reason.', 'warning')
      return
    }
    setKycBusyId(id)
    try {
      await apiClient.adminRejectKYC(id, reason)
      setPendingKyc((prev) => prev.filter((k) => k.ID !== id))
      showToast('KYC rejected.', 'info')
    } catch (err) {
      showToast(mapApiError(err).message, 'error')
    } finally {
      setKycBusyId(null)
    }
  }

  const eligibleUsers = users.filter((u) => u.EligibleForPayIn)
  const ineligibleUsers = users.filter((u) => !u.EligibleForPayIn)

  return (
    <AppShell
      title="Admin Console"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Admin' }]}
    >
      <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
        {stats ? (
          <section className="ps-grid-4" aria-label="Platform statistics">
            <div className="ps-card">
              <div className="ps-field-hint">Total Users</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>{stats.TotalUsers}</div>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Verified Users</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-success)' }}>{stats.VerifiedUsers}</div>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Unverified Users</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-warning)' }}>{stats.UnverifiedUsers}</div>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Confirmed Salary Volume</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>
                {formatKoboToNaira(stats.TotalConfirmedSalaryKobo)}
              </div>
            </div>
          </section>
        ) : null}

        <div role="tablist" aria-label="Admin sections" style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
          {(
            [
              ['users', 'Users'],
              ['payin', 'Simulate Pay-In (Sandbox)'],
              ['runs', 'Simulated Runs'],
              ['kyc', 'KYC Review Queue'],
              ['reconciliation', 'Reconciliation'],
            ] as const
          ).map(([key, label]) => (
            <Button
              key={key}
              role="tab"
              aria-selected={tab === key}
              variant={tab === key ? 'primary' : 'outline'}
              size="sm"
              onClick={() => setTab(key)}
            >
              {label}
            </Button>
          ))}
        </div>

        {tab === 'users' ? (
          <section className="ps-card" style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            <div className="ps-grid-2">
              <Input
                label="Search users"
                placeholder="Name or email"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
              <Select
                label="Verification status"
                value={kycFilter}
                onChange={(e) => setKycFilter(e.target.value)}
                options={[
                  { value: '', label: 'All' },
                  { value: 'approved', label: 'Approved' },
                  { value: 'in_review', label: 'Pending review' },
                  { value: 'unverified', label: 'Unverified' },
                  { value: 'rejected', label: 'Rejected' },
                ]}
              />
            </div>

            {loading ? (
              <PageSkeleton />
            ) : error ? (
              <div className="ps-alert ps-alert-error" role="alert">
                {error}
              </div>
            ) : (
              <DataTable
                caption="Platform users"
                rows={users}
                getRowKey={(u) => u.ID}
                columns={[
                  {
                    key: 'user',
                    header: 'User',
                    render: (u) => (
                      <div>
                        <strong>{u.FullName || u.Email}</strong>
                        <div className="ps-field-hint">{u.Email}</div>
                      </div>
                    ),
                  },
                  { key: 'country', header: 'Country', render: (u) => u.Country || '—' },
                  {
                    key: 'kyc',
                    header: 'Verification',
                    render: (u) => {
                      const d = mapStatusDisplay(u.KYCStatus)
                      return <StatusBadge label={d.label} tone={d.tone} />
                    },
                  },
                  {
                    key: 'eligibility',
                    header: 'Pay-in Eligibility',
                    render: (u) => {
                      const reason = eligibilityReason(u)
                      return reason ? (
                        <span className="ps-field-hint">{reason}</span>
                      ) : (
                        <StatusBadge label="Eligible" tone="success" />
                      )
                    },
                  },
                  {
                    key: 'actions',
                    header: 'Actions',
                    render: (u) => (
                      <div style={{ display: 'flex', gap: '0.5rem', justifyContent: 'flex-end' }}>
                        {u.EligibleForPayIn ? (
                          <Button
                            variant="primary"
                            size="sm"
                            onClick={() => {
                              setSelectedUserId(u.ID)
                              setTab('payin')
                            }}
                          >
                            Pay-in
                          </Button>
                        ) : null}
                        <Link to={`/admin/users/${u.ID}`} className="ps-btn ps-btn-outline ps-btn-sm">
                          Detail
                        </Link>
                      </div>
                    ),
                  },
                ]}
              />
            )}
          </section>
        ) : null}

        {tab === 'payin' ? (
          <section className="ps-card" style={{ display: 'grid', gap: '1rem' }} aria-label="Simulated sandbox pay-in">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '0.5rem' }}>
              <h2 style={{ margin: 0, fontSize: '1.125rem' }}>Admin Pay-In (Sandbox Simulation)</h2>
              <StatusBadge label="Simulated (sandbox)" tone="warning" />
            </div>

            <form onSubmit={(e) => void handleSimulatePayIn(e)} style={{ display: 'grid', gap: '1rem' }}>
              <Select
                label="Eligible User"
                value={selectedUserId}
                onChange={(e) => {
                  const next = e.target.value
                  setSelectedUserId(next)
                  if (!next) setSelectedUserDetail(null)
                }}
                options={[
                  { value: '', label: 'Select an eligible user...' },
                  ...eligibleUsers.map((u) => ({
                    value: u.ID,
                    label: `${u.FullName || u.Email} (${u.Email})`,
                  })),
                ]}
              />

              {selectedUserDetail ? (
                <div className="ps-card" style={{ background: 'var(--color-surface-subtle)' }}>
                  <h3 style={{ margin: '0 0 0.5rem', fontSize: '0.9375rem' }}>
                    Active Split Rules ({selectedUserDetail.split_rules.filter((r) => r.status === 'active').length})
                  </h3>
                  {selectedUserDetail.split_rules.filter((r) => r.status === 'active').length === 0 ? (
                    <p className="ps-field-hint" style={{ margin: 0 }}>
                      No active rules. Entire pay-in will remain in Main wallet.
                    </p>
                  ) : (
                    <ul style={{ margin: 0, paddingLeft: '1.25rem' }}>
                      {selectedUserDetail.split_rules
                        .filter((r) => r.status === 'active')
                        .map((r) => (
                          <li key={r.id}>
                            <strong>{r.name}</strong> ({r.target_type}) —{' '}
                            {r.allocation_type === 'fixed'
                              ? formatKoboToNaira(r.fixed_amount_kobo ?? 0)
                              : `${((r.percentage_bps ?? 0) / 100).toFixed(2)}%`}{' '}
                            (Priority {r.priority})
                          </li>
                        ))}
                    </ul>
                  )}
                </div>
              ) : null}

              <Input
                label="Amount (NGN)"
                placeholder="e.g. 500000"
                value={payinNaira}
                onChange={(e) => setPayinNaira(e.target.value)}
                hint="Integer Naira/kobo up to 2 decimal places."
              />

              <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
                <Button type="submit" variant="primary" loading={payinBusy}>
                  Submit Simulated Pay-In
                </Button>
              </div>
            </form>

            {payinResult ? (
              <div className="ps-card" style={{ background: 'var(--color-blue-50)' }} aria-live="polite">
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.5rem' }}>
                  <strong>Simulated Pay-In Result</strong>
                  <StatusBadge label="Simulated (sandbox)" tone="warning" />
                </div>
                <p style={{ margin: '0 0 0.5rem' }}>
                  Status: <strong>{payinResult.status}</strong> • Allocated:{' '}
                  <strong>{formatKoboToNaira(payinResult.allocated_kobo)}</strong> • Remaining:{' '}
                  <strong>{formatKoboToNaira(payinResult.remaining_kobo)}</strong>
                </p>
                {payinRunDetail?.Allocations && payinRunDetail.Allocations.length > 0 ? (
                  <DataTable
                    caption="Simulated run per-rule breakdown"
                    rows={payinRunDetail.Allocations}
                    getRowKey={(a) => a.ID}
                    columns={[
                      { key: 'rule', header: 'Rule', render: (a) => a.RuleName },
                      { key: 'requested', header: 'Requested', render: (a) => formatKoboToNaira(a.RequestedKobo) },
                      { key: 'allocated', header: 'Allocated', render: (a) => formatKoboToNaira(a.ActualKobo) },
                      { key: 'status', header: 'Status', render: (a) => <StatusBadge label={a.Status} tone={mapStatusDisplay(a.Status).tone} /> },
                      { key: 'reason', header: 'Skipped Reason', render: (a) => a.SkipReason || '—' },
                    ]}
                  />
                ) : null}
              </div>
            ) : null}

            {ineligibleUsers.length > 0 ? (
              <div>
                <h3 style={{ margin: '0 0 0.5rem', fontSize: '0.9375rem' }}>Ineligible Users</h3>
                <ul style={{ margin: 0, paddingLeft: '1.25rem', display: 'grid', gap: '0.25rem' }}>
                  {ineligibleUsers.map((u) => (
                    <li key={u.ID} className="ps-field-hint">
                      <strong>{u.Email}</strong>: {eligibilityReason(u)}
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </section>
        ) : null}

        {tab === 'runs' ? (
          <section className="ps-card" aria-label="Past simulated pay-in runs">
            <h2 style={{ margin: '0 0 1rem', fontSize: '1.125rem' }}>Simulated Pay-In Runs</h2>
            {simRuns.length === 0 ? (
              <EmptyState title="No simulated runs yet" description="Simulated sandbox pay-ins will appear here." />
            ) : (
              <div style={{ display: 'grid', gap: '1rem' }}>
                {simRuns.map((run) => (
                  <article key={run.IncomingPayment.ID} className="ps-card" style={{ background: 'var(--color-surface-subtle)' }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '0.5rem' }}>
                      <div>
                        <strong style={{ fontFamily: 'var(--font-mono)' }}>{run.IncomingPayment.ProviderReference}</strong>{' '}
                        <StatusBadge label="Simulated (sandbox)" tone="warning" />
                      </div>
                      <span>
                        Amount: <strong>{formatKoboToNaira(run.IncomingPayment.AmountKobo)}</strong> • Allocated:{' '}
                        <strong>{formatKoboToNaira(run.IncomingPayment.AllocatedKobo)}</strong>
                      </span>
                    </div>
                    {run.Allocations && run.Allocations.length > 0 ? (
                      <ul style={{ margin: '0.5rem 0 0', paddingLeft: '1.25rem' }}>
                        {run.Allocations.map((a) => (
                          <li key={a.ID}>
                            {a.RuleName}: requested {formatKoboToNaira(a.RequestedKobo)}, actual {formatKoboToNaira(a.ActualKobo)} ({a.Status}
                            {a.SkipReason ? ` — ${a.SkipReason}` : ''})
                          </li>
                        ))}
                      </ul>
                    ) : null}
                  </article>
                ))}
              </div>
            )}
          </section>
        ) : null}

        {tab === 'kyc' ? (
          <section className="ps-card" aria-label="Pending KYC reviews">
            <h2 style={{ margin: '0 0 1rem', fontSize: '1.125rem' }}>KYC Pending Review Queue</h2>
            {pendingKyc.length === 0 ? (
              <EmptyState title="No pending KYC reviews" description="Submissions awaiting manual review will appear here." />
            ) : (
              <div style={{ display: 'grid', gap: '1rem' }}>
                {pendingKyc.map((k) => (
                  <div key={k.ID} className="ps-card" style={{ display: 'grid', gap: '0.75rem' }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', flexWrap: 'wrap', gap: '0.5rem' }}>
                      <div>
                        <strong>User ID: {k.UserID}</strong>
                        <div className="ps-field-hint">
                          {k.VerificationType.toUpperCase()} • {k.MaskedIDNumber} • {new Date(k.CreatedAt).toLocaleString()}
                        </div>
                      </div>
                      <StatusBadge label="Pending review" tone="warning" />
                    </div>
                    <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap', alignItems: 'flex-end' }}>
                      <Input
                        label="Rejection reason (required if rejecting)"
                        value={rejectReason[k.ID] ?? ''}
                        onChange={(e) => setRejectReason((prev) => ({ ...prev, [k.ID]: e.target.value }))}
                      />
                      <Button variant="primary" size="sm" loading={kycBusyId === k.ID} onClick={() => void handleApproveKyc(k.ID)}>
                        Approve
                      </Button>
                      <Button variant="danger" size="sm" loading={kycBusyId === k.ID} onClick={() => void handleRejectKyc(k.ID)}>
                        Reject
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        ) : null}

        {tab === 'reconciliation' ? (
          <section className="ps-card" aria-label="Ledger reconciliation">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem' }}>
              <h2 style={{ margin: 0, fontSize: '1.125rem' }}>Ledger Reconciliation</h2>
              <Button variant="outline" size="sm" onClick={() => void loadTabExtras('reconciliation')}>
                Run Reconciliation
              </Button>
            </div>
            {recon ? (
              <div style={{ display: 'grid', gap: '1rem' }}>
                <div className="ps-grid-4">
                  <div className="ps-card">
                    <div className="ps-field-hint">Checked Wallets</div>
                    <strong>{recon.checked_wallets}</strong>
                  </div>
                  <div className="ps-card">
                    <div className="ps-field-hint">Unbalanced Tx</div>
                    <strong>{recon.unbalanced_transactions}</strong>
                  </div>
                  <div className="ps-card">
                    <div className="ps-field-hint">Mismatches</div>
                    <strong>{recon.mismatch_count}</strong>
                  </div>
                  <div className="ps-card">
                    <div className="ps-field-hint">Last Sweep</div>
                    <strong>{recon.last_successful_sweep_at ? new Date(recon.last_successful_sweep_at).toLocaleString() : 'Never'}</strong>
                  </div>
                </div>
                {recon.findings.length === 0 ? (
                  <p className="ps-field-hint" style={{ margin: 0 }}>
                    Zero reconciliation mismatches found.
                  </p>
                ) : (
                  <DataTable
                    caption="Reconciliation findings"
                    rows={recon.findings}
                    getRowKey={(f, ) => `${f.user_id}-${f.wallet_id ?? ''}-${f.transfer_id ?? ''}-${f.field}`}
                    columns={[
                      { key: 'user', header: 'User', render: (f) => f.user_id },
                      { key: 'type', header: 'Type', render: (f) => f.wallet_type },
                      { key: 'field', header: 'Field', render: (f) => f.field },
                      { key: 'ledger', header: 'Ledger', render: (f) => formatKoboToNaira(f.ledger_kobo) },
                      { key: 'proj', header: 'Projected', render: (f) => formatKoboToNaira(f.projected_kobo) },
                      { key: 'note', header: 'Note', render: (f) => f.note || '—' },
                    ]}
                  />
                )}
              </div>
            ) : (
              <PageSkeleton />
            )}
          </section>
        ) : null}
      </div>
    </AppShell>
  )
}
