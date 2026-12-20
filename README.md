# PaySplit

PaySplit is a full-stack salary-splitting platform for Nigerian Naira (NGN) built with Go, PostgreSQL, React, and TypeScript. Employees receive salary into a dedicated virtual account and automatically or manually split funds across goal wallets and bank beneficiaries according to priority-ordered fixed and percentage rules, backed by an immutable double-entry ledger.

## Table of Contents

- [Architecture](#architecture)
- [Key Features](#key-features)
- [Design Decisions and Trade-offs](#design-decisions-and-trade-offs)
- [Security](#security)
- [Test Evidence](#test-evidence)
- [Getting Started](#getting-started)
- [Demo & Links](#demo--links)
- [Known Limitations and Honest Notes](#known-limitations-and-honest-notes)
- [FAQ](#faq)
- [Future Work](#future-work)
- [Author & License](#author--license)

## Architecture

```mermaid
flowchart LR
    Web["React + TypeScript SPA (Vercel / Vite)"] -->|HTTPS + ES256 JWT| API["Go API Server (net/http)"]
    API -->|pgx/v5 + ACID + Advisory Locks| DB["PostgreSQL (Supabase)"]
    API -->|Provisioning, Transfers, Polling| Pay["Payment Provider (Monnify / HePaid)"]
    API -->|BVN/NIN + Selfie in memory| KYC["KYC Provider (Dojah / Manual Queue)"]
    API -->|STARTTLS 587| Mail["SMTP Notifier"]
    Pay -->|Webhooks| API
    Cron["GitHub Actions Sweep (5m)"] -->|POST /internal/jobs/sweep| API
```

## Key Features

- **Onboarding & KYC**: Profile setup (country, phone, expected salary day), KYC verification via Dojah (BVN/NIN + selfie) or audited manual review fallback (`ENABLE_MANUAL_KYC_REVIEW=true`), and dedicated salary virtual account provisioning (`POST /api/v1/salary-account/provision`).
- **Wallets & Beneficiaries**: Main wallet plus goal wallets with move-to-main support; bank beneficiaries with bank list lookup, name enquiry, and masked account numbers (`*****1234`).
- **Priority Split Rules**: Fixed (`kobo`) and percentage (`basis points`) rules with priority `1..10`, one-rule-per-destination enforcement (`409 RULE_ALREADY_EXISTS`), draft/active/paused lifecycle, and KYC gating for external payouts.
- **Automatic & Manual Splits**: Automatic splitting on confirmed incoming salary credits, plus **Run Now** preview (`GET /api/v1/splits/run-now/preview`) and idempotent execution (`POST /api/v1/splits/run-now`).
- **Transactions, Receipts & Statements**: Filterable/searchable transaction history, printable transaction receipts (`GET /api/v1/transactions/{id}/receipt`, `/receipts/:id`), and formula-injection-safe CSV statements (`GET /api/v1/statements?format=csv`).
- **Notifications**: In-app notification bell with unread count, mark-read, notification preferences, and deduped HTML-escaped SMTP emails.
- **Admin Console & Reconciliation**: User directory and detail tabs, sandbox simulated pay-in (`POST /api/v1/admin/simulate-payin`), manual KYC approval/rejection queue, and ledger-to-projection reconciliation (`GET /api/v1/admin/reconciliation`).

## Design Decisions and Trade-offs

- **Integer kobo and basis points**: All monetary values are stored and computed in `int64` kobo (`100` kobo = `1` NGN) and percentages in basis points (`10000` bps = `100%`) with deterministic floor rounding. No floating-point money math exists on backend or frontend.
- **Double-entry ledger with derived reconciliation**: Every credit, allocation, reversal, and provider fee posts balanced debit/credit entries to `ledger_entries` (enforced immutable via SQL triggers in `backend/migrations/003_ledger_immutability.sql`). Wallet balances are cached projections verified by `GET /api/v1/admin/reconciliation`.
- **Idempotency at every layer**: HTTP writes (`POST /api/v1/splits/run-now`, `POST /api/v1/wallets/{id}/move-to-main`, `POST /api/v1/admin/simulate-payin`) persist `(user_id, endpoint, key)` + SHA-256 request hash in PostgreSQL, returning `409`/`422` on body mismatch, backed by unique constraints on `pay_cycles`, `incoming_payments`, and `webhook_events`.
- **Webhooks plus polling fallback**: Monnify sandbox sends unsigned webhooks. In `MONNIFY_ENV=sandbox`, `POST /webhooks/monnify` treats payloads strictly as hints and verifies every transaction/transfer via Monnify's API before acting; `live` mode enforces HMAC-SHA512 (`monnify-signature`). The sweeper (`POST /internal/jobs/sweep` and `cmd/sweep`) also polls credits and stuck transfers directly.
- **Provider-agnostic ports & region router**: Domain and service packages import no provider packages; `PAYMENT_PROVIDER=monnify|hepaid` selects the payment adapter and a country region router selects KYC verification.
- **In-memory PII handling**: BVN, NIN, and selfie payloads are validated and forwarded to the provider strictly in memory—never persisted, logged, or placed in audit metadata or error messages.
- **ES256 JWKS-only authentication**: Access tokens are verified exclusively against `SUPABASE_URL/auth/v1/.well-known/jwks.json` using pinned `ES256`, `kid`, `iss`, `aud`, `exp`/`nbf`, and UUID `sub`, failing closed when keys are unavailable.
- **Per-rule skip semantics**: If remaining funds cannot cover a rule's full requested amount, that rule is skipped with a recorded reason and lower-priority rules continue evaluating against remaining funds.

## Security

- **Secrets & PII**: Fail-fast production config validation; no secret defaults; BVN/NIN/selfie and OTPs never logged or stored.
- **Access Control & Audit**: Every user query is scoped by authenticated `user_id`; admin routes enforce admin role and append immutable rows to `audit_logs`.
- **HTTP Hardening**: Strict CORS origin allowlist (wildcards rejected), security headers (`X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`, `X-Frame-Options: DENY`, CSP in `frontend/vercel.json`), trusted-proxy-aware IP + user rate limiting, CSV cell neutralization (`=`, `+`, `-`, `@`, tab, CR), and HTML-escaped SMTP templates.
- **Vulnerability Checks**: `govulncheck ./...` (backend) and `npm audit --omit=dev` (frontend) both report 0 vulnerabilities.

## Test Evidence

- **Backend (`cd backend && go test -race -count=1 ./...`)**: All 12 Go packages pass, including 14 end-to-end `TestPG_*` PostgreSQL integration suites, `TestPostgresStore_*` concurrency/idempotency tests, `TestApply_*`, and `TestHarness_AppliesAllMigrations` (all 11 migrations in `backend/migrations/`).
- **Frontend (`cd frontend && npm run lint && npm run build && npm test`)**: ESLint, `tsc -b && vite build`, and all 9 Vitest suites (21 tests: money math, API error mapping, password rules, status mapping, route/admin guards, sign-up validation, KYC flow, 409 rule redirect, and Run Now review flow) pass.

## Getting Started

### Prerequisites

- Go `1.27+`
- Node.js `20+` and npm
- PostgreSQL `15+` (or Supabase)

### Environment Setup

1. Copy `.env.example` to `.env` for backend configuration and `frontend/.env.local` for frontend public variables (`VITE_API_BASE_URL`, `VITE_SUPABASE_URL`, `VITE_SUPABASE_PUBLISHABLE_KEY`).
2. Never commit `.env` or `.env.local`.

### Database Migrations

```bash
cd backend
DATABASE_URL="postgres://..." go run ./cmd/migrate
```

Or set `RUN_MIGRATIONS_ON_START=true` (advisory-lock protected) when running the API server.

### Run Locally (Backend + Frontend)

Terminal 1 (Go API on `:8080`):
```bash
cd backend
go run ./cmd/api
```

Terminal 2 (Vite SPA on `:5173`):
```bash
cd frontend
npm install
npm run dev
```

### Run Tests & Checks

```bash
# Backend (set PAYSPLIT_TEST_DATABASE_URL to a *_test Postgres DB to run TestPG_* suites)
cd backend
gofmt -l .
go vet ./...
go test -race -count=1 ./...

# Frontend
cd frontend
npm run lint
npm run build
npm test
```

For production deployment steps (Supabase RLS/auth URLs, Render, Vercel CSP, Monnify webhooks, and GitHub Actions CI/sweep), see [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) and [docs/openapi.yaml](docs/openapi.yaml).

## Demo & Links

- **Live Web App**: `TODO: add deployed Vercel URL`
- **API Base URL**: `TODO: add deployed Render URL`
- **Demo Video**: `TODO: add walkthrough video URL`

## Known Limitations and Honest Notes

- **Monnify sandbox pay-in simulator**: Monnify's sandbox pay-in simulator is unavailable upstream (support ticket `240395`). A clearly labelled admin **Simulated (sandbox)** pay-in (`POST /api/v1/admin/simulate-payin`, disabled in `MONNIFY_ENV=live`) covers sandbox demos, while the real webhook + polling credit path is implemented and tested against an `httptest` test double.
- **HePaid adapter**: Implemented and tested against a test double, but not live-verified because HePaid's developer console is invitation-only and returned `401`.
- **KYC verification**: Integrated with Dojah (`internal/provider/dojah`) and tested against a test double. When Dojah sandbox keys are unavailable, `ENABLE_MANUAL_KYC_REVIEW=true` (permitted only in sandbox provider mode) routes submissions to an audited admin review queue.
- **PDF statements**: Out of scope; CSV statements and browser-printable receipts (`/receipts/:id`) are supported.

## FAQ

1. **Why are balances stored in integer kobo instead of Naira decimals?**  
   Floating-point arithmetic introduces rounding drift. Integer `int64` kobo and basis points keep every ledger entry exact and auditable.
2. **Can `ENABLE_MANUAL_KYC_REVIEW`, `ENABLE_SIMULATED_PAYINS`, or `ALLOW_UNVERIFIED_BENEFICIARY_NAMES` be enabled with real money?**  
   No. Startup config validation rejects all three flags whenever the payment provider is configured for `live` mode.
3. **What happens if a salary deposit triggers a payout while the bank provider times out?**  
   Transfers stay in `pending`/`processing` with funds reserved and are reconciled by polling (`GET` transfer status) before any retry—never blindly retried or marked failed prematurely.

## Future Work

- Live Monnify and Dojah sandbox/production smoke verification once upstream simulator and keys are active.
- Server-side generated PDF statements if offline archival PDFs are required.
- Multi-currency wallet support beyond NGN.
- Scheduled recurring wallet-to-wallet rules.
- Automated Playwright end-to-end browser suite in CI.

## Author & License

- **Richard Pereama Obodo** — GitHub: [Sus-Nexus07](https://github.com/Sus-Nexus07) · LinkedIn: [linkedin.com/in/richard-obodo-9195723b4](https://www.linkedin.com/in/richard-obodo-9195723b4)
- Licensed under the [MIT License](LICENSE).
