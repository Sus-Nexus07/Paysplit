# PaySplit Backend

PaySplit is a fintech salary-splitting backend built in Go with PostgreSQL double-entry ledger accounting.

## Running Migrations

```bash
cd backend
DATABASE_URL="postgres://..." go run ./cmd/migrate
```

Migrations in `backend/migrations/` are applied in numeric order inside individual transactions, recorded in `schema_migrations`, and verified by SHA-256 checksum on every run.

## Running the API

```bash
cd backend
APP_ENV=development DATABASE_URL="postgres://..." SUPABASE_JWT_SECRET="..." go run ./cmd/api
```

## Running Tests

```bash
cd backend
go test -race -count=1 ./...
```

For PostgreSQL integration tests, set `PAYSPLIT_TEST_DATABASE_URL` pointing to a `*_test` database on localhost.

## Frontend Phase Security Note

The API server sends strict API security headers (`X-Content-Type-Options`, `Content-Security-Policy: default-src 'none'`, `Referrer-Policy`, `Permissions-Policy`, `X-Frame-Options: DENY`, `Cache-Control: no-store` on `/api/v1/*`, and conditional HSTS in production).

**Frontend Phase Task:** When deploying the web frontend (Vercel / Netlify / Render), the frontend host must also configure its own security headers and a frontend `Content-Security-Policy` in its hosting config file (e.g., `vercel.json` or `netlify.toml`).

## Payment Provider Selection (`PAYMENT_PROVIDER=monnify|hepaid`)

- **Monnify (primary live/sandbox provider):** Set `PAYMENT_PROVIDER=monnify` along with `MONNIFY_BASE_URL`, `MONNIFY_API_KEY`, `MONNIFY_SECRET_KEY`, `MONNIFY_CONTRACT_CODE`, `MONNIFY_SOURCE_ACCOUNT`, and `MONNIFY_ENV` (`sandbox` or `live`).
- **Sandbox unsigned-webhook design:** Monnify does not send `monnify-signature` in sandbox mode. When `MONNIFY_ENV=sandbox`, `POST /webhooks/monnify` never trusts the webhook payload directly—it treats the payload as a hint only and verifies the transaction (`GET /api/v2/merchant/transactions/query`) or transfer (`GET /api/v2/disbursements/single/summary`) through the Monnify API before persisting or splitting. In `live` mode, `monnify-signature` (HMAC-SHA512 lowercase hex) is strictly verified and invalid signatures are rejected with `400`.
- **Polling fallback:** Both Monnify and HePaid support first-class polling through `POST /internal/jobs/sweep` and `cmd/sweep`, interchangeable with webhooks.
- **Why HePaid remains:** `internal/provider/hepaid` stays wired behind the same vendor-neutral `service` ports (`PAYMENT_PROVIDER=hepaid`) as a secondary adapter.
- **KYC Verification (Dojah):** `POST /api/v1/kyc/start` uses `DOJAH_BASE_URL` (`https://sandbox.dojah.io` in sandbox), `DOJAH_APP_ID`, and `DOJAH_PRIVATE_KEY` (`Authorization: <private_key>` without `Bearer`, plus `AppId`). It runs liveness (`POST /api/v1/ml/liveness`) and BVN/NIN selfie verification (`POST /api/v1/kyc/bvn/verify` or `/api/v1/kyc/nin/verify`), loosely matches the returned name against the user's profile, and optionally provisions the Monnify salary account in the same request. Sandbox test values from Dojah docs: BVN `22222222222`, NIN `70123456789` (never hardcoded in application code). If Dojah keys are unset and `ENABLE_MANUAL_KYC_REVIEW=true` (sandbox/dev only), submissions are recorded as `in_review` (`Pending review`) for admin approval via `/api/v1/admin/kyc/*`.
- **Receipts & Statements:** `GET /api/v1/transactions/{id}/receipt` returns structured receipt JSON for frontend printing; `GET /api/v1/statements?format=csv` streams a formula-sanitized CSV with a reconciling totals row (server-side PDF generation is out of scope).
- **Deployment:** See [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) for Supabase, Render, Vercel, and Monnify setup.
- **Sandbox Pay-In Limitation (Support Ticket 240395):** Monnify's sandbox pay-in simulator is currently unavailable. To allow end-to-end sandbox testing of automatic splits without altering the real credit/webhook/polling path, set `MONNIFY_ENV=sandbox` and `ENABLE_SIMULATED_PAYINS=true` to enable `POST /api/v1/admin/simulate-payin` (admin-only, audited, `Idempotency-Key` supported, `SIM-<uuid>` reference, labeled `Simulated (sandbox)` in dashboard/transactions, excluded from provider fee reconciliation). The server refuses to start if `ENABLE_SIMULATED_PAYINS=true` with `MONNIFY_ENV=live`, and returns `404` when disabled. Neither `/api/v1/admin/simulate-payin` nor dev-only `/dev/simulate-payin` is a provider integration.

## HePaid Webhooks & Polling Fallback

- **Public HTTPS required for webhooks (even in test mode):** HePaid refuses `localhost` and private IP addresses when registering webhook endpoints. For local development with webhooks, expose the backend via a public HTTPS tunnel (e.g. Cloudflare Tunnel or ngrok) pointing to `POST /webhooks/hepaid` and set `HEPAID_WEBHOOK_SECRET` (`whsec_...`).
- **Polling-first fallback:** `HEPAID_WEBHOOK_SECRET` is optional. If it is unset, `POST /webhooks/hepaid` returns `404` (unsigned events are never accepted), the server logs a startup warning, and all incoming credits and transfer outcomes are reconciled via polling.
- **Sweeper job (`POST /internal/jobs/sweep` and `cmd/sweep`):** An external scheduler (such as GitHub Actions cron or a free uptime pinger) can call `POST /internal/jobs/sweep` with header `X-Sweep-Secret: <SWEEP_SECRET>`, or run `go run ./cmd/sweep`. The sweeper is idempotent and processes pending webhook events, submits pending transfers, polls stuck processing transfers, polls active virtual-account credits, and records ledger reconciliation status.

## Frontend Setup (`./frontend`)

1. Copy `.env.example` values into `frontend/.env.local` using **public** values only:
   - `VITE_API_BASE_URL` (e.g. `http://localhost:8080`)
   - `VITE_SUPABASE_URL`
   - `VITE_SUPABASE_PUBLISHABLE_KEY`
2. Install dependencies and run scripts (requires Node.js 20.19+ / 22+ / 24+):
   - `npm install`
   - `npm run dev` — start Vite dev server (`http://localhost:5173`)
   - `npm run lint` — run ESLint
   - `npm run build` — TypeScript check + production Vite bundle (`dist/`, sourcemaps disabled)
   - `npm test` — run Vitest + Testing Library unit tests

### Running Backend + Frontend Together & CORS Origins

1. Start the Go backend on port `8080` (with `CORS_ALLOWED_ORIGINS=http://localhost:5173`):
   ```bash
   cd backend
   APP_ENV=development PORT=8080 CORS_ALLOWED_ORIGINS=http://localhost:5173 DATABASE_URL="postgres://..." SUPABASE_URL="https://<project>.supabase.co" go run ./cmd/api
   ```
2. Start the Vite frontend on port `5173` (pointing `VITE_API_BASE_URL=http://localhost:8080` in `frontend/.env.local`):
   ```bash
   cd frontend
   npm run dev
   ```
3. **Allowed CORS origins on the backend**:
   - Local development: `http://localhost:5173` (and `http://127.0.0.1:5173` if used)
   - Production: your exact deployed frontend origin (e.g. `https://app.paysplit.example` / Vercel domain), never `*`.
