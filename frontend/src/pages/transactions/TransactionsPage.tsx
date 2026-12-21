import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { Beneficiary, TransactionRecord, Wallet } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { DataTable } from '../../components/ui/DataTable'
import { EmptyState } from '../../components/ui/EmptyState'
import { Input } from '../../components/ui/Input'
import { Modal } from '../../components/ui/Modal'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { formatKoboToNaira } from '../../lib/money'
import { mapStatusDisplay } from '../../lib/status'

const PAGE_SIZE = 20

function isSimulatedTx(tx: TransactionRecord): boolean {
  return Boolean(tx.is_simulated || tx.source === 'Simulated (sandbox)' || tx.reference.startsWith('SIM-'))
}

export function TransactionsPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()

  const [rows, setRows] = useState<TransactionRecord[]>([])
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [wallets, setWallets] = useState<Wallet[]>([])
  const [beneficiaries, setBeneficiaries] = useState<Beneficiary[]>([])

  const [search, setSearch] = useState('')
  const [typeFilter, setTypeFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [walletId, setWalletId] = useState('')
  const [beneficiaryId, setBeneficiaryId] = useState('')
  const [fromDate, setFromDate] = useState('')
  const [toDate, setToDate] = useState('')

  const [selected, setSelected] = useState<TransactionRecord | null>(null)
  const [downloadingCsv, setDownloadingCsv] = useState(false)

  useEffect(() => {
    Promise.allSettled([apiClient.listWallets(), apiClient.listBeneficiaries()]).then(([wRes, bRes]) => {
      if (wRes.status === 'fulfilled') setWallets(wRes.value.wallets ?? [])
      if (bRes.status === 'fulfilled') setBeneficiaries(bRes.value.beneficiaries ?? [])
    })
  }, [apiClient])

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const fromIso = fromDate ? new Date(`${fromDate}T00:00:00Z`).toISOString() : undefined
      const toIso = toDate ? new Date(`${toDate}T23:59:59Z`).toISOString() : undefined
      const res = await apiClient.listTransactions({
        search: search.trim() || undefined,
        type: typeFilter || undefined,
        status: statusFilter || undefined,
        wallet_id: walletId || undefined,
        beneficiary_id: beneficiaryId || undefined,
        from: fromIso,
        to: toIso,
        limit: PAGE_SIZE,
        offset,
      })
      setRows(res.transactions ?? [])
      setTotal(res.total)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient, search, typeFilter, statusFilter, walletId, beneficiaryId, fromDate, toDate, offset])

  useEffect(() => {
    let active = true
    const fromIso = fromDate ? new Date(`${fromDate}T00:00:00Z`).toISOString() : undefined
    const toIso = toDate ? new Date(`${toDate}T23:59:59Z`).toISOString() : undefined
    apiClient
      .listTransactions({
        search: search.trim() || undefined,
        type: typeFilter || undefined,
        status: statusFilter || undefined,
        wallet_id: walletId || undefined,
        beneficiary_id: beneficiaryId || undefined,
        from: fromIso,
        to: toIso,
        limit: PAGE_SIZE,
        offset,
      })
      .then((res) => {
        if (active) {
          setRows(res.transactions ?? [])
          setTotal(res.total)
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
  }, [apiClient, search, typeFilter, statusFilter, walletId, beneficiaryId, fromDate, toDate, offset])

  async function handleDownloadCsv() {
    setDownloadingCsv(true)
    try {
      const fromIso = fromDate ? new Date(`${fromDate}T00:00:00Z`).toISOString() : undefined
      const toIso = toDate ? new Date(`${toDate}T23:59:59Z`).toISOString() : undefined
      const csv = await apiClient.downloadStatementCsv(fromIso, toIso)
      const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'paysplit-statement.csv'
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
      showToast('CSV statement downloaded.', 'success')
    } catch (err) {
      showToast(mapApiError(err).message, 'error')
    } finally {
      setDownloadingCsv(false)
    }
  }

  return (
    <AppShell
      title="Transactions"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Transactions' }]}
      headerActions={
        <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
          <Link to="/statement" className="ps-btn ps-btn-outline ps-btn-md">
            Printable Statement (PDF)
          </Link>
          <Button variant="primary" loading={downloadingCsv} onClick={() => void handleDownloadCsv()}>
            Export Statement CSV
          </Button>
        </div>
      }
    >
      <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
        <section className="ps-card" aria-label="Transaction filters">
          <div className="ps-grid-3">
            <Input
              label="Search by reference"
              placeholder="e.g. PAY- or SIM-"
              value={search}
              onChange={(e) => {
                setOffset(0)
                setSearch(e.target.value)
              }}
            />
            <Select
              label="Type"
              value={typeFilter}
              onChange={(e) => {
                setOffset(0)
                setTypeFilter(e.target.value)
              }}
              options={[
                { value: '', label: 'All types' },
                { value: 'salary_received', label: 'Salary received' },
                { value: 'wallet_allocation', label: 'Wallet allocation' },
                { value: 'beneficiary_transfer', label: 'Beneficiary transfer' },
                { value: 'wallet_to_main', label: 'Wallet to main' },
                { value: 'transfer_reversal', label: 'Transfer reversal' },
              ]}
            />
            <Select
              label="Status"
              value={statusFilter}
              onChange={(e) => {
                setOffset(0)
                setStatusFilter(e.target.value)
              }}
              options={[
                { value: '', label: 'All statuses' },
                { value: 'pending', label: 'Pending' },
                { value: 'success', label: 'Success' },
                { value: 'failed', label: 'Failed' },
                { value: 'retrying', label: 'Retrying' },
              ]}
            />
            <Select
              label="Wallet"
              value={walletId}
              onChange={(e) => {
                setOffset(0)
                setWalletId(e.target.value)
              }}
              options={[
                { value: '', label: 'All wallets' },
                ...wallets.map((w) => ({ value: w.id, label: w.name })),
              ]}
            />
            <Select
              label="Beneficiary"
              value={beneficiaryId}
              onChange={(e) => {
                setOffset(0)
                setBeneficiaryId(e.target.value)
              }}
              options={[
                { value: '', label: 'All beneficiaries' },
                ...beneficiaries.map((b) => ({ value: b.id, label: b.name })),
              ]}
            />
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '0.5rem' }}>
              <Input
                label="From"
                type="date"
                value={fromDate}
                onChange={(e) => {
                  setOffset(0)
                  setFromDate(e.target.value)
                }}
              />
              <Input
                label="To"
                type="date"
                value={toDate}
                onChange={(e) => {
                  setOffset(0)
                  setToDate(e.target.value)
                }}
              />
            </div>
          </div>
        </section>

        {loading ? (
          <PageSkeleton />
        ) : error ? (
          <div className="ps-alert ps-alert-error" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <span>{error}</span>
            <Button variant="outline" size="sm" onClick={() => void load()}>
              Retry
            </Button>
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            title="No matching transactions"
            description="Transactions will appear here once salary deposits or split allocations occur."
          />
        ) : (
          <section className="ps-card" style={{ padding: '1rem' }} aria-label="Transaction history">
            <DataTable
              caption="Transactions and splits history"
              rows={rows}
              getRowKey={(r) => r.id}
              columns={[
                {
                  key: 'reference',
                  header: 'Reference',
                  render: (r) => (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '0.25rem' }}>
                      <span style={{ fontFamily: 'var(--font-mono)', fontSize: '0.8125rem' }}>{r.reference}</span>
                      {isSimulatedTx(r) ? <StatusBadge label="Simulated (sandbox)" tone="warning" /> : null}
                    </div>
                  ),
                },
                {
                  key: 'description',
                  header: 'Description',
                  render: (r) => r.description || r.type,
                },
                {
                  key: 'date',
                  header: 'Date',
                  render: (r) => new Date(r.created_at).toLocaleString(),
                },
                {
                  key: 'status',
                  header: 'Status',
                  render: (r) => {
                    const disp = mapStatusDisplay(r.status, r.sub_status)
                    return <StatusBadge label={disp.label} tone={disp.tone} />
                  },
                },
                {
                  key: 'amount',
                  header: 'Amount',
                  render: (r) => <strong>{formatKoboToNaira(r.amount_kobo)}</strong>,
                },
                {
                  key: 'actions',
                  header: 'Details',
                  render: (r) => (
                    <div style={{ display: 'flex', gap: '0.5rem', justifyContent: 'flex-end' }}>
                      <Button variant="outline" size="sm" onClick={() => setSelected(r)}>
                        Inspect
                      </Button>
                      <Link to={`/receipts/${r.id}`} className="ps-btn ps-btn-ghost ps-btn-sm">
                        Receipt
                      </Link>
                    </div>
                  ),
                },
              ]}
            />

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: '1rem', flexWrap: 'wrap', gap: '0.5rem' }}>
              <span className="ps-field-hint">
                Showing {offset + 1}–{Math.min(offset + rows.length, total)} of {total}
              </span>
              <div style={{ display: 'flex', gap: '0.5rem' }}>
                <Button variant="outline" size="sm" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>
                  Previous
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={offset + PAGE_SIZE >= total}
                  onClick={() => setOffset(offset + PAGE_SIZE)}
                >
                  Next
                </Button>
              </div>
            </div>
          </section>
        )}
      </div>

      <Modal
        open={selected !== null}
        variant="drawer"
        title="Transaction Details"
        subtitle={selected?.reference}
        onClose={() => setSelected(null)}
      >
        {selected ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            <div className="ps-card" style={{ textAlign: 'center', background: 'var(--color-surface-subtle)' }}>
              <div className="ps-field-hint">Amount</div>
              <div style={{ fontSize: '1.75rem', fontWeight: 700, color: 'var(--color-blue-850)', margin: '0.25rem 0' }}>
                {formatKoboToNaira(selected.amount_kobo)}
              </div>
              <div style={{ display: 'flex', justifyContent: 'center', gap: '0.5rem', flexWrap: 'wrap' }}>
                {(() => {
                  const disp = mapStatusDisplay(selected.status, selected.sub_status)
                  return <StatusBadge label={disp.label} tone={disp.tone} />
                })()}
                {isSimulatedTx(selected) ? <StatusBadge label="Simulated (sandbox)" tone="warning" /> : null}
              </div>
            </div>

            <dl style={{ margin: 0, display: 'grid', gap: '0.75rem', fontSize: '0.9375rem' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', gap: '1rem' }}>
                <dt className="ps-field-hint">Description</dt>
                <dd style={{ margin: 0, fontWeight: 600, textAlign: 'right' }}>{selected.description}</dd>
              </div>
              <div style={{ display: 'flex', justifyContent: 'space-between', gap: '1rem' }}>
                <dt className="ps-field-hint">Type</dt>
                <dd style={{ margin: 0, fontWeight: 600 }}>{selected.type}</dd>
              </div>
              <div style={{ display: 'flex', justifyContent: 'space-between', gap: '1rem' }}>
                <dt className="ps-field-hint">Timestamp</dt>
                <dd style={{ margin: 0 }}>{new Date(selected.created_at).toLocaleString()}</dd>
              </div>
              <div style={{ display: 'flex', justifyContent: 'space-between', gap: '1rem' }}>
                <dt className="ps-field-hint">Reference</dt>
                <dd style={{ margin: 0, fontFamily: 'var(--font-mono)', fontSize: '0.8125rem' }}>{selected.reference}</dd>
              </div>
            </dl>

            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem', marginTop: '0.5rem' }}>
              <Link to={`/receipts/${selected.id}`} className="ps-btn ps-btn-primary ps-btn-md">
                Open Printable Receipt
              </Link>
            </div>
          </div>
        ) : null}
      </Modal>
    </AppShell>
  )
}
