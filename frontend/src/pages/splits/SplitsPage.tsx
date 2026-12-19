import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { AllocationPlan, PayCycle, ProcessSalaryResult } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { DataTable } from '../../components/ui/DataTable'
import { EmptyState } from '../../components/ui/EmptyState'
import { Modal } from '../../components/ui/Modal'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { formatKoboToNaira } from '../../lib/money'
import { mapStatusDisplay } from '../../lib/status'

export function SplitsPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [executions, setExecutions] = useState<PayCycle[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [reviewOpen, setReviewOpen] = useState(false)
  const [previewLoading, setPreviewLoading] = useState(false)
  const [previewError, setPreviewError] = useState<string | null>(null)
  const [plan, setPlan] = useState<AllocationPlan | null>(null)
  const [confirming, setConfirming] = useState(false)
  const [result, setResult] = useState<ProcessSalaryResult | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await apiClient.listExecutions(30, 0)
      setExecutions(res.executions ?? [])
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    apiClient
      .listExecutions(30, 0)
      .then((res) => {
        if (active) {
          setExecutions(res.executions ?? [])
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

  async function openRunNowReview() {
    setReviewOpen(true)
    setPreviewLoading(true)
    setPreviewError(null)
    setPlan(null)
    setResult(null)
    try {
      const p = await apiClient.previewRunNow()
      setPlan(p)
    } catch (err) {
      setPreviewError(mapApiError(err).message)
    } finally {
      setPreviewLoading(false)
    }
  }

  async function confirmRunNow() {
    setConfirming(true)
    setPreviewError(null)
    try {
      const res = await apiClient.executeRunNow()
      setResult(res)
      showToast('Split execution submitted.', 'success')
      await load()
    } catch (err) {
      setPreviewError(mapApiError(err).message)
    } finally {
      setConfirming(false)
    }
  }

  return (
    <AppShell
      title="Split Executions"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Splits' }]}
      headerActions={
        <Button variant="primary" onClick={() => void openRunNowReview()}>
          Run Now
        </Button>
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
      ) : executions.length === 0 ? (
        <EmptyState
          title="No split executions yet"
          description="Executions run automatically when salary arrives, or manually via Run Now."
          action={
            <Button variant="primary" onClick={() => void openRunNowReview()}>
              Preview Run Now
            </Button>
          }
        />
      ) : (
        <section className="ps-card" style={{ padding: '1rem' }} aria-label="Split execution history">
          <DataTable
            caption="Split execution history"
            rows={executions}
            getRowKey={(r) => r.ID}
            columns={[
              {
                key: 'date',
                header: 'Date',
                render: (r) => new Date(r.CreatedAt).toLocaleString(),
              },
              {
                key: 'trigger',
                header: 'Trigger',
                render: (r) => r.TriggerType,
              },
              {
                key: 'status',
                header: 'Status',
                render: (r) => {
                  const disp = mapStatusDisplay(r.Status)
                  return <StatusBadge label={disp.label} tone={disp.tone} />
                },
              },
              {
                key: 'total',
                header: 'Gross',
                render: (r) => formatKoboToNaira(r.TotalAmountKobo),
              },
              {
                key: 'allocated',
                header: 'Allocated',
                render: (r) => <strong>{formatKoboToNaira(r.AllocatedKobo)}</strong>,
              },
              {
                key: 'remainder',
                header: 'Remainder',
                render: (r) => formatKoboToNaira(r.UnallocatedKobo),
              },
              {
                key: 'detail',
                header: 'Details',
                render: (r) => (
                  <Link to={`/splits/${r.ID}`} className="ps-btn ps-btn-outline ps-btn-sm">
                    View
                  </Link>
                ),
              },
            ]}
          />
        </section>
      )}

      <Modal
        open={reviewOpen}
        title={result ? 'Split Execution Result' : 'Review Run Now'}
        subtitle={
          result
            ? 'Review the outcome for each allocation below.'
            : 'Verify your expected allocations before confirming.'
        }
        onClose={() => setReviewOpen(false)}
      >
        <div aria-live="polite" style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {previewLoading ? (
            <PageSkeleton />
          ) : previewError ? (
            <div className="ps-alert ps-alert-error" role="alert">
              {previewError}
            </div>
          ) : result ? (
            <>
              <div className="ps-card" style={{ background: 'var(--color-surface-subtle)' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.5rem' }}>
                  <span>Execution Status</span>
                  <StatusBadge label={mapStatusDisplay(result.PayCycle.Status).label} tone={mapStatusDisplay(result.PayCycle.Status).tone} />
                </div>
                <div className="ps-field-hint">
                  Allocated {formatKoboToNaira(result.PayCycle.AllocatedKobo)} of {formatKoboToNaira(result.PayCycle.TotalAmountKobo)} • Remainder:{' '}
                  {formatKoboToNaira(result.PayCycle.UnallocatedKobo)}
                </div>
                {result.KYCBlockedCount > 0 ? (
                  <p style={{ margin: '0.5rem 0 0', fontSize: '0.875rem', color: 'var(--color-warning)' }}>
                    {result.KYCBlockedCount} beneficiary payout(s) skipped because KYC is not approved.
                  </p>
                ) : null}
              </div>

              {result.Plan.Allocations.length > 0 ? (
                <div>
                  <h3 style={{ margin: '0 0 0.5rem', fontSize: '0.9375rem' }}>Allocated</h3>
                  <ul style={{ margin: 0, paddingLeft: '1.25rem', display: 'grid', gap: '0.35rem' }}>
                    {result.Plan.Allocations.map((a) => (
                      <li key={a.RuleID}>
                        <strong>{a.RuleName}</strong> ({a.TargetType}): {formatKoboToNaira(a.AmountKobo)}
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}

              {result.Plan.Skipped.length > 0 ? (
                <div>
                  <h3 style={{ margin: '0 0 0.5rem', fontSize: '0.9375rem' }}>Skipped</h3>
                  <ul style={{ margin: 0, paddingLeft: '1.25rem', display: 'grid', gap: '0.35rem' }}>
                    {result.Plan.Skipped.map((s) => (
                      <li key={s.RuleID}>
                        <strong>{s.RuleName}</strong>: {formatKoboToNaira(s.RequestedKobo)} — {s.Reason}
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}

              <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem' }}>
                <Link to={`/splits/${result.PayCycle.ID}`} className="ps-btn ps-btn-outline ps-btn-md">
                  Open Execution Detail
                </Link>
                <Button variant="primary" onClick={() => setReviewOpen(false)}>
                  Done
                </Button>
              </div>
            </>
          ) : plan ? (
            <>
              <div className="ps-card" style={{ background: 'var(--color-surface-subtle)' }}>
                <div>
                  Available unallocated salary: <strong>{formatKoboToNaira(plan.GrossAmountKobo)}</strong>
                </div>
                <div className="ps-field-hint" style={{ marginTop: '0.25rem' }}>
                  Planned allocation: {formatKoboToNaira(plan.TotalAllocatedKobo)} • Remaining in Main:{' '}
                  {formatKoboToNaira(plan.UnallocatedKobo)}
                </div>
              </div>

              {plan.Allocations.length > 0 ? (
                <div>
                  <h3 style={{ margin: '0 0 0.5rem', fontSize: '0.9375rem' }}>Expected Allocations</h3>
                  <ul style={{ margin: 0, paddingLeft: '1.25rem', display: 'grid', gap: '0.35rem' }}>
                    {plan.Allocations.map((a) => (
                      <li key={a.RuleID}>
                        <strong>{a.RuleName}</strong> (Priority {a.Priority}): {formatKoboToNaira(a.AmountKobo)}
                      </li>
                    ))}
                  </ul>
                </div>
              ) : (
                <p className="ps-field-hint">No active rules can be funded with the current unallocated balance.</p>
              )}

              {plan.Skipped.length > 0 ? (
                <div>
                  <h3 style={{ margin: '0 0 0.5rem', fontSize: '0.9375rem' }}>Will Be Skipped</h3>
                  <ul style={{ margin: 0, paddingLeft: '1.25rem', display: 'grid', gap: '0.35rem' }}>
                    {plan.Skipped.map((s) => (
                      <li key={s.RuleID}>
                        <strong>{s.RuleName}</strong> ({formatKoboToNaira(s.RequestedKobo)}): {s.Reason}
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}

              <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem' }}>
                <Button variant="outline" onClick={() => setReviewOpen(false)} disabled={confirming}>
                  Cancel
                </Button>
                <Button
                  variant="primary"
                  loading={confirming}
                  disabled={plan.Allocations.length === 0}
                  onClick={() => void confirmRunNow()}
                >
                  Confirm &amp; Run Split
                </Button>
              </div>
            </>
          ) : null}
        </div>
      </Modal>
    </AppShell>
  )
}
