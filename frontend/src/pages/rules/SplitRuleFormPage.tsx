import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { Beneficiary, RuleAllocationType, RuleStatus, RuleTargetType, Wallet } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { AppShell } from '../../components/ui/AppShell'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { Select } from '../../components/ui/Select'
import { PageSkeleton } from '../../components/ui/Skeleton'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/toast-context'
import { MoneyParseError, parseNairaToKobo, parsePercentToBps } from '../../lib/money'

export function SplitRuleFormPage() {
  const { id } = useParams()
  const isEdit = Boolean(id)
  const [searchParams] = useSearchParams()
  const { apiClient } = useAuth()
  const { showToast } = useToast()
  const navigate = useNavigate()

  const initialTargetType = (searchParams.get('target_type') === 'beneficiary' ? 'beneficiary' : 'savings') as RuleTargetType
  const initialWalletId = searchParams.get('wallet_id') ?? ''
  const initialBeneficiaryId = searchParams.get('beneficiary_id') ?? ''

  const [wallets, setWallets] = useState<Wallet[]>([])
  const [beneficiaries, setBeneficiaries] = useState<Beneficiary[]>([])
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)

  const [name, setName] = useState('')
  const [priority, setPriority] = useState('10')
  const [targetType, setTargetType] = useState<RuleTargetType>(initialTargetType)
  const [walletId, setWalletId] = useState(initialWalletId)
  const [beneficiaryId, setBeneficiaryId] = useState(initialBeneficiaryId)
  const [allocationType, setAllocationType] = useState<RuleAllocationType>('fixed')
  const [valueInput, setValueInput] = useState('')
  const [status, setStatus] = useState<RuleStatus>('draft')

  const [submitting, setSubmitting] = useState(false)
  const [submitError, setSubmitError] = useState<{ message: string; nextStep?: string } | null>(null)

  const loadAll = useCallback(async () => {
    setLoading(true)
    setLoadError(null)
    try {
      const [wRes, bRes] = await Promise.all([apiClient.listWallets(), apiClient.listBeneficiaries()])
      setWallets(wRes.wallets.filter((w) => w.wallet_type !== 'main'))
      setBeneficiaries(bRes.beneficiaries)
      if (id) {
        const rule = await apiClient.getSplitRule(id)
        setName(rule.name)
        setPriority(String(rule.priority))
        setTargetType(rule.target_type)
        setWalletId(rule.wallet_id ?? '')
        setBeneficiaryId(rule.beneficiary_id ?? '')
        setAllocationType(rule.allocation_type)
        setStatus(rule.status)
        if (rule.allocation_type === 'fixed' && rule.fixed_amount_kobo) {
          setValueInput(String(rule.fixed_amount_kobo / 100))
        } else if (rule.allocation_type === 'percentage' && rule.percentage_bps) {
          setValueInput(String(rule.percentage_bps / 100))
        }
      }
    } catch (err) {
      setLoadError(mapApiError(err).message)
    } finally {
      setLoading(false)
    }
  }, [apiClient, id])

  useEffect(() => {
    let active = true
    Promise.all([
      apiClient.listWallets(),
      apiClient.listBeneficiaries(),
      id ? apiClient.getSplitRule(id) : Promise.resolve(null),
    ])
      .then(([wRes, bRes, rule]) => {
        if (!active) return
        setWallets(wRes.wallets.filter((w) => w.wallet_type !== 'main'))
        setBeneficiaries(bRes.beneficiaries)
        if (rule) {
          setName(rule.name)
          setPriority(String(rule.priority))
          setTargetType(rule.target_type)
          setWalletId(rule.wallet_id ?? '')
          setBeneficiaryId(rule.beneficiary_id ?? '')
          setAllocationType(rule.allocation_type)
          setStatus(rule.status)
          if (rule.allocation_type === 'fixed' && rule.fixed_amount_kobo) {
            setValueInput(String(rule.fixed_amount_kobo / 100))
          } else if (rule.allocation_type === 'percentage' && rule.percentage_bps) {
            setValueInput(String(rule.percentage_bps / 100))
          }
        }
        setLoadError(null)
      })
      .catch((err) => {
        if (active) setLoadError(mapApiError(err).message)
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [apiClient, id])

  async function handleSubmit(e: FormEvent, activateAfterSave: boolean) {
    e.preventDefault()
    setSubmitError(null)

    if (!name.trim()) {
      setSubmitError({ message: 'Rule name is required.' })
      return
    }

    const priorityNum = Number(priority)
    if (!Number.isInteger(priorityNum) || priorityNum < 1 || priorityNum > 100) {
      setSubmitError({ message: 'Priority must be an integer between 1 and 100.' })
      return
    }

    if (targetType === 'savings' && !walletId) {
      setSubmitError({ message: 'Select a destination wallet.' })
      return
    }
    if (targetType === 'beneficiary' && !beneficiaryId) {
      setSubmitError({ message: 'Select a destination beneficiary.' })
      return
    }

    let fixedKobo: number | undefined
    let percentageBps: number | undefined
    try {
      if (allocationType === 'fixed') {
        fixedKobo = parseNairaToKobo(valueInput)
        if (fixedKobo <= 0) {
          setSubmitError({ message: 'Fixed amount must be greater than ₦0.00.' })
          return
        }
      } else {
        percentageBps = parsePercentToBps(valueInput)
      }
    } catch (err) {
      setSubmitError({ message: err instanceof MoneyParseError ? err.message : 'Enter a valid allocation value.' })
      return
    }

    setSubmitting(true)
    try {
      if (isEdit && id) {
        const updated = await apiClient.updateSplitRule(id, {
          name: name.trim(),
          priority: priorityNum,
          allocation_type: allocationType,
          fixed_amount_kobo: fixedKobo,
          percentage_bps: percentageBps,
        })
        if (activateAfterSave && updated.status === 'draft') {
          await apiClient.activateSplitRule(id)
          showToast('Split rule updated and activated.', 'success')
        } else {
          showToast('Split rule updated.', 'success')
        }
        navigate('/rules', { replace: true })
      } else {
        await apiClient.createSplitRule({
          name: name.trim(),
          target_type: targetType,
          wallet_id: targetType === 'savings' ? walletId : undefined,
          beneficiary_id: targetType === 'beneficiary' ? beneficiaryId : undefined,
          allocation_type: allocationType,
          fixed_amount_kobo: fixedKobo,
          percentage_bps: percentageBps,
          priority: priorityNum,
          activate: activateAfterSave,
        })
        showToast(activateAfterSave ? 'Split rule created and activated.' : 'Split rule saved as draft.', 'success')
        navigate('/rules', { replace: true })
      }
    } catch (err) {
      const mapped = mapApiError(err)
      if (mapped.code === 'RULE_ALREADY_EXISTS' && mapped.existingRuleId) {
        showToast('A rule already exists for this destination. Opening existing rule.', 'info')
        navigate(`/rules/${mapped.existingRuleId}`, { replace: true })
        return
      }
      setSubmitError({ message: mapped.message, nextStep: mapped.nextStep })
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AppShell
      title={isEdit ? 'Edit Split Rule' : 'Create Split Rule'}
      breadcrumbs={[
        { label: 'Dashboard', to: '/dashboard' },
        { label: 'Split Rules', to: '/rules' },
        { label: isEdit ? 'Edit' : 'New' },
      ]}
    >
      {loading ? (
        <PageSkeleton />
      ) : loadError ? (
        <div className="ps-alert ps-alert-error" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <span>{loadError}</span>
          <Button variant="outline" size="sm" onClick={() => void loadAll()}>
            Retry
          </Button>
        </div>
      ) : (
        <div className="ps-card" style={{ maxWidth: '640px' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '1rem' }}>
            <h2 style={{ margin: 0, fontSize: '1.125rem', color: 'var(--color-blue-850)' }}>
              {isEdit ? 'Review & Update Rule' : 'Configure Automatic Distribution'}
            </h2>
            {isEdit ? (
              <StatusBadge
                label={status.toUpperCase()}
                tone={status === 'active' ? 'success' : status === 'paused' ? 'warning' : 'neutral'}
              />
            ) : null}
          </div>

          <form onSubmit={(e) => void handleSubmit(e, false)} style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
            {submitError ? (
              <div className="ps-alert ps-alert-error" role="alert" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '0.5rem' }}>
                <span>{submitError.message}</span>
                {submitError.nextStep ? (
                  <Link to={submitError.nextStep} className="ps-btn ps-btn-primary ps-btn-sm">
                    Complete KYC
                  </Link>
                ) : null}
              </div>
            ) : null}

            <div className="ps-grid-2">
              <Input
                label="Rule Name"
                placeholder="e.g. Monthly Rent Reserve"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
              />
              <Input
                label="Priority (1 = highest)"
                type="number"
                min={1}
                max={100}
                value={priority}
                onChange={(e) => setPriority(e.target.value)}
                required
              />
            </div>

            {!isEdit ? (
              <>
                <Select
                  label="Destination Type"
                  value={targetType}
                  onChange={(e) => setTargetType(e.target.value as RuleTargetType)}
                  options={[
                    { value: 'savings', label: 'Move to Wallet (Internal savings)' },
                    { value: 'beneficiary', label: 'Send to Beneficiary (External bank payout)' },
                  ]}
                />

                {targetType === 'savings' ? (
                  <Select
                    label="Select Wallet"
                    value={walletId}
                    onChange={(e) => setWalletId(e.target.value)}
                    placeholderOption="Choose a wallet"
                    options={wallets.map((w) => ({ value: w.id, label: `${w.name} (${w.category})` }))}
                    required
                  />
                ) : (
                  <Select
                    label="Select Beneficiary"
                    value={beneficiaryId}
                    onChange={(e) => setBeneficiaryId(e.target.value)}
                    placeholderOption="Choose a beneficiary"
                    options={beneficiaries.map((b) => ({
                      value: b.id,
                      label: `${b.name} — ${b.bank_name} (${b.account_number_masked})`,
                    }))}
                    required
                  />
                )}
              </>
            ) : null}

            <Select
              label="Allocation Method"
              value={allocationType}
              onChange={(e) => setAllocationType(e.target.value as RuleAllocationType)}
              options={[
                { value: 'fixed', label: 'Fixed Amount (₦)' },
                { value: 'percentage', label: 'Percentage (%)' },
              ]}
            />

            <Input
              label={allocationType === 'fixed' ? 'Fixed Amount (₦)' : 'Percentage (%)'}
              inputMode="decimal"
              placeholder={allocationType === 'fixed' ? 'e.g. 50000' : 'e.g. 15'}
              value={valueInput}
              onChange={(e) => setValueInput(e.target.value)}
              hint={
                allocationType === 'fixed'
                  ? 'Enter Naira amount (up to 2 decimal places).'
                  : 'Enter percentage between 0.01 and 100.'
              }
              required
            />

            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '0.75rem', flexWrap: 'wrap' }}>
              <Link to="/rules" className="ps-btn ps-btn-outline ps-btn-md">
                Cancel
              </Link>
              <Button type="submit" variant="outline" loading={submitting}>
                {isEdit ? 'Save changes' : 'Save as Draft'}
              </Button>
              {!isEdit || status === 'draft' ? (
                <Button type="button" loading={submitting} onClick={(e) => void handleSubmit(e, true)}>
                  {isEdit ? 'Save & Activate' : 'Create & Activate'}
                </Button>
              ) : null}
            </div>
          </form>
        </div>
      )}
    </AppShell>
  )
}
