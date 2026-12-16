import { Link } from 'react-router-dom';
import { ArrowRight, CheckCircle2, Clock, Shield, Sliders, Wallet } from 'lucide-react';
import { PaySplitLogo } from '../components/Layout';

export function LandingPage() {
  return (
    <div className="min-h-screen bg-[#FAF9F6] text-[#171918]">
      <div className="bg-[#06090C] text-white">
        <header className="mx-auto flex max-w-7xl items-center justify-between px-6 py-5">
          <PaySplitLogo dark />
          <nav className="hidden items-center gap-8 text-sm font-medium text-slate-300 md:flex">
            <a href="#how-it-works" className="hover:text-white">
              How it works
            </a>
            <a href="#features" className="hover:text-white">
              Features
            </a>
          </nav>
          <div className="flex items-center gap-3">
            <Link
              to="/login"
              className="rounded-xl border border-white/15 bg-white/5 px-4 py-2.5 text-sm font-medium text-white hover:bg-white/10"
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

        <section className="mx-auto grid max-w-7xl items-center gap-8 px-6 pb-16 pt-8 lg:grid-cols-12 lg:pb-20 lg:pt-12">
          <div className="lg:col-span-5">
            <h1 className="font-[family-name:var(--font-display)] text-4xl font-bold leading-tight tracking-tight text-white sm:text-5xl">
              We automate salary partitions that ignite financial clarity.
            </h1>
            <p className="mt-5 max-w-lg text-base leading-relaxed text-slate-300">
              Receive your salary into your dedicated PaySplit account and automatically divide it across savings wallets, rent, bills, and family transfers every payday.
            </p>
            <div className="mt-8 flex flex-wrap items-center gap-3.5">
              <Link
                to="/register"
                className="inline-flex items-center gap-2 rounded-xl bg-[#33A7F5] px-6 py-3.5 text-sm font-semibold text-white shadow-sm hover:bg-[#2393df]"
              >
                Create Free Account <ArrowRight className="h-4 w-4" />
              </Link>
              <Link
                to="/login"
                className="rounded-xl border border-white/15 bg-white/5 px-6 py-3.5 text-sm font-semibold text-white hover:bg-white/10"
              >
                Sign in
              </Link>
            </div>
            <div className="mt-8 flex flex-wrap items-center gap-5 border-t border-white/10 pt-6 text-xs font-medium text-slate-300">
              <span className="inline-flex items-center gap-1.5">
                <CheckCircle2 className="h-4 w-4 text-[#4ADE80]" /> Dedicated salary account
              </span>
              <span className="inline-flex items-center gap-1.5">
                <CheckCircle2 className="h-4 w-4 text-[#4ADE80]" /> Instant savings & payouts
              </span>
              <span className="inline-flex items-center gap-1.5">
                <CheckCircle2 className="h-4 w-4 text-[#4ADE80]" /> Receipts & statements
              </span>
            </div>
          </div>

          <div className="lg:col-span-7">
            <div className="relative lg:-mr-6">
              <img
                src="/hero-figma.png"
                alt="PaySplit salary dashboard preview on MacBook"
                className="block h-auto w-full select-none object-cover mix-blend-lighten"
              />
              <div
                aria-hidden="true"
                className="pointer-events-none absolute inset-0"
                style={{
                  background:
                    'linear-gradient(to bottom, #06090C 0%, transparent 14%, transparent 84%, #06090C 100%), linear-gradient(to right, #06090C 0%, transparent 18%, transparent 88%, #06090C 100%)',
                }}
              />
            </div>
          </div>
        </section>
      </div>

      <main className="mx-auto max-w-7xl px-6 pb-24 pt-16">
        <section id="how-it-works">
          <div className="grid items-center gap-10 lg:grid-cols-12">
            <div className="lg:col-span-5">
              <p className="text-xs font-semibold uppercase tracking-wider text-[#33A7F5]">How it works</p>
              <h2 className="mt-2 font-[family-name:var(--font-display)] text-3xl font-bold text-[#171918]">
                Set your rules once. Every payday runs itself.
              </h2>
              <p className="mt-3 text-sm leading-relaxed text-[#555653]">
                Whether you save for rent, support family, or build an emergency buffer, PaySplit follows your exact priority order and leaves the rest untouched in your main balance.
              </p>
              <div className="mt-6 space-y-4 text-sm">
                {[
                  { step: '1', title: 'Get your dedicated salary account', desc: 'Complete quick verification to unlock your personal collection account.' },
                  { step: '2', title: 'Add wallets & beneficiaries', desc: 'Organize savings goals and save verified bank accounts for loved ones or bills.' },
                  { step: '3', title: 'Automate every pay cycle', desc: 'Set fixed amounts or percentages by priority—PaySplit splits automatically on payday.' },
                ].map((s) => (
                  <div key={s.step} className="flex items-start gap-3.5">
                    <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[#EAF6FF] text-xs font-bold text-[#17415D]">
                      {s.step}
                    </span>
                    <div>
                      <p className="font-semibold text-[#171918]">{s.title}</p>
                      <p className="text-xs text-[#727A90]">{s.desc}</p>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div className="lg:col-span-7">
              <div className="rounded-3xl border border-[#E4E4E4] bg-white p-6 shadow-sm">
                <div className="flex items-center justify-between border-b border-[#E4E4E4] pb-4">
                  <div>
                    <p className="text-xs font-medium text-[#727A90]">Example Monthly Salary Split</p>
                    <p className="text-2xl font-bold text-[#171918]">₦600,000.00</p>
                  </div>
                  <span className="rounded-full bg-[#EEF5F0] px-3 py-1 text-xs font-semibold text-[#0F9523]">
                    Auto-Split Active
                  </span>
                </div>

                <div className="mt-5 space-y-3">
                  {[
                    { label: 'Priority 1 · Emergency Savings', val: '20% · ₦120,000.00', badge: 'Wallet' },
                    { label: 'Priority 2 · Rent Fund', val: 'Fixed · ₦150,000.00', badge: 'Wallet' },
                    { label: 'Priority 3 · Family Support', val: 'Fixed · ₦100,000.00', badge: 'Beneficiary' },
                    { label: 'Priority 4 · Utilities & Bills', val: 'Fixed · ₦50,000.00', badge: 'Beneficiary' },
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
                  <span className="font-bold">₦180,000.00</span>
                </div>
              </div>
            </div>
          </div>
        </section>

        <section id="features" className="mt-24 grid gap-6 md:grid-cols-3">
          <div className="rounded-2xl border border-[#E4E4E4] bg-white p-6">
            <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-xl bg-[#EAF6FF] text-[#33A7F5]">
              <Sliders className="h-5 w-5" />
            </div>
            <h3 className="text-base font-semibold text-[#171918]">Smart Priority Rules</h3>
            <p className="mt-2 text-sm text-[#555653]">
              Mix fixed amounts and percentages in your preferred order. Unallocated money stays safely in your salary account.
            </p>
          </div>
          <div className="rounded-2xl border border-[#E4E4E4] bg-white p-6">
            <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-xl bg-[#EEF5F0] text-[#0F9523]">
              <Wallet className="h-5 w-5" />
            </div>
            <h3 className="text-base font-semibold text-[#171918]">Goal Wallets & Transfers</h3>
            <p className="mt-2 text-sm text-[#555653]">
              Track savings targets for rent, emergencies, or education, send automated payouts, and move wallet funds back anytime.
            </p>
          </div>
          <div className="rounded-2xl border border-[#E4E4E4] bg-white p-6">
            <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-xl bg-[#FFF5EB] text-[#C86609]">
              <Shield className="h-5 w-5" />
            </div>
            <h3 className="text-base font-semibold text-[#171918]">Clear History & Receipts</h3>
            <p className="mt-2 text-sm text-[#555653]">
              See every pay cycle breakdown in real time and download transaction receipts and CSV or PDF statements anytime.
            </p>
          </div>
        </section>
      </main>

      <footer className="border-t border-[#E4E4E4] bg-white py-6">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-6 text-xs text-[#727A90]">
          <PaySplitLogo />
          <p className="inline-flex items-center gap-1.5">
            <Clock className="h-3.5 w-3.5" /> Automated salary management, built for financial clarity.
          </p>
        </div>
      </footer>
    </div>
  );
}
