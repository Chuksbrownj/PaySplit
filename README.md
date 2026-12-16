# PaySplit — Automated Salary Splitter

PaySplit is an end-to-end fintech application that receives incoming salary payments into a dedicated virtual collection account and automatically distributes funds across purpose-based Wallets and external Beneficiaries according to priority-ordered split rules.

## Live Deployment & Docs
- **Web App (Vercel):** https://pay-split-two.vercel.app
- **API Health Check:** https://pay-split-two.vercel.app/health
- **OpenAPI 3.0 Spec:** https://pay-split-two.vercel.app/api/openapi.yaml

## Architecture Overview

- **Hexagonal Backend (`backend/` — Go 1.26):**
  - `internal/ports`: Vendor-neutral interfaces (`VerificationProvider`, `PaymentProvider`, `EmailProvider` with attachment support).
  - `internal/adapters`: Regional KYC adapters (**Dojah** for Nigeria NIN/BVN + selfie liveness. **Persona** for international KYC), **Paystack** payments (dedicated virtual accounts, 6-hour cached bank list, real-time NUBAN resolution, transfer recipients, payouts, HMAC-SHA512 webhooks), and **Brevo** (with Resend fallback) asynchronous transactional emails.
  - `internal/core`: Zero-vendor-dependency business logic—pure `int64` Kobo + Basis-Points split engine (`CalculateSplitPlan`), immutable double-entry ledger with `clock_timestamp()` ordering and automatic `REVERSAL` journals, idempotent transfer reconciliation, bank-grade PDF receipts & CSV/PDF statements, automatic 1st-of-month emailed PDF statements, and Admin portal + Audit Logs services.
  - `internal/handlers`: REST API endpoints, JWT/role/KYC middleware, panic recovery, Gzip compression, `http.Server` timeouts, and bounded per-IP sliding-window rate limiting.
  - `openapi.yaml`: OpenAPI 3.0 specification (also served live at `GET /api/openapi.yaml`).
- 
**Frontend (`frontend/` — React + TypeScript + Vite + Tailwind CSS):**
  - Responsive web application matching the PaySplit Figma design (`#33A7F5` brand accent, `#FAF9F6` canvas, plus full Dark Mode), featuring customer onboarding/KYC, Wallets & Beneficiaries, deterministic Split Rules, Run Now preview/execution, Transactions with color-coded `+/-` amounts, shareable Image/PDF receipts, CSV/PDF statements, JSON account data export, 15-minute inactivity auto-logout, route-level code splitting, and a separate Admin Console (`/admin`) with Audit Logs.
- 
**Database (PostgreSQL on Supabase):**
  - Bounded `pgxpool` connection pool, double-entry `ledger_entries` with balanced `DEBIT`/`CREDIT` journals, derived `account_balances` SQL view, `pay_cycles` + `pay_cycle_allocations` snapshots, `salary_deposits`, `transfers`, `notifications`, and `audit_logs`.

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

### 4. Creating an Admin Account & Sandbox Test Values
1. Register and verify a user normally in the app (e.g., `admin@paysplit.dev`).
2. Promote that user to `admin` in the **Supabase SQL Editor**:
```sql
UPDATE public.profiles SET role = 'admin', email_verified = TRUE WHERE email = 'admin@paysplit.dev';
```
3. Sign in at `/admin/login` to inspect users, check eligibility, review Audit Logs, and trigger sandbox salary pay-ins.
4. **Sandbox Test Values:**
   - **Dojah Nigeria KYC Sandbox:** Test NIN `70123456789` or Test BVN `22222222222` + live selfie capture.
   - **Paystack Beneficiary Resolution:** `Access Bank` (`044`) with account number `0000000000` (or any valid 10-digit Nigerian NUBAN).
   - **Note on Paystack Starter Tier:** Bank list, account resolution, and transfer recipient creation run live in Test Mode. Paystack restricts `POST /transfer` to Registered Businesses even in Test Mode, which cleanly exercises PaySplit's live failure handling, automatic double-entry `REVERSAL` journal, and `Partially Completed` cycle state.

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

### Scheduled Reconciliation, Statements & Keep-Alive (`cron-job.org` Free Tier)
- **Keep-Alive:** `GET https://<your-render-service>.onrender.com/health` every 10 minutes to prevent free-tier cold starts.
- **Reconciliation, Reminders & Monthly Statements:** `POST https://<your-render-service>.onrender.com/api/cron/reconcile-and-remind` daily with header `X-Cron-Secret: <CRON_SECRET>` to reconcile pending transfers, send upcoming salary date reminders (in-app + email), and automatically email each opted-in user's official PDF Statement of Account on the 1st day of every new month.

## Troubleshooting: Accessing the Live Vercel URL on Restricted ISPs

Some ISPs intermittently time out when DNS resolves `pay-split-two.vercel.app` to Vercel's newer Anycast IP ranges (`216.198.79.x` / `64.29.17.x`). If the live site shows `ERR_TIMED_OUT` in your browser, you can use a VPN, enable Private DNS on mobile, or pin `pay-split-two.vercel.app` to Vercel's standard Anycast IP (`76.76.21.21`):

### Android Mobile
Go to **Settings → Network & Internet → Private DNS → Private DNS provider hostname**, enter `dns.google`, and save.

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
