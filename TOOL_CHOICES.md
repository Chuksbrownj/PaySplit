# PaySplit — Tool-Choice & Architecture Writeup

## 1. Backend Language & Framework: Go (net/http + pgx/v5)
- **Why chosen:** Go compiles to a single static binary with low memory footprint (ideal for Render's free 512 MB tier), strict static typing for financial calculations, and built-in `net/http` method routing (Go 1.22+) without heavy third-party framework magic.
- **Trade-offs:** Writing SQL queries explicitly with `pgx/v5` takes slightly more boilerplate than an ORM, but gives us exact control over `SELECT ... FOR UPDATE` row locks, ACID transactions, and partial unique indexes.

## 2. Database: PostgreSQL (Supabase Free Tier)
- **Why chosen:** Fintech ledgers require strict ACID guarantees, `CHECK` constraints (`amount_kobo > 0`), `UNIQUE` idempotency constraints, and relational views. Storing money as `BIGINT` minor units (Kobo) and percentages as `INT` Basis Points (`10% = 1000 bps`) eliminates floating-point rounding drift.
- **Ledger model:** Every balance is computed by the `account_balances` SQL view (`SUM(CREDIT) - SUM(DEBIT)`) over immutable `ledger_entries`. Failed payouts append `REVERSAL` journals instead of mutating history.

## 3. Frontend: React + TypeScript + Vite + Tailwind CSS
- **Why chosen:** TypeScript catches API contract mismatches at compile time, Vite produces fast small bundles hosted natively on Vercel's free CDN, and Tailwind CSS maps directly to the PaySplit Figma design tokens (`#33A7F5`, `#FAF9F6`, `#0F9523`).
- **Trade-offs:** Separating the React SPA from the Go API requires explicit CORS configuration (`FRONTEND_URL`) and `VITE_API_URL`, in exchange for clean backend/frontend decoupling matching the Talent Nation multi-platform architecture.

## 4. Regional KYC Sandboxes: Dojah (Nigeria) & Persona (International)
- **Why chosen:** PaySplit launches in Nigeria while supporting international users behind a single `VerificationProvider` port (`internal/ports/verification.port.go`) and region router (`internal/adapters/router.go`).
  - **Dojah Sandbox:** Verifies 11-digit NIN/BVN plus selfie liveness via `/api/v1/ml/liveness` without storing raw IDs (`id_last4` only).
  - **Persona Sandbox:** Creates real verification inquiries (`POST /api/v1/inquiries`) with a hosted document + liveness capture flow and webhook/sync reconciliation.

## 5. Payments Sandbox: Paystack (Test Mode)
- **Why chosen:** Provides Nigerian customer creation, Dedicated Virtual Accounts (`DVA`), real NUBAN bank account name resolution (`/bank/resolve`), transfer recipients, idempotent transfers, and HMAC-SHA512 signed webhooks (`x-paystack-signature`).
- **Resilience:** All external Paystack calls sit behind `PaymentProvider` (`internal/ports/payment.port.go`). Transfers reconcile authoritative status via `VerifyTransfer` before any retry to prevent double payouts.

## 6. Transactional Email & Document Generation: Resend + go-pdf/fpdf
- **Why chosen:** Resend offers a generous free tier for verification codes, password resets, KYC results, salary alerts, and transfer receipts. `go-pdf/fpdf` generates downloadable PDF receipts and reconciled statements directly on the backend with zero external paid SaaS dependencies.

## 7. Free Hosting: Render + Vercel + Supabase
- **Why chosen:** All three platforms provide zero-cost developer tiers without requiring paid subscriptions. `render.yaml` and `frontend/vercel.json` codify reproducible builds, health checks (`/health`), and SPA routing.
