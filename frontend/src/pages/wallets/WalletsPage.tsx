import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { Wallet, WalletCategory } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { EmptyState } from '../../components/ui/EmptyState'
import { Input } from '../../components/ui/Input'
import { Modal } from '../../components/ui/Modal'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { useToast } from '../../components/ui/toast-context'
import { formatKoboToNaira, MoneyParseError, parseNairaToKobo } from '../../lib/money'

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

const TINTS = [
  'var(--color-wallet-green-bg)',
  'var(--color-wallet-orange-bg)',
  'var(--color-wallet-purple-bg)',
]

export function WalletsPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()
  const navigate = useNavigate()

  const [wallets, setWallets] = useState<Wallet[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [modalOpen, setModalOpen] = useState(false)
  const [name, setName] = useState('')
  const [category, setCategory] = useState<WalletCategory>('Emergency')
  const [targetNaira, setTargetNaira] = useState('')
  const [description, setDescription] = useState('')
  const [formError, setFormError] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await apiClient.listWallets()
      setWallets((res.wallets ?? []).filter((w) => w.wallet_type !== 'main'))
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    apiClient
      .listWallets()
      .then((res) => {
        if (active) {
          setWallets((res.wallets ?? []).filter((w) => w.wallet_type !== 'main'))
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

  async function handleCreate(e: FormEvent, goToRule = false) {
    e.preventDefault()
    setFormError(null)

    if (!name.trim()) {
      setFormError('Wallet name is required.')
      return
    }

    let targetKobo: number | null = null
    if (targetNaira.trim()) {
      try {
        targetKobo = parseNairaToKobo(targetNaira)
      } catch (err) {
        setFormError(err instanceof MoneyParseError ? err.message : 'Enter a valid target amount.')
        return
      }
    }

    setCreating(true)
    try {
      const created = await apiClient.createWallet({
        name: name.trim(),
        category,
        target_amount_kobo: targetKobo,
        description: description.trim() || undefined,
      })
      setWallets((prev) => [created, ...prev])
      setModalOpen(false)
      setName('')
      setTargetNaira('')
      setDescription('')
      showToast(`Wallet "${created.name}" created.`, 'success')
      if (goToRule) {
        navigate(`/rules/new?target_type=savings&wallet_id=${encodeURIComponent(created.id)}`)
      }
    } catch (err) {
      setFormError(mapApiError(err).message)
    } finally {
      setCreating(false)
    }
  }

  return (
    <AppShell
      title="Destinations — Wallets"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Wallets' }]}
      headerActions={
        <>
          <Link to="/beneficiaries" className="ps-btn ps-btn-outline ps-btn-md">
            View Beneficiaries
          </Link>
          <Button onClick={() => setModalOpen(true)}>+ Create Wallet</Button>
        </>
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
      ) : wallets.length === 0 ? (
        <EmptyState
          title="No goal wallets yet"
          description="Create a goal wallet to automatically set aside part of your salary into dedicated savings or budget buckets."
          action={<Button onClick={() => setModalOpen(true)}>+ Create Wallet</Button>}
        />
      ) : (
        <div className="ps-grid-3">
          {wallets.map((w, idx) => {
            const target = w.target_amount_kobo ?? 0
            const pct = target > 0 ? Math.min(100, Math.floor((w.available_kobo * 100) / target)) : null
            return (
              <article
                key={w.id}
                className="ps-card"
                style={{
                  background: TINTS[idx % TINTS.length],
                  display: 'flex',
                  flexDirection: 'column',
                  gap: '1rem',
                }}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: '0.5rem' }}>
                  <div>
                    <h2 style={{ margin: 0, fontSize: '1.0625rem', color: 'var(--color-blue-850)' }}>{w.name}</h2>
                    <span className="ps-field-hint">{w.category}</span>
                  </div>
                  <div style={{ fontWeight: 700, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
                    {formatKoboToNaira(w.available_kobo)}
                  </div>
                </div>

                {pct !== null ? (
                  <div>
                    <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '0.8125rem', marginBottom: '0.25rem' }}>
                      <span>Target: {formatKoboToNaira(target)}</span>
                      <strong>{pct}%</strong>
                    </div>
                    <div
                      role="progressbar"
                      aria-valuenow={pct}
                      aria-valuemin={0}
                      aria-valuemax={100}
                      aria-label={`${w.name} goal progress`}
                      style={{
                        height: '8px',
                        borderRadius: '9999px',
                        background: 'rgba(15, 50, 74, 0.12)',
                        overflow: 'hidden',
                      }}
                    >
                      <div
                        style={{
                          width: `${pct}%`,
                          height: '100%',
                          background: 'var(--color-blue-600)',
                        }}
                      />
                    </div>
                  </div>
                ) : (
                  <div className="ps-field-hint">No target amount set</div>
                )}

                <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: 'auto' }}>
                  <Link to={`/wallets/${w.id}`} className="ps-btn ps-btn-outline ps-btn-sm">
                    View wallet →
                  </Link>
                </div>
              </article>
            )
          })}
        </div>
      )}

      <Modal
        open={modalOpen}
        title="Create New Wallet"
        subtitle="Set up a goal or budget bucket for your salary splits."
        onClose={() => setModalOpen(false)}
      >
        <form onSubmit={(e) => void handleCreate(e, false)} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {formError ? (
            <div className="ps-alert ps-alert-error" role="alert">
              {formError}
            </div>
          ) : null}

          <Input
            label="Wallet Name"
            placeholder="e.g. Emergency Buffer"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
          />

          <Select
            label="Category"
            value={category}
            onChange={(e) => setCategory(e.target.value as WalletCategory)}
            options={WALLET_CATEGORIES.map((c) => ({ value: c, label: c }))}
          />

          <Input
            label="Budget Target Amount (₦)"
            inputMode="decimal"
            placeholder="e.g. 1500000"
            value={targetNaira}
            onChange={(e) => setTargetNaira(e.target.value)}
            hint="Optional. Enter amount in Naira with up to 2 decimal places."
          />

          <Input
            label="Description (optional)"
            placeholder="Short note about this goal"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem', flexWrap: 'wrap' }}>
            <Button type="submit" variant="outline" loading={creating}>
              Save
            </Button>
            <Button type="button" loading={creating} onClick={(e) => void handleCreate(e, true)}>
              Save &amp; Create Rule
            </Button>
          </div>
        </form>
      </Modal>
    </AppShell>
  )
}
