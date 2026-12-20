import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { BankInfo, Beneficiary, BeneficiaryCategory } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { DataTable, type TableColumn } from '../../components/ui/DataTable'
import { EmptyState } from '../../components/ui/EmptyState'
import { Input } from '../../components/ui/Input'
import { Modal } from '../../components/ui/Modal'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'

const BENEFICIARY_CATEGORIES: BeneficiaryCategory[] = [
  'Family',
  'Personal',
  'Rent',
  'Utilities',
  'Education',
  'Bills',
  'Other',
]

export function BeneficiariesPage() {
  const { apiClient } = useAuth()
  const { showToast } = useToast()
  const navigate = useNavigate()

  const [beneficiaries, setBeneficiaries] = useState<Beneficiary[]>([])
  const [banks, setBanks] = useState<BankInfo[]>([])
  const [banksNotice, setBanksNotice] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [modalOpen, setModalOpen] = useState(false)
  const [bankCode, setBankCode] = useState('')
  const [accountNumber, setAccountNumber] = useState('')
  const [resolvedName, setResolvedName] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [category, setCategory] = useState<BeneficiaryCategory>('Family')
  const [narration, setNarration] = useState('')
  const [lookingUp, setLookingUp] = useState(false)
  const [lookupError, setLookupError] = useState<string | null>(null)
  const [allowUnverifiedNames, setAllowUnverifiedNames] = useState(false)
  const [manualNameFallback, setManualNameFallback] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await apiClient.listBeneficiaries()
      setBeneficiaries(res.beneficiaries)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient])

  useEffect(() => {
    let active = true
    apiClient
      .listBeneficiaries()
      .then((res) => {
        if (active) {
          setBeneficiaries(res.beneficiaries)
          setError(null)
        }
      })
      .catch((err) => {
        if (active) setError(mapApiError(err).message)
      })
      .finally(() => {
        if (active) setLoading(false)
      })

    apiClient
      .listBanks('NGN')
      .then((res) => {
        if (active) {
          setBanks(res.banks)
          setBanksNotice(null)
        }
      })
      .catch((err) => {
        if (active) {
          setBanksNotice(mapApiError(err).message)
        }
      })

    apiClient
      .getStatus()
      .then((st) => {
        if (active) {
          setAllowUnverifiedNames(Boolean(st.mode?.allow_unverified_beneficiary_names))
        }
      })
      .catch(() => {})

    return () => {
      active = false
    }
  }, [apiClient])

  async function handleLookup() {
    setLookupError(null)
    setResolvedName('')
    setManualNameFallback(false)
    if (!bankCode) {
      setLookupError('Select a bank first.')
      return
    }
    if (!/^\d{10}$/.test(accountNumber.trim())) {
      setLookupError('Enter a valid 10-digit account number.')
      return
    }
    setLookingUp(true)
    try {
      const res = await apiClient.lookupBeneficiary(bankCode, accountNumber.trim())
      setResolvedName(res.account_name)
      if (!displayName.trim()) {
        setDisplayName(res.account_name)
      }
    } catch (err) {
      const mapped = mapApiError(err)
      if (allowUnverifiedNames && (mapped.code === 'BENEFICIARY_LOOKUP_UNAVAILABLE' || mapped.code === 'PROVIDER_NOT_CONFIGURED')) {
        setManualNameFallback(true)
        setLookupError('Account lookup is temporarily unavailable in sandbox. Enter the recipient name manually below.')
      } else {
        setLookupError(mapped.message)
      }
    } finally {
      setLookingUp(false)
    }
  }

  async function handleCreate(e: FormEvent, goToRule = false) {
    e.preventDefault()
    setFormError(null)

    const selectedBank = banks.find((b) => b.code === bankCode)
    if (!bankCode || !selectedBank) {
      setFormError('Select a bank.')
      return
    }
    if (!/^\d{10}$/.test(accountNumber.trim())) {
      setFormError('Account number must be 10 digits.')
      return
    }
    if (!displayName.trim()) {
      setFormError('Beneficiary name is required.')
      return
    }

    setCreating(true)
    try {
      const created = await apiClient.createBeneficiary({
        name: displayName.trim(),
        category,
        bank_name: selectedBank.name,
        bank_code: selectedBank.code,
        account_number: accountNumber.trim(),
        account_name: resolvedName || displayName.trim(),
        name_verified: resolvedName ? true : !manualNameFallback,
        narration: narration.trim() || undefined,
      })
      setBeneficiaries((prev) => [created, ...prev])
      setModalOpen(false)
      setBankCode('')
      setAccountNumber('')
      setResolvedName('')
      setManualNameFallback(false)
      setDisplayName('')
      setNarration('')
      showToast(`Beneficiary "${created.name}" added.`, 'success')
      if (goToRule) {
        navigate(`/rules/new?target_type=beneficiary&beneficiary_id=${encodeURIComponent(created.id)}`)
      }
    } catch (err) {
      setFormError(mapApiError(err).message)
    } finally {
      setCreating(false)
    }
  }

  const columns: TableColumn<Beneficiary>[] = [
    {
      key: 'name',
      header: 'Recipient',
      render: (b) => (
        <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', flexWrap: 'wrap' }}>
          <strong style={{ color: 'var(--color-blue-850)' }}>{b.name}</strong>
          {b.name_verified === false ? <StatusBadge label="Unverified name (sandbox)" tone="warning" /> : null}
        </div>
      ),
    },
    {
      key: 'bank',
      header: 'Bank',
      render: (b) => b.bank_name,
    },
    {
      key: 'account',
      header: 'Account Number',
      render: (b) => <span style={{ fontFamily: 'var(--font-mono)' }}>{b.account_number_masked}</span>,
    },
    {
      key: 'category',
      header: 'Category',
      render: (b) => <StatusBadge label={b.category} tone="neutral" />,
    },
    {
      key: 'action',
      header: 'Action',
      render: (b) => (
        <Link to={`/beneficiaries/${b.id}`} className="ps-btn ps-btn-outline ps-btn-sm">
          View →
        </Link>
      ),
    },
  ]

  return (
    <AppShell
      title="Destinations — Beneficiaries"
      breadcrumbs={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Beneficiaries' }]}
      headerActions={
        <>
          <Link to="/wallets" className="ps-btn ps-btn-outline ps-btn-md">
            View Wallets
          </Link>
          <Button onClick={() => setModalOpen(true)}>+ Add Beneficiary</Button>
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
      ) : beneficiaries.length === 0 ? (
        <EmptyState
          title="No beneficiaries yet"
          description="Save external bank recipients (family, landlord, utilities) to route automatic payouts from your salary."
          action={<Button onClick={() => setModalOpen(true)}>+ Add Beneficiary</Button>}
        />
      ) : (
        <div className="ps-card">
          <DataTable
            columns={columns}
            rows={beneficiaries}
            getRowKey={(b) => b.id}
            caption="Saved beneficiaries"
          />
        </div>
      )}

      <Modal
        open={modalOpen}
        title="Add Recipient / Beneficiary"
        subtitle="Verify the bank account details before saving."
        onClose={() => setModalOpen(false)}
      >
        <form onSubmit={(e) => void handleCreate(e, false)} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
          {banksNotice ? (
            <div className="ps-alert ps-alert-warning" role="status">
              {banksNotice}
            </div>
          ) : null}
          {formError ? (
            <div className="ps-alert ps-alert-error" role="alert">
              {formError}
            </div>
          ) : null}

          <Select
            label="Bank Name"
            value={bankCode}
            onChange={(e) => {
              setBankCode(e.target.value)
              setResolvedName('')
            }}
            placeholderOption="Select a bank"
            options={banks.map((b) => ({ value: b.code, label: b.name }))}
            required
          />

          <div style={{ display: 'flex', alignItems: 'flex-end', gap: '0.5rem' }}>
            <div style={{ flex: 1 }}>
              <Input
                label="Account Number (10 Digits)"
                inputMode="numeric"
                maxLength={10}
                placeholder="0123456789"
                value={accountNumber}
                onChange={(e) => {
                  setAccountNumber(e.target.value)
                  setResolvedName('')
                }}
                required
              />
            </div>
            <Button variant="outline" onClick={() => void handleLookup()} loading={lookingUp}>
              Verify
            </Button>
          </div>

          {lookupError ? (
            <div className="ps-alert ps-alert-error" role="alert">
              {lookupError}
            </div>
          ) : null}
          {resolvedName ? (
            <div className="ps-alert ps-alert-success" role="status" aria-live="polite">
              ✓ Verified account name: <strong>{resolvedName}</strong>
            </div>
          ) : null}

          <Input
            label="Recipient Name"
            placeholder="e.g. Funke Adebayo"
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            required
          />

          <Select
            label="Category"
            value={category}
            onChange={(e) => setCategory(e.target.value as BeneficiaryCategory)}
            options={BENEFICIARY_CATEGORIES.map((c) => ({ value: c, label: c }))}
          />

          <Input
            label="Payment Narration (optional)"
            placeholder="e.g. Monthly family support"
            value={narration}
            onChange={(e) => setNarration(e.target.value)}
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
