import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { MeResponse, TransactionRecord } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { formatKoboToNaira } from '../../lib/money'

export function StatementPage() {
  const { apiClient } = useAuth()
  const [me, setMe] = useState<MeResponse | null>(null)
  const [rows, setRows] = useState<TransactionRecord[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let active = true
    Promise.all([apiClient.getMe(), apiClient.listTransactions({ limit: 100, offset: 0 })])
      .then(([meRes, txRes]) => {
        if (!active) return
        setMe(meRes)
        setRows(txRes.transactions ?? [])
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

  const totalCredits = rows
    .filter((r) => r.type === 'salary_in' || r.type === 'salary_received' || r.type === 'transfer_reversal')
    .reduce((acc, r) => acc + r.amount_kobo, 0)
  const totalDebits = rows
    .filter((r) => r.type === 'beneficiary_transfer' || r.type === 'wallet_allocation')
    .reduce((acc, r) => acc + r.amount_kobo, 0)

  return (
    <AppShell
      title="Account Statement"
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Transactions', to: '/transactions' },
        { label: 'Statement' },
      ]}
      headerActions={
        <div className="no-print" style={{ display: 'flex', gap: '0.5rem' }}>
          <Button variant="primary" onClick={() => window.print()}>
            Print / Save as PDF
          </Button>
          <Link to="/transactions" className="ps-btn ps-btn-outline ps-btn-md">
            Back to Transactions
          </Link>
        </div>
      }
    >
      {loading ? (
        <PageSkeleton />
      ) : error ? (
        <div role="alert" className="ps-alert ps-alert-error">
          {error}
        </div>
      ) : (
        <div className="ps-card" style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', flexWrap: 'wrap', gap: '1rem', borderBottom: '1px solid var(--color-gray-150)', paddingBottom: '1rem' }}>
            <div>
              <h2 style={{ margin: 0, fontSize: '1.25rem', color: 'var(--color-blue-850)' }}>PaySplit Account Statement</h2>
              <p className="ps-field-hint" style={{ margin: '0.25rem 0 0' }}>
                Account Holder: {me?.profile.full_name || me?.profile.email} · Generated:{' '}
                {new Date().toLocaleString('en-NG', { timeZone: 'Africa/Lagos' })} (WAT)
              </p>
              {me?.salary_account ? (
                <p className="ps-field-hint" style={{ margin: '0.15rem 0 0' }}>
                  Salary Account: {me.salary_account.bank_name} · {me.salary_account.account_number}
                </p>
              ) : null}
            </div>
            <div style={{ textAlign: 'right' }}>
              <div className="ps-field-hint">Total Inflows: <strong>{formatKoboToNaira(totalCredits)}</strong></div>
              <div className="ps-field-hint">Total Allocations &amp; Payouts: <strong>{formatKoboToNaira(totalDebits)}</strong></div>
              <div className="ps-field-hint">Entries: <strong>{rows.length}</strong></div>
            </div>
          </div>

          <table className="ps-table">
            <thead>
              <tr>
                <th>Date (WAT)</th>
                <th>Reference</th>
                <th>Description</th>
                <th>Type</th>
                <th>Status</th>
                <th style={{ textAlign: 'right' }}>Amount</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((tx) => (
                <tr key={tx.id}>
                  <td>{new Date(tx.created_at).toLocaleDateString('en-NG', { timeZone: 'Africa/Lagos' })}</td>
                  <td style={{ fontFamily: 'var(--font-mono)', fontSize: '0.8125rem' }}>{tx.reference}</td>
                  <td>{tx.description || tx.type}</td>
                  <td>{tx.type}</td>
                  <td>{tx.status}</td>
                  <td style={{ textAlign: 'right', fontWeight: 600 }}>{formatKoboToNaira(tx.amount_kobo)}</td>
                </tr>
              ))}
            </tbody>
          </table>

          <p className="ps-field-hint" style={{ margin: 0, fontSize: '0.75rem' }}>
            Sandbox statement · All monetary values reconciled from double-entry ledger in integer kobo.
          </p>
        </div>
      )}
    </AppShell>
  )
}
