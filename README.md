# PaySplit — Automated Salary Splitter

PaySplit is an end-to-end fintech application that receives incoming salary payments into a dedicated virtual collection account and automatically distributes funds across purpose-based Wallets and external Beneficiaries according to priority-ordered split rules.

## Live Deployment & Docs
- **Web App (Vercel):** https://pay-split-two.vercel.app
- **API Health Check:** https://pay-split-two.vercel.app/health
- **OpenAPI 3.0 Spec:** https://pay-split-two.vercel.app/api/openapi.yaml

## Architecture Overview

- **Hexagonal Backend (`backend/` — Go 1.26):**
  - `internal/ports`: Vendor-neutral interfaces (`VerificationProvider`, `PaymentProvider`, `EmailProvider`).
  - `internal/adapters`: Regional KYC adapters (**Dojah** for Nigeria NIN/BVN + selfie liveness, **Persona** for international KYC), **Paystack** payments (dedicated virtual accounts, bank resolution, recipients, transfers, HMAC-SHA512 webhooks), and **Brevo** (with Resend fallback) asynchronous transactional emails.
  - `internal/core`: Zero-vendor-dependency business logic—pure `int64` Kobo + Basis-Points split engine (`CalculateSplitPlan`), immutable double-entry ledger, idempotent transfer reconciliation, PDF receipt & CSV/PDF statement generation, and Admin portal services.
  - `internal/handlers`: REST API endpoints, JWT/role/KYC middleware, and per-IP sliding-window rate limiting.
  - `openapi.yaml`: OpenAPI 3.0 specification (also served live at `GET /api/openapi.yaml`).
- **Frontend (`frontend/` — React + TypeScript + Vite + Tailwind CSS):**
  - Responsive web application matching the PaySplit Figma design (`#33A7F5` brand accent, `#FAF9F6` canvas), supporting customer onboarding/KYC, Wallets, Beneficiaries, Split Rule Builder, Run Now preview/execution, Transactions/Receipts/Statements, Settings, and a separate Admin Console (`/admin`).
- **Database (PostgreSQL on Supabase):**
  - Double-entry `ledger_entries` with balanced `DEBIT`/`CREDIT` journals, derived `account_balances` SQL view, `pay_cycles` + `pay_cycle_allocations` snapshots, `salary_deposits`, `transfers`, `notifications`, and `audit_logs`.

## Local Setup & Run

### 1. Database (Supabase PostgreSQL)
1. Create a free Supabase project and run the base schema in **SQL Editor**, or use an existing Supabase database.
2. Copy the **Session Pooler** URI (`postgresql://postgres.<ref>:<password>@...pooler.supabase.com:5432/postgres`).
3. On startup, the Go backend automatically applies idempotent migrations via `internal/database/migrate.go`.

### 2. Backend (`backend/`)
```bash
cd backend
cp .env.example .env
# Fill in DATABASE_URL, JWT_SECRET, PAYSTACK_SECRET_KEY, DOJAH_APP_ID, DOJAH_SECRET_KEY, PERSONA_API_KEY, PERSONA_TEMPLATE_ID, BREVO_API_KEY, BREVO_FROM_EMAIL
go mod tidy
go test -v ./...
go run main.go
```
Verify health: `curl http://localhost:8080/health`

### 3. Frontend (`frontend/`)
```bash
cd frontend
cp .env.example .env
npm install
npm run dev
```
Open `http://localhost:5173`.

### 4. Creating an Admin Account for Testing (`/admin/login`)
1. Register and verify a user normally in the app (e.g., `admin@paysplit.dev`).
2. Promote that user to `admin` in the **Supabase SQL Editor**:
```sql
UPDATE public.profiles SET role = 'admin' WHERE email = 'admin@paysplit.dev';
```
3. Sign in at `/admin/login` to inspect users, check eligibility, and trigger sandbox salary pay-ins.

## Cloud Deployment (Free Tier)

### Backend on Render (`render.yaml`)
1. Push your repository to GitHub.
2. In **Render Dashboard → New → Blueprint** (or **New → Web Service**), connect your GitHub repo.
3. Configure **Root Directory**: `backend`, **Build Command**: `go build -o paysplit-api .`, **Start Command**: `./paysplit-api`, **Health Check Path**: `/health`, **Plan**: `Free`.
4. Add environment variables from `backend/.env.example` (set `FRONTEND_URL` once Vercel deploys).

### Frontend on Vercel
1. In **Vercel Dashboard → Add New Project**, import the same GitHub repo.
2. Set **Root Directory** to `frontend`, **Framework Preset** to `Vite`, **Build Command** to `npm run build`, **Output Directory** to `dist`.
3. Add environment variable `VITE_API_URL=https://<your-render-service>.onrender.com`.
4. Update `FRONTEND_URL` on Render to `https://<your-vercel-app>.vercel.app` so CORS permits browser requests.
5. (Optional) In **Paystack Dashboard → Settings → API Keys & Webhooks**, set your Test Webhook URL to `https://<your-render-service>.onrender.com/api/webhooks/paystack`.
6. Vercel proxies `/api/*` and `/health` via `frontend/vercel.json` directly to the Render backend to avoid cross-origin issues and ISP routing drops.

### Scheduled Reconciliation & Keep-Alive (`cron-job.org` Free Tier)
- **Keep-Alive:** `GET https://<your-render-service>.onrender.com/health` every 10 minutes to prevent free-tier cold starts.
- **Reconciliation & Reminders:** `POST https://<your-render-service>.onrender.com/api/cron/reconcile-and-remind` daily with header `X-Cron-Secret: <CRON_SECRET>` to reconcile pending transfers and send upcoming salary reminders.

## Troubleshooting: Accessing the Live Vercel URL on Restricted ISPs

Some ISPs intermittently time out when DNS resolves `pay-split-two.vercel.app` to Vercel's newer Anycast IP ranges (`216.198.79.x` / `64.29.17.x`). If the live site shows `ERR_TIMED_OUT` in your browser, you can either use a VPN or pin `pay-split-two.vercel.app` to Vercel's standard Anycast IP (`76.76.21.21`):

### Linux / macOS
```bash
echo "76.76.21.21 pay-split-two.vercel.app" | sudo tee -a /etc/hosts
```

### Windows (Run Notepad as Administrator)
Open `C:\Windows\System32\drivers\etc\hosts` and append:
```text
76.76.21.21 pay-split-two.vercel.app
```

Then turn **Use secure DNS** / **DNS over HTTPS** off in your browser settings so it respects your system hosts file, and reload `https://pay-split-two.vercel.app`.
