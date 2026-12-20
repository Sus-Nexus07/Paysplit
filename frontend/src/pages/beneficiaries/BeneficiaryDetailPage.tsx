import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { Beneficiary, BeneficiaryCategory, SplitRule } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { Modal } from '../../components/ui/Modal'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { formatBpsToPercent, formatKoboToNaira } from '../../lib/money'

const BENEFICIARY_CATEGORIES: BeneficiaryCategory[] = [
  'Family',
  'Personal',
  'Rent',
  'Utilities',
  'Education',
  'Bills',
  'Other',
]

export function BeneficiaryDetailPage() {
  const { id = '' } = useParams()
  const { apiClient } = useAuth()
  const { showToast } = useToast()
  const navigate = useNavigate()

  const [beneficiary, setBeneficiary] = useState<Beneficiary | null>(null)
  const [rule, setRule] = useState<SplitRule | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [editOpen, setEditOpen] = useState(false)
  const [editName, setEditName] = useState('')
  const [editCategory, setEditCategory] = useState<BeneficiaryCategory>('Family')
  const [editNarration, setEditNarration] = useState('')
  const [editError, setEditError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)

  const [deleteOpen, setDeleteOpen] = useState(false)
  const [deleteError, setDeleteError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState(false)

  const applyData = useCallback((b: Beneficiary, r: SplitRule | null) => {
    setBeneficiary(b)
    setRule(r)
    setEditName(b.name)
    setEditCategory((BENEFICIARY_CATEGORIES.includes(b.category as BeneficiaryCategory) ? b.category : 'Other') as BeneficiaryCategory)
    setEditNarration(b.narration || '')
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await apiClient.getBeneficiary(id)
      applyData(res.beneficiary, res.split_rule)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient, applyData, id])

  useEffect(() => {
    let active = true
    apiClient
      .getBeneficiary(id)
      .then((res) => {
        if (active) {
          applyData(res.beneficiary, res.split_rule)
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
  }, [apiClient, applyData, id])

  async function handleEdit(e: FormEvent) {
    e.preventDefault()
    if (!beneficiary) return
    setEditError(null)
    setSaving(true)
    try {
      const updated = await apiClient.updateBeneficiary(id, {
        name: editName.trim(),
        category: editCategory,
        bank_name: beneficiary.bank_name,
        bank_code: beneficiary.bank_code,
        account_number: beneficiary.account_number_masked,
        narration: editNarration.trim() || undefined,
      })
      applyData(updated, rule)
      setEditOpen(false)
      showToast('Beneficiary updated.', 'success')
    } catch (err) {
      setEditError(mapApiError(err).message)
    } finally {
      setSaving(false)
    }
  }

  async function handleDelete() {
    setDeleteError(null)
    setDeleting(true)
    try {
      await apiClient.deleteBeneficiary(id)
      showToast('Beneficiary deleted.', 'success')
      navigate('/beneficiaries', { replace: true })
    } catch (err) {
      setDeleteError(mapApiError(err).message)
    } finally {
      setDeleting(false)
    }
  }

  return (
    <AppShell
      title={beneficiary?.name ?? 'Beneficiary Detail'}
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Beneficiaries', to: '/beneficiaries' },
        { label: beneficiary?.name ?? 'Detail' },
      ]}
      headerActions={
        beneficiary ? (
          <>
            <Button variant="outline" onClick={() => setEditOpen(true)}>
              Edit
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
      ) : beneficiary ? (
        <div className="ps-grid-2" style={{ alignItems: 'start' }}>
          <section className="ps-card">
            <h2 style={{ margin: '0 0 1rem', fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
              Account Details
            </h2>
            <dl style={{ margin: 0, display: 'grid', gap: '0.75rem' }}>
              <div>
                <dt className="ps-field-hint">Account Number</dt>
                <dd style={{ margin: 0, fontFamily: 'var(--font-mono)', fontSize: '1.25rem', fontWeight: 700 }}>
                  {beneficiary.account_number_masked}
                </dd>
              </div>
              <div>
                <dt className="ps-field-hint">Account Name</dt>
                <dd style={{ margin: 0, fontWeight: 600, display: 'flex', gap: '0.5rem', alignItems: 'center', flexWrap: 'wrap' }}>
                  <span>{beneficiary.account_name || beneficiary.name}</span>
                  {beneficiary.name_verified === false ? (
                    <StatusBadge label="Unverified name (sandbox)" tone="warning" />
                  ) : null}
                </dd>
              </div>
              <div>
                <dt className="ps-field-hint">Bank Name</dt>
                <dd style={{ margin: 0 }}>{beneficiary.bank_name}</dd>
              </div>
              <div>
                <dt className="ps-field-hint">Category</dt>
                <dd style={{ margin: '0.25rem 0 0' }}>
                  <StatusBadge label={beneficiary.category} tone="neutral" />
                </dd>
              </div>
              <div>
                <dt className="ps-field-hint">Narration</dt>
                <dd style={{ margin: 0 }}>{beneficiary.narration || '—'}</dd>
              </div>
            </dl>
          </section>

          <section className="ps-card">
            <h2 style={{ margin: '0 0 0.75rem', fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
              Linked Split Rule
            </h2>
            {rule ? (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
                <p style={{ margin: 0 }}>
                  <strong>{rule.name}</strong> —{' '}
                  {rule.allocation_type === 'fixed' && rule.fixed_amount_kobo
                    ? formatKoboToNaira(rule.fixed_amount_kobo)
                    : rule.percentage_bps
                      ? formatBpsToPercent(rule.percentage_bps)
                      : '—'}{' '}
                  (Priority {rule.priority})
                </p>
                <div>
                  <StatusBadge
                    label={rule.status.toUpperCase()}
                    tone={rule.status === 'active' ? 'success' : rule.status === 'paused' ? 'warning' : 'neutral'}
                  />
                </div>
                <div>
                  <Link to={`/rules/${rule.id}`} className="ps-btn ps-btn-outline ps-btn-sm">
                    Reconfigure Rule
                  </Link>
                </div>
              </div>
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
                <p style={{ margin: 0, color: 'var(--color-gray-700)' }}>
                  No split rule points to this beneficiary yet.
                </p>
                <div>
                  <Link
                    to={`/rules/new?target_type=beneficiary&beneficiary_id=${encodeURIComponent(beneficiary.id)}`}
                    className="ps-btn ps-btn-primary ps-btn-sm"
                  >
                    + Create Split Rule
                  </Link>
                </div>
              </div>
            )}
          </section>
        </div>
      ) : null}

      <Modal open={editOpen} title="Edit Beneficiary" onClose={() => setEditOpen(false)}>
        <form onSubmit={handleEdit} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {editError ? (
            <div className="ps-alert ps-alert-error" role="alert">
              {editError}
            </div>
          ) : null}
          <Input label="Recipient Name" value={editName} onChange={(e) => setEditName(e.target.value)} required />
          <Select
            label="Category"
            value={editCategory}
            onChange={(e) => setEditCategory(e.target.value as BeneficiaryCategory)}
            options={BENEFICIARY_CATEGORIES.map((c) => ({ value: c, label: c }))}
          />
          <Input label="Narration" value={editNarration} onChange={(e) => setEditNarration(e.target.value)} />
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
        open={deleteOpen}
        title="Delete Beneficiary?"
        subtitle="Remove this recipient from your saved destinations."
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
              Delete beneficiary
            </Button>
          </div>
        </div>
      </Modal>
    </AppShell>
  )
}
