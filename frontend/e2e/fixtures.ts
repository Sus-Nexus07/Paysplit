export type FixtureMode = 'populated' | 'empty' | 'pending_kyc' | 'admin'

export const FAKE_SUPABASE_URL = 'https://ieigsedlivzrozurzoxn.supabase.co'
export const FAKE_SUPABASE_STORAGE_KEY = 'sb-ieigsedlivzrozurzoxn-auth-token'

export function buildFakeSupabaseSession(mode: FixtureMode) {
  const isAdmin = mode === 'admin'
  const userId = isAdmin ? '00000000-0000-0000-0000-000000000099' : '00000000-0000-0000-0000-000000000001'
  const email = isAdmin ? 'marcusvance@paysplit.app' : 'paulclarke@gmail.com'
  const fullName = isAdmin ? 'Marcus Vance' : 'Paul Clarke'
  const nowSec = Math.floor(Date.now() / 1000)

  const user = {
    id: userId,
    aud: 'authenticated',
    role: 'authenticated',
    email,
    email_confirmed_at: '2026-01-15T10:00:00Z',
    phone: '+2348031234567',
    confirmed_at: '2026-01-15T10:00:00Z',
    last_sign_in_at: '2026-12-21T09:00:00Z',
    app_metadata: { provider: 'email', providers: ['email'] },
    user_metadata: { full_name: fullName, first_name: fullName.split(' ')[0], last_name: fullName.split(' ')[1] },
    created_at: '2026-01-15T10:00:00Z',
    updated_at: '2026-12-21T09:00:00Z',
  }

  return {
    access_token: 'fake.jwt.token.for.visual.verification',
    token_type: 'bearer',
    expires_in: 36000,
    expires_at: nowSec + 36000,
    refresh_token: 'fake-refresh-token',
    user,
  }
}

export function buildFixtures(mode: FixtureMode) {
  const isEmpty = mode === 'empty'
  const isPendingKyc = mode === 'pending_kyc'
  const isAdmin = mode === 'admin'

  const userId = isAdmin ? '00000000-0000-0000-0000-000000000099' : '00000000-0000-0000-0000-000000000001'
  const kycStatus = isEmpty ? 'unverified' : isPendingKyc ? 'in_review' : 'approved'

  const profile = {
    id: userId,
    email: isAdmin ? 'marcusvance@paysplit.app' : 'paulclarke@gmail.com',
    full_name: isAdmin ? 'Marcus Vance' : 'Paul Clarke',
    phone: '+2348031234567',
    role: isAdmin ? 'admin' : 'user',
    country: 'NG',
    expected_salary_day: 25,
    kyc_status: kycStatus,
    kyc_display_status: isEmpty ? 'Not started' : isPendingKyc ? 'Pending review' : 'Approved',
    created_at: '2026-01-15T10:00:00Z',
    updated_at: '2026-12-21T09:00:00Z',
  }

  const salaryAccount =
    isEmpty || isPendingKyc
      ? null
      : {
          id: 'sa-001',
          user_id: userId,
          provider: 'monnify',
          account_number: '1029384756',
          bank_name: 'Providus Bank / PaySplit',
          bank_code: '101',
          account_name: 'Paul Clarke',
          provider_reference: 'MNFY-VA-1029384756',
          status: 'active',
          accounts: [
            {
              bank_code: '101',
              bank_name: 'Providus Bank / PaySplit',
              account_number: '1029384756',
              account_name: 'Paul Clarke',
            },
          ],
          created_at: '2026-01-16T08:00:00Z',
          updated_at: '2026-01-16T08:00:00Z',
        }

  const wallets = isEmpty
    ? []
    : [
        {
          id: 'wal-001',
          user_id: userId,
          wallet_type: 'savings',
          name: 'Dec Trip Fund',
          category: 'Travel',
          target_amount_kobo: 150000000,
          description: 'Year-end holiday savings pocket',
          currency: 'NGN',
          available_kobo: 45000000,
          reserved_kobo: 0,
          created_at: '2026-02-01T10:00:00Z',
          updated_at: '2026-12-01T10:00:00Z',
        },
        {
          id: 'wal-002',
          user_id: userId,
          wallet_type: 'savings',
          name: 'Emergency Buffer',
          category: 'Emergency',
          target_amount_kobo: 150000000,
          description: 'Rainy day reserve',
          currency: 'NGN',
          available_kobo: 112500000,
          reserved_kobo: 0,
          created_at: '2026-02-05T10:00:00Z',
          updated_at: '2026-12-01T10:00:00Z',
        },
        {
          id: 'wal-003',
          user_id: userId,
          wallet_type: 'savings',
          name: 'Wealth Pocket',
          category: 'Investment',
          target_amount_kobo: 150000000,
          description: 'Long-term treasury bills',
          currency: 'NGN',
          available_kobo: 135000000,
          reserved_kobo: 0,
          created_at: '2026-02-10T10:00:00Z',
          updated_at: '2026-12-01T10:00:00Z',
        },
      ]

  const beneficiaries = isEmpty
    ? []
    : [
        {
          id: 'ben-001',
          user_id: userId,
          name: 'Funke Adebayo',
          category: 'Family',
          bank_name: 'Zenith Bank PLC',
          bank_code: '057',
          account_number_masked: '*****4857',
          account_name: 'Funke Adebayo',
          name_verified: true,
          narration: 'Monthly family support',
          status: 'active',
          created_at: '2026-02-12T10:00:00Z',
          updated_at: '2026-12-01T10:00:00Z',
        },
        {
          id: 'ben-002',
          user_id: userId,
          name: 'Glory Adebayo',
          category: 'Education',
          bank_name: 'GTBank PLC',
          bank_code: '058',
          account_number_masked: '*****9123',
          account_name: 'Glory Adebayo',
          name_verified: true,
          narration: 'School upkeep',
          status: 'active',
          created_at: '2026-03-01T10:00:00Z',
          updated_at: '2026-12-01T10:00:00Z',
        },
      ]

  const splitRules = isEmpty
    ? []
    : [
        {
          id: 'rule-001',
          user_id: userId,
          name: "Mother's Monthly Allowance",
          target_type: 'beneficiary',
          wallet_id: null,
          beneficiary_id: 'ben-001',
          allocation_type: 'fixed',
          fixed_amount_kobo: 5000000,
          percentage_bps: null,
          priority: 1,
          status: 'active',
          created_at: '2026-02-15T12:00:00Z',
          updated_at: '2026-12-01T12:00:00Z',
        },
        {
          id: 'rule-002',
          user_id: userId,
          name: 'Emergency Buffer Split',
          target_type: 'savings',
          wallet_id: 'wal-002',
          beneficiary_id: null,
          allocation_type: 'percentage',
          fixed_amount_kobo: null,
          percentage_bps: 1500,
          priority: 2,
          status: 'active',
          created_at: '2026-02-16T12:00:00Z',
          updated_at: '2026-12-01T12:00:00Z',
        },
        {
          id: 'rule-003',
          user_id: userId,
          name: 'Dec Trip Fund',
          target_type: 'savings',
          wallet_id: 'wal-001',
          beneficiary_id: null,
          allocation_type: 'percentage',
          fixed_amount_kobo: null,
          percentage_bps: 1000,
          priority: 3,
          status: 'paused',
          created_at: '2026-02-18T12:00:00Z',
          updated_at: '2026-12-01T12:00:00Z',
        },
      ]

  const executions = isEmpty
    ? []
    : [
        {
          ID: 'cyc-001',
          UserID: userId,
          IncomingPaymentID: 'inc-001',
          IdempotencyKey: 'idem-cyc-001',
          TriggerType: 'automatic',
          Status: 'completed',
          TotalAmountKobo: 85000000,
          AllocatedKobo: 61250000,
          UnallocatedKobo: 23750000,
          CreatedAt: '2026-11-25T09:00:00Z',
          CompletedAt: '2026-11-25T09:00:05Z',
        },
        {
          ID: 'cyc-002',
          UserID: userId,
          IncomingPaymentID: 'inc-002',
          IdempotencyKey: 'idem-cyc-002',
          TriggerType: 'manual',
          Status: 'partially_completed',
          TotalAmountKobo: 12000000,
          AllocatedKobo: 5000000,
          UnallocatedKobo: 7000000,
          CreatedAt: '2026-10-25T09:00:00Z',
          CompletedAt: '2026-10-25T09:00:06Z',
        },
      ]

  const transactions = isEmpty
    ? []
    : [
        {
          id: 'tx-001',
          user_id: userId,
          pay_cycle_id: 'cyc-001',
          reference: 'PAY-20261125-9901',
          description: 'Salary deposit from Talent Nation',
          type: 'salary_in',
          status: 'completed',
          source: 'monnify',
          is_simulated: true,
          amount_kobo: 85000000,
          currency: 'NGN',
          created_at: '2026-11-25T09:00:00Z',
        },
        {
          id: 'tx-002',
          user_id: userId,
          pay_cycle_id: 'cyc-001',
          reference: 'PAY-20261125-9902',
          description: 'Emergency Buffer Wallet',
          type: 'wallet_allocation',
          status: 'completed',
          amount_kobo: 12750000,
          currency: 'NGN',
          wallet_id: 'wal-002',
          created_at: '2026-11-25T09:00:02Z',
        },
        {
          id: 'tx-003',
          user_id: userId,
          pay_cycle_id: 'cyc-001',
          reference: 'PAY-20261125-9903',
          description: 'Transfer to Funke Adebayo',
          type: 'beneficiary_transfer',
          status: 'completed',
          amount_kobo: 5000000,
          currency: 'NGN',
          beneficiary_id: 'ben-001',
          created_at: '2026-11-25T09:00:03Z',
        },
        {
          id: 'tx-004',
          user_id: userId,
          pay_cycle_id: 'cyc-002',
          reference: 'PAY-20261025-8801',
          description: 'Transfer to Glory Adebayo',
          type: 'beneficiary_transfer',
          status: 'pending',
          sub_status: 'awaiting_provider_confirmation',
          amount_kobo: 3500000,
          currency: 'NGN',
          beneficiary_id: 'ben-002',
          created_at: '2026-10-25T09:00:03Z',
        },
        {
          id: 'tx-005',
          user_id: userId,
          pay_cycle_id: 'cyc-002',
          reference: 'PAY-20261025-8802',
          description: 'Transfer to Funke Adebayo',
          type: 'beneficiary_transfer',
          status: 'failed',
          amount_kobo: 2500000,
          currency: 'NGN',
          beneficiary_id: 'ben-001',
          created_at: '2026-10-25T09:00:04Z',
        },
        // Long-list entries for pagination/scroll verification
        ...Array.from({ length: 8 }).map((_, idx) => ({
          id: `tx-10${idx}`,
          user_id: userId,
          pay_cycle_id: 'cyc-001',
          reference: `PAY-20260925-700${idx + 1}`,
          description: idx % 2 === 0 ? 'Dec Trip Fund Wallet' : 'Wealth Pocket Allocation',
          type: 'wallet_allocation',
          status: 'completed',
          amount_kobo: 8500000,
          currency: 'NGN',
          wallet_id: idx % 2 === 0 ? 'wal-001' : 'wal-003',
          created_at: `2026-09-${String(25 - idx).padStart(2, '0')}T12:00:00Z`,
        })),
      ]

  const dashboard = {
    profile,
    salary_account: salaryAccount,
    main_balance_kobo: isEmpty ? 0 : 85000000,
    main_reserved_kobo: isEmpty ? 0 : 3500000,
    period_label: 'December 2026',
    salary_received_kobo: isEmpty ? 0 : 85000000,
    simulated_salary_kobo: isEmpty ? 0 : 85000000,
    salary_source_label: 'Simulated Sandbox Pay-In',
    total_allocated_kobo: isEmpty ? 0 : 61250000,
    total_wallet_balance_kobo: isEmpty ? 0 : 292500000,
    remaining_salary_kobo: isEmpty ? 0 : 23750000,
    unallocated_salary_kobo: isEmpty ? 0 : 23750000,
    next_expected_salary_date: isEmpty ? null : '2026-12-25',
    next_expected_split_date: isEmpty ? null : '2026-12-25',
    wallets,
    recent_splits: executions,
    recent_transactions: transactions.slice(0, 5),
    setup_prompts: isEmpty
      ? ['Complete identity verification (KYC) to unlock your salary account and automated splits.']
      : [],
  }

  const notifications = isEmpty
    ? []
    : [
        {
          ID: 'notif-001',
          UserID: userId,
          Type: 'split_executed',
          Title: 'Split executed',
          Message: 'Split ₦47,500 to Emergency Buffer wallet account.',
          Channel: 'in_app',
          IsRead: false,
          EmailSent: true,
          CreatedAt: '2026-12-20T10:00:00Z',
        },
        {
          ID: 'notif-002',
          UserID: userId,
          Type: 'kyc_approved',
          Title: 'Identity verified',
          Message: 'Your KYC verification has been approved.',
          Channel: 'in_app',
          IsRead: true,
          EmailSent: true,
          CreatedAt: '2026-11-20T10:00:00Z',
        },
      ]

  const notificationPreferences = {
    UserID: userId,
    EmailEnabled: true,
    SalaryReceivedEmail: true,
    DisbursementReceiptEmail: true,
    FailedTransferEmail: true,
    MonthlySummaryEmail: true,
    InAppEnabled: true,
    UpdatedAt: '2026-12-01T10:00:00Z',
  }

  const adminUsers = [
    {
      ID: '00000000-0000-0000-0000-000000000001',
      Email: 'samuel.osie@creativelabs.io',
      FullName: 'Samuel Osie',
      Role: 'user',
      Country: 'NG',
      KYCStatus: 'approved',
      HasSalaryAccount: true,
      EligibleForPayIn: true,
      CreatedAt: '2026-02-14T10:00:00Z',
    },
    {
      ID: '00000000-0000-0000-0000-000000000002',
      Email: 'ada.okonkwo@example.com',
      FullName: 'Ada Okonkwo',
      Role: 'user',
      Country: 'NG',
      KYCStatus: 'in_review',
      HasSalaryAccount: false,
      EligibleForPayIn: false,
      CreatedAt: '2026-12-10T10:00:00Z',
    },
  ]

  return {
    profile,
    salaryAccount,
    dashboard,
    wallets,
    beneficiaries,
    splitRules,
    executions,
    transactions,
    notifications,
    notificationPreferences,
    banks: [
      { code: '057', name: 'Zenith Bank PLC' },
      { code: '058', name: 'GTBank PLC' },
      { code: '044', name: 'Access Bank PLC' },
      { code: '011', name: 'First Bank of Nigeria' },
    ],
    adminStats: {
      TotalUsers: 8,
      VerifiedUsers: 5,
      UnverifiedUsers: 3,
      TotalConfirmedSalaryKobo: 5561250000,
    },
    adminUsers,
    adminUserDetail: {
      profile: {
        ...profile,
        id: '00000000-0000-0000-0000-000000000001',
        full_name: 'Samuel Osie',
        email: 'samuel.osie@creativelabs.io',
        role: 'user',
        kyc_status: 'approved',
      },
      salary_account: salaryAccount,
      wallets,
      beneficiaries,
      split_rules: splitRules,
      executions,
    },
    adminSalaryTransactions: [
      {
        ID: 'sal-001',
        UserID: '00000000-0000-0000-0000-000000000001',
        CollectionAccountID: 'sa-001',
        Provider: 'monnify',
        ProviderReference: 'pay-sal-8374',
        AmountKobo: 85000000,
        FeeKobo: 50000,
        AllocatedKobo: 61250000,
        Currency: 'NGN',
        Status: 'completed',
        ConfirmedAt: '2026-11-25T09:00:00Z',
        CreatedAt: '2026-11-25T09:00:00Z',
      },
    ],
    adminPendingKyc: [
      {
        ID: 'kyc-pend-001',
        UserID: '00000000-0000-0000-0000-000000000002',
        Provider: 'dojah',
        VerificationType: 'BVN',
        Status: 'in_review',
        ProviderReference: 'DJH-12345',
        MaskedIDNumber: '*******4821',
        FailureReason: '',
        CreatedAt: '2026-12-10T10:00:00Z',
        UpdatedAt: '2026-12-10T10:05:00Z',
      },
    ],
    reconciliation: {
      checked_users: 8,
      checked_wallets: 14,
      unbalanced_transactions: 0,
      mismatch_count: 0,
      total_provider_fees_kobo: 50000,
      ledger_provider_fees_kobo: 50000,
      polling_interval_seconds: 300,
      last_successful_sweep_at: '2026-12-21T08:55:00Z',
      findings: [],
    },
    simulatedRuns: [],
  }
}
