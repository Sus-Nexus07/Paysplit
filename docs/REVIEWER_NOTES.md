# PaySplit — Reviewer Notes

PaySplit automates salary splitting in NGN (integer kobo) using a double-entry PostgreSQL ledger, priority-based rules, and provider-agnostic payment and KYC adapters.

## What to Try First
1. Sign up and verify email (or sign in with a seeded account), complete onboarding profile, and inspect **Dashboard** -> **Wallets** -> **Beneficiaries** -> **Split Rules** (note 409 duplicate-destination protection and priority ordering).
2. Review **KYC Verification** (`/onboarding/kyc`) and **Salary Account** (`/onboarding/salary-account`), then test **Splits** (`/splits`) -> **Run Now** preview and confirm, plus **Transactions** (`/transactions`) -> **Receipt** (`/receipts/:id`) and CSV statement export.
3. Sign in as an admin to inspect `/admin`: user eligibility, simulated sandbox pay-in (`POST /api/v1/admin/simulate-payin`), KYC pending-review queue, and ledger reconciliation (`GET /api/v1/admin/reconciliation`).

## Test Accounts (Passwords Omitted)
- Customer account: `TODO: add seeded customer email`
- Admin account: `TODO: add seeded admin email`

## Known Limitations
- **Monnify sandbox pay-in simulator** is currently unavailable upstream (support ticket `240395`), so sandbox demos use the clearly labelled `Simulated (sandbox)` admin pay-in while the real webhook + polling credit path is verified against test doubles.
- **HePaid** console access is invitation-only; the adapter is built and tested against test doubles, not live.
- **Dojah** sandbox access may be unavailable; `ENABLE_MANUAL_KYC_REVIEW=true` provides an audited admin review fallback in sandbox mode.
- **PDF statements** are out of scope; CSV statements and printable browser receipts are provided.
