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
