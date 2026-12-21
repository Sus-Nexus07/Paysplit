# PaySplit PRD & Scope Traceability Audit

Audit against `docs-private/prd.pdf` (Sections 7–10), `docs-private/scope.pdf` (Sections 4–6, 8–9), and `docs/openapi.yaml`.
Status key:
- **DONE**: Implemented in code and proven by automated test or rendered screenshot.
- **PARTIAL**: Implemented in part, or one aspect/channel is not configured or unverified.
- **MISSING**: Not implemented.
- **EXCLUDED-BY-PRD**: Explicitly out of scope for v1 per PRD.

## Functional Requirements (FR-01 to FR-33)

| ID | Requirement | Status | Code Location | Test / Proof | Notes |
| --- | --- | --- | --- | --- | --- |
| FR-01 | Register account & verify email | DONE | `frontend/src/pages/auth/SignUpPage.tsx`, `VerifyEmailPage.tsx`, `frontend/src/lib/password.ts` | `SignUpPage.test.tsx`, `password.test.ts` | Supabase Auth signup + email verification + duplicate-safe handling |
| FR-02 | Access dashboard & continue onboarding | DONE | `frontend/src/pages/DashboardPage.tsx`, `frontend/src/routes/guards.tsx` | `DashboardPage.test.tsx`, `guards.test.tsx`, `.shots/dashboard-empty/` | Checklist card + progress ring + clear restriction prompts |
| FR-03 | Set up profile & country | DONE | `frontend/src/pages/onboarding/OnboardingProfilePage.tsx`, `backend/internal/http/handlers.go` (`patchMyProfile`) | `formsFocus.test.tsx`, `api_test.go` | Country + phone validation + expected salary day |
| FR-04 | Regional identity verification & liveness | DONE | `frontend/src/pages/onboarding/KycStatusPage.tsx`, `backend/internal/provider/dojah/` | `KycStatusPage.test.tsx`, `kyc_dojah_test.go`, `kyc_dojah_pg_test.go` | BVN/NIN + selfie capture/upload; BVN/NIN/selfie in-memory only |
| FR-05 | Display & maintain verification status | DONE | `frontend/src/lib/status.ts`, `KycStatusPage.tsx`, `DashboardPage.tsx` | `status.test.ts`, `KycStatusPage.test.tsx`, `.shots/kyc-pending/` | Pending review (`in_review`) shown honestly, never as approved |
| FR-06 | Enforce verification & financial eligibility | DONE | `backend/internal/service/api_service.go`, `backend/internal/http/handlers.go` | `api_test.go`, `phase3d_features_test.go` | Backend enforces KYC gating before rule activation, run-now, move-to-main |
| FR-07 | Dedicated salary collection account | DONE | `frontend/src/pages/onboarding/SalaryAccountPage.tsx`, `backend/internal/provider/monnify/`, `hepaid/` | `SalaryAccountPage.test.tsx`, `monnify_integration_test.go`, `hepaid_integration_test.go` | Monnify/HePaid virtual account provisioning + copyable details |
| FR-08 | Set & manage expected salary date | DONE | `frontend/src/pages/settings/SettingsPage.tsx`, `SetupWizardModal.tsx`, `backend/internal/domain/validation.go` (`ComputeNextExpectedDate`) | `validation_test.go`, `DashboardPage.tsx`, `.shots/dashboard/` | `Africa/Lagos` timezone-aware; labelled `expected, not confirmed` |
| FR-09 | Create & manage Wallets | DONE | `frontend/src/pages/wallets/WalletsPage.tsx`, `backend/internal/http/handlers.go` | `api_test.go`, `cross_user_isolation_pg_test.go`, `.shots/wallets/` | Save or Save & Create Rule; max 1 rule per wallet |
| FR-10 | View Wallet details & activity | DONE | `frontend/src/pages/wallets/WalletDetailPage.tsx` | `.shots/wallet-detail/`, `api_test.go` | Balance, target progress, linked rule, recent activity |
| FR-11 | Move money from Wallet to salary account | DONE | `frontend/src/pages/wallets/WalletDetailPage.tsx`, `backend/internal/http/handlers.go` (`moveWalletToMain`) | `api_test.go`, `postgres_integration_test.go` | Internal ledger move; KYC-gated + idempotent |
| FR-12 | Add & manage Beneficiaries | DONE | `frontend/src/pages/beneficiaries/BeneficiariesPage.tsx`, `backend/internal/http/handlers.go` | `beneficiary_lookup_test.go`, `.shots/beneficiaries/` | Masked account numbers, bank lookup, max 1 rule per beneficiary |
| FR-13 | View Beneficiary details | DONE | `frontend/src/pages/beneficiaries/BeneficiaryDetailPage.tsx` | `.shots/beneficiary-detail/` | Category, bank, masked account, linked rule, transfer history |
| FR-14 | Create a split rule | DONE | `frontend/src/pages/rules/SplitRuleFormPage.tsx`, `backend/internal/http/handlers.go` | `SplitRuleFormPage.test.tsx`, `.shots/rules-new/` | 1 rule per destination (409 with `existing_rule_id` if duplicate) |
| FR-15 | Configure allocation & priority | DONE | `SplitRuleFormPage.tsx`, `backend/internal/domain/allocation.go` | `allocation_test.go` | Fixed kobo + percentage bps against gross salary; priority 1–10 |
| FR-16 | Review & activate a split rule | DONE | `SplitRuleFormPage.tsx`, `backend/internal/http/handlers.go` | `SplitRuleFormPage.test.tsx`, `api_test.go` | Review step before activation; KYC-gated activation |
| FR-17 | View & manage split rules | DONE | `frontend/src/pages/rules/SplitRulesPage.tsx` | `.shots/rules/`, `api_test.go` | Filter All/Active/Paused, pause/resume/edit/delete |
| FR-18 | Execute automatic & manual splits | DONE | `frontend/src/pages/splits/SplitsPage.tsx`, `backend/internal/service/paycycle_service.go` | `SplitsPage.test.tsx`, `paycycle_service_test.go`, `monnify_integration_test.go` | Webhook-triggered auto split + idempotent manual Run Now with preview |
| FR-19 | Handle insufficient funds & remaining salary | DONE | `backend/internal/domain/allocation.go`, `paycycle_service.go` | `allocation_test.go`, `paycycle_service_test.go` | Skipped rules recorded with requested/available; remainder stays in Main |
| FR-20 | View split execution history & details | DONE | `SplitsPage.tsx`, `SplitExecutionDetailPage.tsx` | `SplitsPage.test.tsx`, `.shots/splits/`, `.shots/split-detail/` | Per-rule breakdown, skip reasons, statuses |
| FR-21 | View the dashboard | DONE | `frontend/src/pages/DashboardPage.tsx`, `backend/internal/service/api_service.go` | `DashboardPage.test.tsx`, `.shots/dashboard/`, `.shots/dashboard-empty/` | Balances, expected dates, Run Now, recent activity, wallets |
| FR-22 | View transaction history | DONE | `frontend/src/pages/transactions/TransactionsPage.tsx`, `StatementPage.tsx` | `.shots/transactions/`, `phase3d_features_test.go` | Search, type/status/wallet/beneficiary/date filters, CSV + printable PDF statement |
| FR-23 | View transaction details & receipts | DONE | `frontend/src/pages/transactions/ReceiptPage.tsx`, `backend/internal/http/handlers.go` | `.shots/transactions/`, `phase3d_features_test.go` | Structured receipt + print/save PDF |
| FR-24 | Manage notification preferences | PARTIAL | `frontend/src/pages/settings/SettingsPage.tsx`, `backend/internal/provider/smtp/` | `email_async_test.go`, `smtp/notifier_test.go`, `.shots/settings/` | Email & in-app supported with mandatory vs optional copy; push/SMS not implemented for v1 |
| FR-25 | Manage profile, salary account & settings | DONE | `frontend/src/pages/settings/SettingsPage.tsx`, `SalaryAccountPage.tsx` | `.shots/settings/`, `.shots/salary-account/` | Country, phone, expected salary day, salary account copy, data export |
| FR-26 | Protect user data & enforce access controls | DONE | `backend/internal/http/middleware.go`, `backend/internal/repository/` | `auth_test.go`, `cross_user_isolation_pg_test.go` | JWT auth + ownership scoping on all owned resources |
| FR-27 | Maintain accurate double-entry ledger | DONE | `backend/internal/domain/ledger.go`, `backend/internal/repository/` | `ledger_test.go`, `postgres_integration_test.go` | Balanced debits=credits in integer kobo; reconciliation endpoint |
| FR-28 | Prevent duplicate execution & transfer failures | DONE | `backend/internal/service/paycycle_service.go`, `backend/internal/http/handlers.go` | `paycycle_service_test.go`, `monnify_integration_test.go` | Idempotency keys, webhook reconciliation, background sweeper |
| FR-29 | Authenticate & manage admin access | DONE | `frontend/src/routes/guards.tsx`, `backend/internal/http/router.go` (`RequireAdmin`) | `guards.test.tsx`, `auth_test.go` | Backend enforces `role == 'admin'` |
| FR-30 | View platform users & user details | DONE | `frontend/src/pages/admin/AdminPage.tsx`, `AdminUserDetailPage.tsx` | `.shots/admin/`, `.shots/admin-user/`, `api_test.go` | Stats, user search, eligibility indicator, user detail |
| FR-31 | View salary transactions & destination config | DONE | `AdminPage.tsx`, `AdminUserDetailPage.tsx` | `.shots/admin/`, `.shots/admin-user/` | Platform salary transactions + per-user wallets/beneficiaries/rules |
| FR-32 | Initiate & review salary pay-ins | DONE | `AdminPage.tsx`, `backend/internal/http/handlers.go` (`adminSimulatePayIn`) | `simulated_payin_test.go` | Sandbox-only admin pay-in simulator with split breakdown |
| FR-33 | Manage admin profile & settings | PARTIAL | `frontend/src/pages/settings/SettingsPage.tsx`, `AdminPage.tsx` | `.shots/settings/` | Shared settings page updates profile/phone; separate admin-only settings tab not split out |
| EXCL | Link debit card / link external bank account | EXCLUDED-BY-PRD | — | — | Excluded for v1 per PRD §9.3 (Figma p-095, p-101, p-128, p-129) |

## Scope Section 6 Cross-Cutting Requirements

| Item | Status | Code Location | Test / Proof | Notes |
| --- | --- | --- | --- | --- |
| Notifications (in-app + email) | PARTIAL | `backend/internal/provider/smtp/`, `frontend/src/pages/notifications/NotificationsPage.tsx` | `email_async_test.go`, `notifier_test.go` | Email + in-app done; push/SMS optional & not configured |
| Transactional emails | DONE | `backend/internal/provider/smtp/` | `email_async_test.go`, `smtp/notifier_test.go` | Async email dispatch for verification, salary, receipts, failures |
| Receipts & statements (CSV / PDF) | DONE | `TransactionsPage.tsx`, `StatementPage.tsx`, `ReceiptPage.tsx`, `backend/internal/http/handlers.go` | `phase3d_features_test.go`, `.shots/transactions/` | Backend streams CSV; frontend provides printable HTML statement (`@media print` Save as PDF) |
| Audit log | DONE | `backend/internal/repository/`, `backend/internal/service/api_service.go` | `postgres_integration_test.go`, `api_test.go` | Sensitive actions & admin actions audited |
| Observability (logs, Sentry, health) | DONE | `backend/internal/http/middleware.go`, `router.go`, `backend/internal/observability/sentry.go` | `router_test.go`, `api_test.go` | Structured `slog` with `request_id`, `/healthz`, `/readyz`, optional `SENTRY_DSN` hook |
| All UI states (empty/loading/error/success) | DONE | `EmptyState.tsx`, `Skeleton.tsx`, `Toast.tsx`, all pages | `DashboardPage.test.tsx`, `.shots/dashboard-empty/` | Covered across customer and admin screens |
| Accessibility (WCAG 2.2 AA) | DONE | `frontend/src/index.css`, `AppShell.tsx`, `PublicHeader.tsx` | `npm run shots` (axe-core 0 serious/critical), `formsFocus.test.tsx` | Skip link, landmarks, focus-visible, AA contrast, 44px mobile touch targets |
| Localization / currency / timezone | DONE | `frontend/src/lib/money.ts`, `DashboardPage.tsx`, `backend/internal/domain/validation.go` | `money.test.ts`, `validation_test.go` | Integer kobo, NGN formatting, `Africa/Lagos` dates |
| Rate limiting & abuse protection | DONE | `backend/internal/http/middleware.go` | `api_test.go` | Per-IP / per-user rate limiting on sensitive endpoints |
| Data & privacy (user data export) | DONE | `backend/internal/http/handlers.go` (`exportMyData`), `SettingsPage.tsx` | `docs/openapi.yaml`, `SettingsPage.tsx` | `GET /api/v1/me/export` ownership-scoped JSON export; no secrets |
| Tests & docs (OpenAPI, README) | DONE | `docs/openapi.yaml`, `docs/TRACEABILITY.md`, `backend/`, `frontend/` | `go test -race`, `vitest run`, `npm run shots` | OpenAPI synced with all endpoints |
