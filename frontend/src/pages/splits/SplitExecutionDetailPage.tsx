import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { PayCycle, PayCycleAllocation } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { DataTable } from '../../components/ui/DataTable'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { formatKoboToNaira } from '../../lib/money'
import { mapStatusDisplay } from '../../lib/status'

export function SplitExecutionDetailPage() {
  const { id } = useParams<{ id: string }>()
  const { apiClient } = useAuth()
  const [execution, setExecution] = useState<PayCycle | null>(null)
  const [allocations, setAllocations] = useState<PayCycleAllocation[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!id) return
    let active = true
    apiClient
      .getExecutionDetail(id)
      .then((res) => {
        if (!active) return
        setExecution(res.execution)
        setAllocations(res.allocations)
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
      title="Execution Detail"
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Splits', to: '/splits' },
        { label: id ?? 'Detail' },
      ]}
      headerActions={
        <Link to="/splits" className="ps-btn ps-btn-outline ps-btn-md">
          Back to Splits
        </Link>
      }
    >
      {loading ? (
        <PageSkeleton />
      ) : error ? (
        <div className="ps-alert ps-alert-error" role="alert">
          {error}
        </div>
      ) : execution ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
          <section className="ps-grid-4" aria-label="Execution summary">
            <div className="ps-card">
              <div className="ps-field-hint">Status</div>
              <div style={{ marginTop: '0.5rem' }}>
                <StatusBadge label={mapStatusDisplay(execution.Status).label} tone={mapStatusDisplay(execution.Status).tone} />
              </div>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Gross Amount</div>
              <div style={{ fontSize: '1.375rem', fontWeight: 700, marginTop: '0.25rem' }}>
                {formatKoboToNaira(execution.TotalAmountKobo)}
              </div>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Allocated</div>
              <div style={{ fontSize: '1.375rem', fontWeight: 700, marginTop: '0.25rem' }}>
                {formatKoboToNaira(execution.AllocatedKobo)}
              </div>
            </div>
            <div className="ps-card">
              <div className="ps-field-hint">Remainder in Main</div>
              <div style={{ fontSize: '1.375rem', fontWeight: 700, marginTop: '0.25rem' }}>
                {formatKoboToNaira(execution.UnallocatedKobo)}
              </div>
            </div>
          </section>

          <section className="ps-card" style={{ padding: '1rem' }} aria-label="Per-rule allocations">
            <DataTable
              caption="Per-rule execution breakdown"
              rows={allocations}
              getRowKey={(a) => a.ID}
              columns={[
                { key: 'rule', header: 'Rule', render: (a) => <strong>{a.RuleName}</strong> },
                { key: 'target', header: 'Target', render: (a) => a.TargetType },
                { key: 'requested', header: 'Requested', render: (a) => formatKoboToNaira(a.RequestedKobo) },
                { key: 'actual', header: 'Actual', render: (a) => <strong>{formatKoboToNaira(a.ActualKobo)}</strong> },
                {
                  key: 'status',
                  header: 'Status',
                  render: (a) => {
                    const disp = mapStatusDisplay(a.Status)
                    return <StatusBadge label={disp.label} tone={disp.tone} />
                  },
                },
                { key: 'reason', header: 'Skipped Reason', render: (a) => a.SkipReason || '—' },
              ]}
            />
          </section>
        </div>
      ) : null}
    </AppShell>
  )
}
