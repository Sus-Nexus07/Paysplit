import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { AdminSalaryTransaction, AdminUserDetail } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { DataTable } from '../../components/ui/DataTable'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { formatKoboToNaira } from '../../lib/money'
import { mapStatusDisplay } from '../../lib/status'

type DetailTab = 'profile' | 'salary-account' | 'transactions' | 'wallets' | 'beneficiaries' | 'rules' | 'executions'

export function AdminUserDetailPage() {
  const { id } = useParams<{ id: string }>()
  const { apiClient } = useAuth()

  const [detail, setDetail] = useState<AdminUserDetail | null>(null)
  const [salaryTxs, setSalaryTxs] = useState<AdminSalaryTransaction[]>([])
  const [tab, setTab] = useState<DetailTab>('profile')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!id) return
    let active = true
    Promise.all([
      apiClient.adminGetUserDetail(id),
      apiClient.adminListSalaryTransactions({ user_id: id, limit: 30, offset: 0 }),
    ])
      .then(([d, txRes]) => {
        if (!active) return
        setDetail(d)
        setSalaryTxs(txRes.salary_transactions)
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
  }, [apiClient, id])

  return (
    <AppShell
      title="User Detail"
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Admin', to: '/admin' },
        { label: detail?.profile.full_name || detail?.profile.email || 'User' },
      ]}
      headerActions={
        <Link to="/admin" className="ps-btn ps-btn-outline ps-btn-md">
          Back to Admin
        </Link>
      }
    >
      {loading ? (
        <PageSkeleton />
      ) : error ? (
        <div className="ps-alert ps-alert-error" role="alert">
          {error}
        </div>
      ) : detail ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
          <section className="ps-card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '0.5rem' }}>
              <div>
                <h2 style={{ margin: 0, fontSize: '1.25rem' }}>{detail.profile.full_name || detail.profile.email}</h2>
                <div className="ps-field-hint">
                  {detail.profile.email} • {detail.profile.country} • Joined {new Date(detail.profile.created_at).toLocaleDateString()}
                </div>
              </div>
              <StatusBadge
                label={mapStatusDisplay(detail.profile.kyc_status).label}
                tone={mapStatusDisplay(detail.profile.kyc_status).tone}
              />
            </div>
          </section>

          <section className="ps-grid-4">
            <div className="ps-card">
              <div className="ps-field-hint">Wallets</div>
              <strong>{detail.wallets.length}</strong>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Beneficiaries</div>
              <strong>{detail.beneficiaries.length}</strong>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Split Rules</div>
              <strong>{detail.split_rules.length}</strong>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Expected Salary Day</div>
              <strong>{detail.profile.expected_salary_day ? `Day ${detail.profile.expected_salary_day}` : 'Not set'}</strong>
            </div>
          </section>

          <div role="tablist" aria-label="User detail sections" style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
            {(
              [
                ['profile', 'Profile & Verification'],
                ['salary-account', 'Salary Account'],
                ['transactions', 'Transactions'],
                ['wallets', 'Wallets'],
                ['beneficiaries', 'Beneficiaries'],
                ['rules', 'Rules'],
                ['executions', 'Executions'],
              ] as const
            ).map(([k, label]) => (
              <Button key={k} role="tab" aria-selected={tab === k} variant={tab === k ? 'primary' : 'outline'} size="sm" onClick={() => setTab(k)}>
                {label}
              </Button>
            ))}
          </div>

          {tab === 'profile' ? (
            <section className="ps-card">
              <div style={{ margin: 0, display: 'grid', gap: '0.5rem' }}>
                <div><strong>Email:</strong> {detail.profile.email}</div>
                <div><strong>Phone:</strong> {detail.profile.phone || '—'}</div>
                <div><strong>Country:</strong> {detail.profile.country || '—'}</div>
                <div><strong>Role:</strong> {detail.profile.role}</div>
                <div><strong>KYC Status:</strong> {detail.profile.kyc_display_status || detail.profile.kyc_status}</div>
              </div>
            </section>
          ) : null}

          {tab === 'salary-account' ? (
            <section className="ps-card">
              {detail.salary_account ? (
                <div style={{ margin: 0, display: 'grid', gap: '0.5rem' }}>
                  <div><strong>Bank:</strong> {detail.salary_account.bank_name}</div>
                  <div><strong>Account Number:</strong> {detail.salary_account.account_number}</div>
                  <div><strong>Account Name:</strong> {detail.salary_account.account_name}</div>
                  <div><strong>Status:</strong> {detail.salary_account.status}</div>
                </div>
              ) : (
                <p className="ps-field-hint" style={{ margin: 0 }}>No salary account provisioned yet.</p>
              )}
            </section>
          ) : null}

          {tab === 'transactions' ? (
            <section className="ps-card">
              <DataTable
                caption="User salary transactions"
                rows={salaryTxs}
                getRowKey={(t) => t.ID}
                columns={[
                  {
                    key: 'ref',
                    header: 'Reference',
                    render: (t) => (
                      <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', flexWrap: 'wrap' }}>
                        <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.8125rem' }}>{t.ProviderReference}</span>
                        {t.Provider === 'monnify-sandbox-simulated' || t.ProviderReference.startsWith('SIM-') ? (
                          <StatusBadge label="Simulated (sandbox)" tone="warning" />
                        ) : null}
                      </div>
                    ),
                  },
                  { key: 'amount', header: 'Amount', render: (t) => formatKoboToNaira(t.AmountKobo) },
                  { key: 'allocated', header: 'Allocated', render: (t) => formatKoboToNaira(t.AllocatedKobo) },
                  { key: 'status', header: 'Status', render: (t) => <StatusBadge label={mapStatusDisplay(t.Status).label} tone={mapStatusDisplay(t.Status).tone} /> },
                  { key: 'date', header: 'Created', render: (t) => new Date(t.CreatedAt).toLocaleString() },
                ]}
              />
            </section>
          ) : null}

          {tab === 'wallets' ? (
            <section className="ps-card">
              <DataTable
                caption="User wallets"
                rows={detail.wallets}
                getRowKey={(w) => w.id}
                columns={[
                  { key: 'name', header: 'Wallet', render: (w) => <strong>{w.name}</strong> },
                  { key: 'type', header: 'Type', render: (w) => w.wallet_type },
                  { key: 'available', header: 'Available', render: (w) => formatKoboToNaira(w.available_kobo) },
                  { key: 'reserved', header: 'Reserved', render: (w) => formatKoboToNaira(w.reserved_kobo) },
                ]}
              />
            </section>
          ) : null}

          {tab === 'beneficiaries' ? (
            <section className="ps-card">
              <DataTable
                caption="User beneficiaries"
                rows={detail.beneficiaries}
                getRowKey={(b) => b.id}
                columns={[
                  { key: 'name', header: 'Name', render: (b) => b.name },
                  { key: 'bank', header: 'Bank', render: (b) => b.bank_name },
                  { key: 'acct', header: 'Account', render: (b) => b.account_number_masked },
                  { key: 'cat', header: 'Category', render: (b) => b.category },
                ]}
              />
            </section>
          ) : null}

          {tab === 'rules' ? (
            <section className="ps-card">
              <DataTable
                caption="User split rules"
                rows={detail.split_rules}
                getRowKey={(r) => r.id}
                columns={[
                  { key: 'name', header: 'Rule', render: (r) => r.name },
                  { key: 'target', header: 'Target', render: (r) => r.target_type },
                  {
                    key: 'value',
                    header: 'Allocation',
                    render: (r) =>
                      r.allocation_type === 'fixed'
                        ? formatKoboToNaira(r.fixed_amount_kobo ?? 0)
                        : `${((r.percentage_bps ?? 0) / 100).toFixed(2)}%`,
                  },
                  { key: 'status', header: 'Status', render: (r) => <StatusBadge label={mapStatusDisplay(r.status).label} tone={mapStatusDisplay(r.status).tone} /> },
                ]}
              />
            </section>
          ) : null}

          {tab === 'executions' ? (
            <section className="ps-card">
              <DataTable
                caption="User split executions"
                rows={detail.executions}
                getRowKey={(ex) => ex.ID}
                columns={[
                  { key: 'date', header: 'Date', render: (ex) => new Date(ex.CreatedAt).toLocaleString() },
                  { key: 'trigger', header: 'Trigger', render: (ex) => ex.TriggerType },
                  { key: 'total', header: 'Total', render: (ex) => formatKoboToNaira(ex.TotalAmountKobo) },
                  { key: 'allocated', header: 'Allocated', render: (ex) => formatKoboToNaira(ex.AllocatedKobo) },
                  { key: 'status', header: 'Status', render: (ex) => <StatusBadge label={mapStatusDisplay(ex.Status).label} tone={mapStatusDisplay(ex.Status).tone} /> },
                ]}
              />
            </section>
          ) : null}
        </div>
      ) : null}
    </AppShell>
  )
}
