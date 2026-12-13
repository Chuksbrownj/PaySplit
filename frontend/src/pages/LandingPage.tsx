import { Link } from 'react-router-dom';
import { ArrowRight, CheckCircle2, Lock, ShieldCheck, Split, Wallet } from 'lucide-react';
import { PaySplitLogo } from '../components/Layout';

export function LandingPage() {
  return (
    <div className="min-h-screen bg-[#FAF9F6] text-[#171918]">
      <header className="mx-auto flex max-w-7xl items-center justify-between px-6 py-5">
        <PaySplitLogo />
        <nav className="hidden items-center gap-8 text-sm font-medium text-[#555653] md:flex">
          <a href="#features" className="hover:text-[#171918]">
            About PaySplit
          </a>
          <a href="#security" className="hover:text-[#171918]">
            Security & Ledger
          </a>
          <Link to="/admin/login" className="hover:text-[#171918]">
            Admin Portal
          </Link>
        </nav>
        <div className="flex items-center gap-3">
          <Link
            to="/login"
            className="rounded-xl border border-[#E4E4E4] bg-white px-4 py-2.5 text-sm font-medium text-[#171918] hover:bg-[#FAF9F6]"
          >
            Sign in
          </Link>
          <Link
            to="/register"
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#33A7F5] px-4 py-2.5 text-sm font-semibold text-white shadow-sm hover:bg-[#2393df]"
          >
            Get Started <ArrowRight className="h-4 w-4" />
          </Link>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-6 pb-20 pt-10">
        <div className="grid items-center gap-12 lg:grid-cols-12">
          <div className="lg:col-span-6">
            <span className="inline-flex items-center gap-2 rounded-full border border-[#BAE2FD] bg-[#EAF6FF] px-3.5 py-1 text-xs font-semibold text-[#17415D]">
              <ShieldCheck className="h-3.5 w-3.5" /> Built with Real Sandbox KYC & Double-Entry Ledger
            </span>
            <h1 className="mt-5 font-[family-name:var(--font-display)] text-4xl font-bold leading-tight tracking-tight text-[#171918] sm:text-5xl">
              We automate salary partitions that ignite financial clarity.
            </h1>
            <p className="mt-4 max-w-xl text-base leading-relaxed text-[#555653]">
              Receive your salary into a dedicated virtual collection account and let PaySplit route fixed amounts and percentages into purpose wallets and beneficiaries automatically every pay cycle.
            </p>
            <div className="mt-8 flex flex-wrap items-center gap-4">
              <Link
                to="/register"
                className="inline-flex items-center gap-2 rounded-xl bg-[#33A7F5] px-6 py-3.5 text-sm font-semibold text-white shadow-sm hover:bg-[#2393df]"
              >
                Create Free Account <ArrowRight className="h-4 w-4" />
              </Link>
              <Link
                to="/login"
                className="rounded-xl border border-[#E4E4E4] bg-white px-6 py-3.5 text-sm font-semibold text-[#171918] hover:bg-slate-50"
              >
                Open Dashboard
              </Link>
            </div>
            <div className="mt-8 grid grid-cols-3 gap-4 border-t border-[#E4E4E4] pt-6 text-sm">
              <div>
                <p className="font-bold text-[#171918]">100% Kobo</p>
                <p className="text-xs text-[#727A90]">Exact integer math</p>
              </div>
              <div>
                <p className="font-bold text-[#171918]">Dojah + Persona</p>
                <p className="text-xs text-[#727A90]">Regional KYC + liveness</p>
              </div>
              <div>
                <p className="font-bold text-[#171918]">Paystack DVA</p>
                <p className="text-xs text-[#727A90]">Dedicated salary account</p>
              </div>
            </div>
          </div>

          <div className="lg:col-span-6">
            <div className="rounded-3xl border border-[#E4E4E4] bg-white p-6 shadow-lg">
              <div className="flex items-center justify-between border-b border-[#E4E4E4] pb-4">
                <div>
                  <p className="text-xs font-medium text-[#727A90]">Dedicated Salary Account</p>
                  <p className="text-2xl font-bold text-[#171918]">₦600,000.00</p>
                </div>
                <span className="rounded-full bg-[#EEF5F0] px-3 py-1 text-xs font-semibold text-[#0F9523]">
                  Auto-Split Active
                </span>
              </div>

              <div className="mt-5 space-y-3">
                {[
                  { label: 'Priority 1 · Tithe / Obligation', val: '10% · ₦60,000.00', badge: 'Beneficiary' },
                  { label: 'Priority 2 · Mother Support', val: 'Fixed · ₦100,000.00', badge: 'Beneficiary' },
                  { label: 'Priority 3 · Emergency Savings Wallet', val: 'Fixed · ₦200,000.00', badge: 'Wallet' },
                  { label: 'Priority 4 · Brother Allowance', val: 'Fixed · ₦50,000.00', badge: 'Beneficiary' },
                ].map((item) => (
                  <div
                    key={item.label}
                    className="flex items-center justify-between rounded-xl border border-[#E4E4E4] bg-[#FAF9F6] px-4 py-3"
                  >
                    <div className="flex items-center gap-2.5">
                      <CheckCircle2 className="h-4 w-4 text-[#0F9523]" />
                      <div>
                        <p className="text-sm font-medium text-[#171918]">{item.label}</p>
                        <p className="text-xs text-[#727A90]">{item.badge}</p>
                      </div>
                    </div>
                    <span className="text-sm font-semibold text-[#171918]">{item.val}</span>
                  </div>
                ))}
              </div>

              <div className="mt-4 flex items-center justify-between rounded-xl bg-[#EAF6FF] px-4 py-3 text-sm text-[#17415D]">
                <span>Remaining Spendable Balance</span>
                <span className="font-bold">₦190,000.00</span>
              </div>
            </div>
          </div>
        </div>

        <section id="features" className="mt-20 grid gap-6 md:grid-cols-3">
          <div className="rounded-2xl border border-[#E4E4E4] bg-white p-6">
            <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-xl bg-[#EAF6FF] text-[#33A7F5]">
              <Split className="h-5 w-5" />
            </div>
            <h2 className="text-base font-semibold">Deterministic Split Rules</h2>
            <p className="mt-2 text-sm text-[#555653]">
              Combine fixed amounts and percentages with priorities 1–10. Insufficient-funds rules skip safely without partial errors.
            </p>
          </div>
          <div className="rounded-2xl border border-[#E4E4E4] bg-white p-6">
            <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-xl bg-[#EEF5F0] text-[#0F9523]">
              <Wallet className="h-5 w-5" />
            </div>
            <h2 className="text-base font-semibold">Purpose Wallets & Beneficiaries</h2>
            <p className="mt-2 text-sm text-[#555653]">
              Track Rent, Emergency, or Savings targets, resolve Nigerian bank accounts in real time, and move wallet funds back anytime.
            </p>
          </div>
          <div id="security" className="rounded-2xl border border-[#E4E4E4] bg-white p-6">
            <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-xl bg-[#FFF5EB] text-[#C86609]">
              <Lock className="h-5 w-5" />
            </div>
            <h2 className="text-base font-semibold">Auditable Double-Entry Ledger</h2>
            <p className="mt-2 text-sm text-[#555653]">
              Every naira movement writes balanced debit and credit entries with idempotent payouts, PDF receipts, and CSV/PDF statements.
            </p>
          </div>
        </section>
      </main>
    </div>
  );
}
