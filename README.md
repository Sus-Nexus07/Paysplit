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
