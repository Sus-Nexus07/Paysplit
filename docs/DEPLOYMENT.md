# PaySplit Deployment Guide

## 1. Supabase (PostgreSQL + Auth)

1. **Run migrations via the Session Pooler** (port `5432`, IPv4-compatible):
   ```bash
   cd backend
   DATABASE_URL="postgres://postgres.<project-ref>:<password>@aws-0-<region>.pooler.supabase.com:5432/postgres?sslmode=require" go run ./cmd/migrate
   ```
   Alternatively, on hosts without shell access, set `RUN_MIGRATIONS_ON_START=true` (advisory-lock protected).
2. **Enable RLS on all `public` tables with NO policies**:
   Run in Supabase SQL Editor so the `anon` and `authenticated` PostgREST roles cannot access tables directly (only the backend `postgres` connection bypasses RLS):
   ```sql
   DO $$
   DECLARE r RECORD;
   BEGIN
     FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
       EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY;', r.tablename);
     END LOOP;
   END $$;
   ```
3. **Auth URLs**:
   In **Authentication -> URL Configuration**, set:
   - **Site URL**: `https://<your-vercel-domain>`
   - **Redirect URLs**: `https://<your-vercel-domain>/**` and `http://localhost:5173/**` (dev)
4. **Promote an admin user**:
   ```sql
   UPDATE public.profiles SET role = 'admin' WHERE email = 'admin@yourdomain.com';
   ```

## 2. Render (Go Backend API)

- **Root Directory**: `backend`
- **Runtime**: Docker (`backend/Dockerfile`, listens on `0.0.0.0:$PORT`, health check path `/healthz`)
- **Required Environment Variables** (use real values in Render Dashboard):
  - `APP_ENV=production`
  - `PORT=8080`
  - `DATABASE_URL=<supabase-session-pooler-url>`
  - `RUN_MIGRATIONS_ON_START=true` (optional if migrating from CI/local)
  - `SUPABASE_URL=https://<project-ref>.supabase.co`
  - `CORS_ALLOWED_ORIGINS=https://<your-vercel-domain>`
  - `TRUSTED_PROXY=true`, `TRUSTED_PROXY_COUNT=1`
  - `PAYMENT_PROVIDER=monnify`
  - `MONNIFY_BASE_URL=https://api.monnify.com` (or `https://sandbox.monnify.com`)
  - `MONNIFY_API_KEY`, `MONNIFY_SECRET_KEY`, `MONNIFY_CONTRACT_CODE`, `MONNIFY_SOURCE_ACCOUNT`, `MONNIFY_ENV=live` (or `sandbox`)
  - `DOJAH_BASE_URL=https://api.dojah.io` (or `https://sandbox.dojah.io`), `DOJAH_APP_ID`, `DOJAH_PRIVATE_KEY` (or set `ENABLE_MANUAL_KYC_REVIEW=true` when `MONNIFY_ENV=sandbox` and Dojah keys are unavailable; refused if `MONNIFY_ENV=live`)
  - `ENABLE_SIMULATED_PAYINS=false` (may be `true` when `MONNIFY_ENV=sandbox`, even with `APP_ENV=production`; refused if `MONNIFY_ENV=live`)
  - `ALLOW_UNVERIFIED_BENEFICIARY_NAMES=false` (sandbox-only fallback allowing manual beneficiary account names when bank lookup fails; refused if `MONNIFY_ENV=live`)
  - `SWEEP_SECRET=<strong-random-secret>`
  - `SMTP_HOST=smtp.zeptomail.com`, `SMTP_PORT=587`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM_EMAIL`, `SMTP_FROM_NAME=PaySplit`
- **Free-Tier Sleep Caveat**: Render free instances spin down after 15 minutes of inactivity. The `.github/workflows/sweep.yml` GitHub Action calls `POST $BACKEND_URL/internal/jobs/sweep` every 5 minutes (using repository secrets `BACKEND_URL` and `SWEEP_SECRET`), keeping pending transfers and credit polling active.

## 3. Vercel (React Frontend)

- **Root Directory**: `frontend`
- **Build Command**: `npm run build` | **Output Directory**: `dist`
- **Environment Variables** (public values only):
  - `VITE_API_BASE_URL=https://<your-render-service>.onrender.com`
  - `VITE_SUPABASE_URL=https://<project-ref>.supabase.co`
  - `VITE_SUPABASE_PUBLISHABLE_KEY=<supabase-publishable-key>`
- **CSP**: Update `frontend/vercel.json` `connect-src` to include your exact Render API origin (`https://<your-render-service>.onrender.com`) alongside `https://*.supabase.co`.

## 4. Monnify Dashboard

- Set the **Transaction / Disbursement Webhook URL** to:
  `https://<your-render-service>.onrender.com/webhooks/monnify`
