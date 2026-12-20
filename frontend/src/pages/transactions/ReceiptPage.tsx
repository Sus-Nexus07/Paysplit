import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { TransactionReceipt } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { formatKoboToNaira } from '../../lib/money'
import { mapStatusDisplay } from '../../lib/status'

export function ReceiptPage() {
  const { id } = useParams<{ id: string }>()
  const { apiClient } = useAuth()
  const [receipt, setReceipt] = useState<TransactionReceipt | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!id) return
    let active = true
    apiClient
      .getTransactionReceipt(id)
      .then((res) => {
        if (active) setReceipt(res)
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
      title="Transaction Receipt"
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Transactions', to: '/transactions' },
        { label: 'Receipt' },
      ]}
      headerActions={
        <div className="no-print" style={{ display: 'flex', gap: '0.5rem' }}>
          <Link to="/transactions" className="ps-btn ps-btn-outline ps-btn-md">
            Back to Transactions
          </Link>
          <Button variant="primary" onClick={() => window.print()} disabled={!receipt}>
            Print Receipt
          </Button>
        </div>
      }
    >
      {loading ? (
        <PageSkeleton />
      ) : error ? (
        <div className="ps-alert ps-alert-error" role="alert">
          {error}
        </div>
      ) : receipt ? (
        <article className="ps-card" style={{ maxWidth: '640px', margin: '0 auto' }} aria-label="Printable transaction receipt">
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem', flexWrap: 'wrap', gap: '0.5rem' }}>
            <div>
              <div style={{ fontWeight: 700, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>PaySplit Receipt</div>
              <div className="ps-field-hint">{new Date(receipt.date).toLocaleString()}</div>
            </div>
            <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
              {(() => {
                const disp = mapStatusDisplay(receipt.status)
                return <StatusBadge label={disp.label} tone={disp.tone} />
              })()}
              {receipt.is_simulated ? <StatusBadge label="Simulated (sandbox)" tone="warning" /> : null}
              {receipt.unverified_name ? <StatusBadge label="Unverified name (sandbox)" tone="warning" /> : null}
            </div>
          </div>

          <div
            style={{
              padding: '1.25rem',
              borderRadius: 'var(--radius-md)',
              background: 'var(--color-surface-subtle)',
              textAlign: 'center',
              marginBottom: '1.25rem',
            }}
          >
            <div className="ps-field-hint">Amount</div>
            <div style={{ fontSize: '2rem', fontWeight: 700, color: 'var(--color-blue-850)' }}>
              {formatKoboToNaira(receipt.amount_kobo)}
            </div>
          </div>

          <dl style={{ margin: 0, display: 'grid', gap: '0.75rem' }}>
            <Row label="Reference" value={receipt.reference} mono />
            <Row label="Type" value={receipt.type} />
            <Row label="Description" value={receipt.description} />
            <Row label="Source" value={receipt.source} />
            {receipt.destination ? <Row label="Destination" value={receipt.destination} /> : null}
            {receipt.rule_name ? <Row label="Split Rule" value={receipt.rule_name} /> : null}
            {receipt.pay_cycle_id ? <Row label="Execution ID" value={receipt.pay_cycle_id} mono /> : null}
            {receipt.provider_reference ? <Row label="Provider Reference" value={receipt.provider_reference} mono /> : null}
            <Row label="Provider Fee (Org)" value={formatKoboToNaira(receipt.fee_kobo)} />
          </dl>
        </article>
      ) : null}
    </AppShell>
  )
}

function Row({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div style={{ display: 'flex', justifyContent: 'space-between', gap: '1rem', borderBottom: '1px solid var(--color-gray-100)', paddingBottom: '0.5rem' }}>
      <dt className="ps-field-hint">{label}</dt>
      <dd style={{ margin: 0, fontWeight: 600, fontFamily: mono ? 'var(--font-mono)' : undefined, textAlign: 'right' }}>{value}</dd>
    </div>
  )
}
