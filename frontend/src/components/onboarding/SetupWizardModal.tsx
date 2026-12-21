import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { mapApiError } from '../../api/errors'
import type { BeneficiaryCategory, WalletCategory } from '../../api/types'
import { useAuth } from '../../auth/auth-context'
import { Button } from '../ui/Button'
import { Input } from '../ui/Input'
import { Modal } from '../ui/Modal'
import { Select } from '../ui/Select'
import { useToast } from '../ui/toast-context'

export interface SetupWizardModalProps {
  open: boolean
  initialCountry?: string
  initialPhone?: string
  initialSalaryDay?: number | null
  onClose: () => void
  onCompleted: () => void
}

const WALLET_CATEGORIES: WalletCategory[] = ['Savings', 'Emergency', 'Rent', 'Bills', 'Education', 'Travel', 'Investment', 'Other']
const BENEFICIARY_CATEGORIES: BeneficiaryCategory[] = ['Family', 'Personal', 'Rent', 'Utilities', 'Education', 'Bills', 'Other']

export function SetupWizardModal({
  open,
  initialCountry = 'NG',
  initialPhone = '',
  initialSalaryDay,
  onClose,
  onCompleted,
}: SetupWizardModalProps) {
  const { apiClient } = useAuth()
  const { showToast } = useToast()
  const navigate = useNavigate()

  const [step, setStep] = useState<1 | 2 | 3>(1)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // Step 1: Income & Payday
  const [salaryDay, setSalaryDay] = useState(initialSalaryDay ? String(initialSalaryDay) : '25')
  const [phone, setPhone] = useState(initialPhone || '08012345678')

  // Step 2: First Wallet
  const [walletName, setWalletName] = useState('')
  const [walletCategory, setWalletCategory] = useState<WalletCategory>('Emergency')
  const [walletTarget, setWalletTarget] = useState('')

  // Step 3: First Beneficiary
  const [benName, setBenName] = useState('')
  const [benCategory, setBenCategory] = useState<BeneficiaryCategory>('Family')
  const [benBankCode, setBenBankCode] = useState('057')
  const [benAccount, setBenAccount] = useState('')

  async function saveIncomeStep(e: FormEvent) {
    e.preventDefault()
    setError(null)
    const dayNum = Number(salaryDay)
    if (!Number.isInteger(dayNum) || dayNum < 1 || dayNum > 31) {
      setError('Expected payday must be a day between 1 and 31.')
      return
    }
    setBusy(true)
    try {
      await apiClient.updateMyProfile({
        country: initialCountry || 'NG',
        phone: phone.trim() || '08012345678',
        expected_salary_day: dayNum,
      })
      showToast('Expected payday saved.', 'success')
      setStep(2)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setBusy(false)
    }
  }

  async function saveWalletStep(e: FormEvent) {
    e.preventDefault()
    setError(null)
    if (!walletName.trim()) {
      setError('Please enter a wallet name.')
      return
    }
    const targetNaira = walletTarget.trim() ? Number(walletTarget.replace(/,/g, '')) : null
    if (targetNaira !== null && (!Number.isFinite(targetNaira) || targetNaira <= 0)) {
      setError('Target amount must be a positive number.')
      return
    }
    setBusy(true)
    try {
      await apiClient.createWallet({
        name: walletName.trim(),
        category: walletCategory,
        target_amount_kobo: targetNaira ? Math.round(targetNaira * 100) : null,
      })
      showToast('First wallet created.', 'success')
      setStep(3)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setBusy(false)
    }
  }

  async function saveBeneficiaryAndCreateRule(e: FormEvent) {
    e.preventDefault()
    setError(null)
    if (!benName.trim() || !/^\d{10}$/.test(benAccount.trim())) {
      setError('Enter beneficiary name and a 10-digit account number.')
      return
    }
    setBusy(true)
    try {
      const bankMap: Record<string, string> = {
        '057': 'Zenith Bank PLC',
        '058': 'GTBank PLC',
        '044': 'Access Bank PLC',
        '011': 'First Bank of Nigeria',
      }
      const created = await apiClient.createBeneficiary({
        name: benName.trim(),
        category: benCategory,
        bank_code: benBankCode,
        bank_name: bankMap[benBankCode] || 'Zenith Bank PLC',
        account_number: benAccount.trim(),
        account_name: benName.trim(),
      })
      showToast('Beneficiary saved! Now create your first split rule.', 'success')
      onCompleted()
      onClose()
      navigate(`/rules/new?target_type=beneficiary&beneficiary_id=${encodeURIComponent(created.id)}`)
    } catch (err) {
      setError(mapApiError(err).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={open}
      title="Configure your Salary Partitions"
      subtitle="Complete these steps to set your expected payday, first wallet, beneficiary, and split rule."
      onClose={onClose}
    >
      <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem', marginTop: '0.75rem' }}>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: '0.5rem' }} aria-label="Setup steps">
          {[
            { n: 1, label: 'Income' },
            { n: 2, label: 'Wallets' },
            { n: 3, label: 'Recipients' },
          ].map((s) => (
            <div
              key={s.n}
              style={{
                padding: '0.5rem',
                borderRadius: 'var(--radius-sm)',
                textAlign: 'center',
                fontSize: '0.8125rem',
                fontWeight: step === s.n ? 700 : 500,
                background: step === s.n ? 'var(--color-blue-50)' : 'var(--color-gray-50)',
                color: step === s.n ? 'var(--color-blue-800)' : 'var(--color-gray-600)',
                border: step === s.n ? '1px solid var(--color-blue-200)' : '1px solid var(--color-gray-150)',
              }}
            >
              {s.n}. {s.label}
            </div>
          ))}
        </div>

        {error ? (
          <div role="alert" className="ps-alert ps-alert-error">
            {error}
          </div>
        ) : null}

        {step === 1 ? (
          <form onSubmit={saveIncomeStep} style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
            <Input
              label="Phone Number"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              placeholder="08012345678"
              required
            />
            <Input
              label="Expected Payday Day of Month (1-31)"
              type="number"
              min={1}
              max={31}
              value={salaryDay}
              onChange={(e) => setSalaryDay(e.target.value)}
              required
            />
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: '0.75rem', marginTop: '0.25rem' }}>
              <Button type="button" variant="outline" onClick={() => setStep(2)}>
                Skip
              </Button>
              <Button type="submit" loading={busy}>
                Next
              </Button>
            </div>
          </form>
        ) : null}

        {step === 2 ? (
          <form onSubmit={saveWalletStep} style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
            <Input
              label="Wallet Name *"
              placeholder="e.g. Emergency Buffer"
              value={walletName}
              onChange={(e) => setWalletName(e.target.value)}
              required
            />
            <Select
              label="Select Category"
              value={walletCategory}
              onChange={(e) => setWalletCategory(e.target.value as WalletCategory)}
              options={WALLET_CATEGORIES.map((c) => ({ value: c, label: c }))}
            />
            <Input
              label="Budget Target Amount (₦, optional)"
              placeholder="e.g. 1500000"
              value={walletTarget}
              onChange={(e) => setWalletTarget(e.target.value)}
            />
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: '0.75rem', marginTop: '0.25rem' }}>
              <Button type="button" variant="outline" onClick={() => setStep(1)}>
                Go Back
              </Button>
              <div style={{ display: 'flex', gap: '0.5rem' }}>
                <Button type="button" variant="ghost" onClick={() => setStep(3)}>
                  Skip
                </Button>
                <Button type="submit" loading={busy}>
                  Next
                </Button>
              </div>
            </div>
          </form>
        ) : null}

        {step === 3 ? (
          <form onSubmit={saveBeneficiaryAndCreateRule} style={{ display: 'flex', flexDirection: 'column', gap: '0.85rem' }}>
            <Input
              label="Beneficiary Name *"
              placeholder="e.g. Funke Adebayo"
              value={benName}
              onChange={(e) => setBenName(e.target.value)}
              required
            />
            <Select
              label="Bank Name *"
              value={benBankCode}
              onChange={(e) => setBenBankCode(e.target.value)}
              options={[
                { value: '057', label: 'Zenith Bank PLC' },
                { value: '058', label: 'GTBank PLC' },
                { value: '044', label: 'Access Bank PLC' },
                { value: '011', label: 'First Bank of Nigeria' },
              ]}
            />
            <div className="ps-grid-2">
              <Input
                label="Account Number (10 Digits)"
                placeholder="1234567890"
                value={benAccount}
                onChange={(e) => setBenAccount(e.target.value)}
                required
              />
              <Select
                label="Category"
                value={benCategory}
                onChange={(e) => setBenCategory(e.target.value as BeneficiaryCategory)}
                options={BENEFICIARY_CATEGORIES.map((c) => ({ value: c, label: c }))}
              />
            </div>
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: '0.75rem', marginTop: '0.25rem' }}>
              <Button type="button" variant="outline" onClick={() => setStep(2)}>
                Go Back
              </Button>
              <Button type="submit" loading={busy}>
                Save and create rule
              </Button>
            </div>
          </form>
        ) : null}
      </div>
    </Modal>
  )
}
