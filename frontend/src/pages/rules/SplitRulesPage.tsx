import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { Beneficiary, RuleStatus, SplitRule, Wallet } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { DataTable, type TableColumn } from '../../components/ui/DataTable'
import { EmptyState } from '../../components/ui/EmptyState'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { formatBpsToPercent, formatKoboToNaira } from '../../lib/money'

type StatusFilter = 'all' | RuleStatus

export function SplitRulesPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [rules, setRules] = useState<SplitRule[]>([])
  const [walletsMap, setWalletsMap] = useState<Record<string, Wallet>>({})
  const [beneficiariesMap, setBeneficiariesMap] = useState<Record<string, Beneficiary>>({})
  const [filter, setFilter] = useState<StatusFilter>('all')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [actionError, setActionError] = useState<{ message: string; nextStep?: string } | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)

  const applyAll = useCallback(
    (
      rulesRes: { split_rules: SplitRule[] },
      walletsRes: { wallets: Wallet[] },
      benRes: { beneficiaries: Beneficiary[] },
    ) => {
      setRules(rulesRes.split_rules)
      const wMap: Record<string, Wallet> = {}
      for (const w of walletsRes.wallets) wMap[w.id] = w
      setWalletsMap(wMap)
      const bMap: Record<string, Beneficiary> = {}
      for (const b of benRes.beneficiaries) bMap[b.id] = b
      setBeneficiariesMap(bMap)
    },
    [],
  )

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [rulesRes, walletsRes, benRes] = await Promise.all([
        apiClient.listSplitRules(),
        apiClient.listWallets(),
        apiClient.listBeneficiaries(),
      ])
      applyAll(rulesRes, walletsRes, benRes)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient, applyAll])

  useEffect(() => {
    let active = true
    Promise.all([apiClient.listSplitRules(), apiClient.listWallets(), apiClient.listBeneficiaries()])
      .then(([rulesRes, walletsRes, benRes]) => {
        if (active) {
          applyAll(rulesRes, walletsRes, benRes)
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
  }, [apiClient, applyAll])

  async function runAction(id: string, fn: () => Promise<SplitRule>, successMsg: string) {
    setActionError(null)
    setBusyId(id)
    try {
      const updated = await fn()
      setRules((prev) => prev.map((r) => (r.id === id ? updated : r)))
      showToast(successMsg, 'success')
    } catch (err) {
      const mapped = mapApiError(err)
      setActionError({ message: mapped.message, nextStep: mapped.nextStep })
    } finally {
      setBusyId(null)
    }
  }

  async function handleDelete(id: string) {
    setActionError(null)
    setBusyId(id)
    try {
      await apiClient.deleteSplitRule(id)
      setRules((prev) => prev.filter((r) => r.id !== id))
      showToast('Split rule deleted.', 'success')
    } catch (err) {
      const mapped = mapApiError(err)
      setActionError({ message: mapped.message, nextStep: mapped.nextStep })
    } finally {
      setBusyId(null)
    }
  }

  const filtered = filter === 'all' ? rules : rules.filter((r) => r.status === filter)

  const columns: TableColumn<SplitRule>[] = [
    {
      key: 'name',
      header: 'Rule Name',
      render: (r) => <strong style={{ color: 'var(--color-blue-850)' }}>{r.name}</strong>,
    },
    {
      key: 'destination',
      header: 'Destination',
      render: (r) => {
        if (r.target_type === 'savings') {
          const w = r.wallet_id ? walletsMap[r.wallet_id] : undefined
          return w ? `${w.name} (Wallet)` : 'Goal Wallet'
        }
        const b = r.beneficiary_id ? beneficiariesMap[r.beneficiary_id] : undefined
        return b ? `${b.name} (${b.bank_name})` : 'Beneficiary'
      },
    },
    {
      key: 'allocation',
      header: 'Allocation',
      render: (r) =>
        r.allocation_type === 'fixed' && r.fixed_amount_kobo
          ? formatKoboToNaira(r.fixed_amount_kobo)
          : r.percentage_bps
            ? formatBpsToPercent(r.percentage_bps)
            : '—',
    },
    {
      key: 'priority',
      header: 'Priority',
      render: (r) => r.priority,
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => (
        <StatusBadge
          label={r.status.toUpperCase()}
          tone={r.status === 'active' ? 'success' : r.status === 'paused' ? 'warning' : 'neutral'}
        />
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      render: (r) => (
        <div style={{ display: 'flex', gap: '0.375rem', flexWrap: 'wrap', justifyContent: 'flex-end' }}>
          <Link to={`/rules/${r.id}`} className="ps-btn ps-btn-outline ps-btn-sm">
            Edit
          </Link>
          {r.status === 'draft' ? (
            <Button
              size="sm"
              loading={busyId === r.id}
              onClick={() => void runAction(r.id, () => apiClient.activateSplitRule(r.id), 'Rule activated.')}
            >
              Activate
            </Button>
          ) : null}
          {r.status === 'active' ? (
            <Button
              variant="outline"
              size="sm"
              loading={busyId === r.id}
              onClick={() => void runAction(r.id, () => apiClient.pauseSplitRule(r.id), 'Rule paused.')}
            >
              Pause
            </Button>
          ) : null}
          {r.status === 'paused' ? (
            <Button
              size="sm"
              loading={busyId === r.id}
              onClick={() => void runAction(r.id, () => apiClient.resumeSplitRule(r.id), 'Rule resumed.')}
            >
              Resume
            </Button>
          ) : null}
          <Button
            variant="danger"
            size="sm"
            loading={busyId === r.id}
            onClick={() => void handleDelete(r.id)}
          >
            Delete
          </Button>
        </div>
      ),
    },
  ]

  return (
    <AppShell
      title="Split Rules"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Split Rules' }]}
      headerActions={
        <Link to="/rules/new" className="ps-btn ps-btn-primary ps-btn-md">
          + Add New Rule
        </Link>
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
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {actionError ? (
            <div className="ps-alert ps-alert-warning" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '0.5rem' }}>
              <span>{actionError.message}</span>
              {actionError.nextStep ? (
                <Link to={actionError.nextStep} className="ps-btn ps-btn-primary ps-btn-sm">
                  Go to KYC Verification
                </Link>
              ) : null}
            </div>
          ) : null}

          <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }} role="tablist" aria-label="Filter split rules by status">
            {(['all', 'active', 'paused', 'draft'] as StatusFilter[]).map((tab) => (
              <Button
                key={tab}
                role="tab"
                aria-selected={filter === tab}
                variant={filter === tab ? 'primary' : 'outline'}
                size="sm"
                onClick={() => setFilter(tab)}
              >
                {tab.charAt(0).toUpperCase() + tab.slice(1)}
              </Button>
            ))}
          </div>

          {filtered.length === 0 ? (
            <EmptyState
              title={filter === 'all' ? 'No split rules yet' : `No ${filter} split rules`}
              description="Create a split rule to automatically route a fixed amount or percentage of every confirmed salary deposit."
              action={
                <Link to="/rules/new" className="ps-btn ps-btn-primary ps-btn-md">
                  + Add New Rule
                </Link>
              }
            />
          ) : (
            <div className="ps-card">
              <DataTable columns={columns} rows={filtered} getRowKey={(r) => r.id} caption="Salary split rules" />
            </div>
          )}
        </div>
      )}
    </AppShell>
  )
}
