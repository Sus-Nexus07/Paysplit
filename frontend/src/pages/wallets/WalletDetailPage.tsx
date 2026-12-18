import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { SplitRule, Wallet, WalletCategory } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { Modal } from '../../components/ui/Modal'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { formatBpsToPercent, formatKoboToNaira, MoneyParseError, parseNairaToKobo } from '../../lib/money'

const WALLET_CATEGORIES: WalletCategory[] = [
  'Savings',
  'Emergency',
  'Rent',
  'Bills',
  'Education',
  'Travel',
  'Investment',
  'Other',
]

export function WalletDetailPage() {
  const { id = '' } = useParams()
  const { apiClient } = useAuth()
  const { showToast } = useToast()
  const navigate = useNavigate()

  const [wallet, setWallet] = useState<Wallet | null>(null)
  const [rule, setRule] = useState<SplitRule | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [editOpen, setEditOpen] = useState(false)
  const [editName, setEditName] = useState('')
  const [editCategory, setEditCategory] = useState<WalletCategory>('Savings')
  const [editTarget, setEditTarget] = useState('')
  const [editDescription, setEditDescription] = useState('')
  const [editError, setEditError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)

  const [moveOpen, setMoveOpen] = useState(false)
  const [moveAmount, setMoveAmount] = useState('')
  const [moveError, setMoveError] = useState<string | null>(null)
  const [moving, setMoving] = useState(false)

  const [deleteOpen, setDeleteOpen] = useState(false)
  const [deleteError, setDeleteError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState(false)

  const applyWallet = useCallback((w: Wallet, r: SplitRule | null) => {
    setWallet(w)
    setRule(r)
    setEditName(w.name)
    setEditCategory((WALLET_CATEGORIES.includes(w.category as WalletCategory) ? w.category : 'Other') as WalletCategory)
    setEditTarget(w.target_amount_kobo ? String(w.target_amount_kobo / 100) : '')
    setEditDescription(w.description || '')
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await apiClient.getWallet(id)
      applyWallet(res.wallet, res.split_rule)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient, applyWallet, id])

  useEffect(() => {
    let active = true
    apiClient
      .getWallet(id)
      .then((res) => {
        if (active) {
          applyWallet(res.wallet, res.split_rule)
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
  }, [apiClient, applyWallet, id])

  async function handleEdit(e: FormEvent) {
    e.preventDefault()
    setEditError(null)
    let targetKobo: number | null = null
    if (editTarget.trim()) {
      try {
        targetKobo = parseNairaToKobo(editTarget)
      } catch (err) {
        setEditError(err instanceof MoneyParseError ? err.message : 'Invalid target amount.')
        return
      }
    }
    setSaving(true)
    try {
      const updated = await apiClient.updateWallet(id, {
        name: editName.trim(),
        category: editCategory,
        target_amount_kobo: targetKobo,
        description: editDescription.trim() || undefined,
      })
      applyWallet(updated, rule)
      setEditOpen(false)
      showToast('Wallet updated.', 'success')
    } catch (err) {
      setEditError(mapApiError(err).message)
    } finally {
      setSaving(false)
    }
  }

  async function handleMove(e: FormEvent) {
    e.preventDefault()
    setMoveError(null)
    let amountKobo: number
    try {
      amountKobo = parseNairaToKobo(moveAmount)
    } catch (err) {
      setMoveError(err instanceof MoneyParseError ? err.message : 'Enter a valid amount.')
      return
    }
    if (amountKobo <= 0) {
      setMoveError('Amount must be greater than ₦0.00.')
      return
    }
    setMoving(true)
    try {
      await apiClient.moveWalletToMain(id, amountKobo)
      setMoveOpen(false)
      setMoveAmount('')
      showToast('Funds moved back to main salary account.', 'success')
      await load()
    } catch (err) {
      setMoveError(mapApiError(err).message)
    } finally {
      setMoving(false)
    }
  }

  async function handleDelete() {
    setDeleteError(null)
    setDeleting(true)
    try {
      await apiClient.deleteWallet(id)
      showToast('Wallet deleted.', 'success')
      navigate('/wallets', { replace: true })
    } catch (err) {
      setDeleteError(mapApiError(err).message)
    } finally {
      setDeleting(false)
    }
  }

  return (
    <AppShell
      title={wallet?.name ?? 'Wallet Detail'}
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Wallets', to: '/wallets' },
        { label: wallet?.name ?? 'Detail' },
      ]}
      headerActions={
        wallet ? (
          <>
            <Button variant="outline" onClick={() => setEditOpen(true)}>
              Edit Wallet
            </Button>
            <Button onClick={() => setMoveOpen(true)} disabled={wallet.available_kobo <= 0}>
              Move to Main
            </Button>
            <Button variant="danger" onClick={() => setDeleteOpen(true)}>
              Delete
            </Button>
          </>
        ) : null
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
      ) : wallet ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
          <section className="ps-grid-3">
            <div className="ps-card">
              <div className="ps-field-hint">Available Balance</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)', marginTop: '0.25rem' }}>
                {formatKoboToNaira(wallet.available_kobo)}
              </div>
              <div className="ps-field-hint">Available in wallet</div>
            </div>

            <div className="ps-card">
              <div className="ps-field-hint">Reserved</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)', marginTop: '0.25rem' }}>
                {formatKoboToNaira(wallet.reserved_kobo)}
              </div>
              <div className="ps-field-hint">Pending movements</div>
            </div>

            <div className="ps-card">
              <div className="ps-field-hint">Goal Target</div>
              <div style={{ fontSize: '1.5rem', fontWeight: 700, color: 'var(--color-blue-850)', marginTop: '0.25rem' }}>
                {wallet.target_amount_kobo ? formatKoboToNaira(wallet.target_amount_kobo) : 'No target'}
              </div>
              <div className="ps-field-hint">Category: {wallet.category}</div>
            </div>
          </section>

          <section className="ps-card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '1rem' }}>
              <div>
                <h2 style={{ margin: 0, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>Linked Split Rule</h2>
                {rule ? (
                  <p style={{ margin: '0.375rem 0 0', fontSize: '0.9375rem', color: 'var(--color-gray-700)' }}>
                    <strong>{rule.name}</strong> —{' '}
                    {rule.allocation_type === 'fixed' && rule.fixed_amount_kobo
                      ? formatKoboToNaira(rule.fixed_amount_kobo)
                      : rule.percentage_bps
                        ? formatBpsToPercent(rule.percentage_bps)
                        : '—'}{' '}
                    (Priority {rule.priority}){' '}
                    <StatusBadge
                      label={rule.status.toUpperCase()}
                      tone={rule.status === 'active' ? 'success' : rule.status === 'paused' ? 'warning' : 'neutral'}
                    />
                  </p>
                ) : (
                  <p style={{ margin: '0.375rem 0 0', fontSize: '0.9375rem', color: 'var(--color-gray-700)' }}>
                    No split rule points to this wallet yet.
                  </p>
                )}
              </div>
              {rule ? (
                <Link to={`/rules/${rule.id}`} className="ps-btn ps-btn-outline ps-btn-sm">
                  Reconfigure Rule
                </Link>
              ) : (
                <Link
                  to={`/rules/new?target_type=savings&wallet_id=${encodeURIComponent(wallet.id)}`}
                  className="ps-btn ps-btn-primary ps-btn-sm"
                >
                  + Create Split Rule
                </Link>
              )}
            </div>
          </section>
        </div>
      ) : null}

      <Modal open={editOpen} title="Edit Wallet" onClose={() => setEditOpen(false)}>
        <form onSubmit={handleEdit} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {editError ? (
            <div className="ps-alert ps-alert-error" role="alert">
              {editError}
            </div>
          ) : null}
          <Input label="Wallet Name" value={editName} onChange={(e) => setEditName(e.target.value)} required />
          <Select
            label="Category"
            value={editCategory}
            onChange={(e) => setEditCategory(e.target.value as WalletCategory)}
            options={WALLET_CATEGORIES.map((c) => ({ value: c, label: c }))}
          />
          <Input
            label="Target Amount (₦)"
            inputMode="decimal"
            value={editTarget}
            onChange={(e) => setEditTarget(e.target.value)}
          />
          <Input
            label="Description"
            value={editDescription}
            onChange={(e) => setEditDescription(e.target.value)}
          />
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem' }}>
            <Button variant="outline" onClick={() => setEditOpen(false)}>
              Cancel
            </Button>
            <Button type="submit" loading={saving}>
              Save changes
            </Button>
          </div>
        </form>
      </Modal>

      <Modal
        open={moveOpen}
        title="Move Funds to Main Account"
        subtitle="Transfer funds from this goal wallet back to your main salary balance."
        onClose={() => setMoveOpen(false)}
      >
        <form onSubmit={handleMove} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {moveError ? (
            <div className="ps-alert ps-alert-error" role="alert">
              {moveError}
            </div>
          ) : null}
          <Input
            label="Amount (₦)"
            inputMode="decimal"
            placeholder="e.g. 50000"
            value={moveAmount}
            onChange={(e) => setMoveAmount(e.target.value)}
            required
          />
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem' }}>
            <Button variant="outline" onClick={() => setMoveOpen(false)}>
              Cancel
            </Button>
            <Button type="submit" loading={moving}>
              Move funds
            </Button>
          </div>
        </form>
      </Modal>

      <Modal
        open={deleteOpen}
        title="Delete Wallet?"
        subtitle="Only empty wallets with zero available and reserved balances can be deleted."
        onClose={() => setDeleteOpen(false)}
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {deleteError ? (
            <div className="ps-alert ps-alert-error" role="alert">
              {deleteError}
            </div>
          ) : null}
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem' }}>
            <Button variant="outline" onClick={() => setDeleteOpen(false)}>
              Cancel
            </Button>
            <Button variant="danger" loading={deleting} onClick={() => void handleDelete()}>
              Delete wallet
            </Button>
          </div>
        </div>
      </Modal>
    </AppShell>
  )
}
