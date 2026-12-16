import React from 'react';
import { AlertCircle, ArrowLeft, CheckCircle2, Clock, Eye, EyeOff, Inbox, Loader2 } from 'lucide-react';

// Password input with an independent visibility toggle button.
export function PasswordInput({
  className = '',
  ...props
}: Omit<React.InputHTMLAttributes<HTMLInputElement>, 'type'>) {
  const [visible, setVisible] = React.useState(false);
  return (
    <div className="relative">
      <input
        {...props}
        type={visible ? 'text' : 'password'}
        className={`w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 pr-10 text-sm focus:border-[#33A7F5] focus:outline-none ${className}`}
      />
      <button
        type="button"
        onClick={() => setVisible((v) => !v)}
        aria-label={visible ? 'Hide password' : 'Show password'}
        className="absolute inset-y-0 right-0 flex items-center px-3 text-[#727A90] hover:text-[#171918]"
      >
        {visible ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
      </button>
    </div>
  );
}

export function StatusBadge({ status }: { status: string }) {
  const s = status.toLowerCase();
  let cls = 'bg-slate-100 text-slate-700 border-slate-200';
  const label = s === 'partial' ? 'Partially Completed' : status.replace(/_/g, ' ');

  if (['approved', 'success', 'completed', 'active', 'allocated', 'confirmed', 'verified'].includes(s)) {
    cls = 'bg-[#EEF5F0] text-[#0F9523] border-[#CBE5D1]';
  } else if (['pending', 'processing', 'in_review', 'in_progress', 'retrying'].includes(s)) {
    cls = 'bg-[#FFF5EB] text-[#C86609] border-[#FED7AA]';
  } else if (['action_required', 'partial', 'paused', 'reverification_required', 'skipped'].includes(s)) {
    cls = 'bg-[#EAF6FF] text-[#17415D] border-[#BAE2FD]';
  } else if (['rejected', 'failed', 'reversed', 'unverified'].includes(s)) {
    cls = 'bg-[#F7EDED] text-[#C65948] border-[#ECCACA]';
  }

  return (
    <span className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs font-medium capitalize ${cls}`}>
      {label}
    </span>
  );
}

export function Card({
  children,
  className = '',
  onClick,
}: {
  children: React.ReactNode;
  className?: string;
  onClick?: () => void;
}) {
  return (
    <div
      onClick={onClick}
      role={onClick ? 'button' : undefined}
      tabIndex={onClick ? 0 : undefined}
      onKeyDown={
        onClick
          ? (e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                onClick();
              }
            }
          : undefined
      }
      className={`rounded-2xl border border-[#E4E4E4] bg-white p-5 shadow-[0_1px_2px_rgba(0,0,0,0.03)] ${
        onClick ? 'cursor-pointer transition hover:border-[#33A7F5] hover:shadow-md focus:outline-none focus:ring-2 focus:ring-[#33A7F5]' : ''
      } ${className}`}
    >
      {children}
    </div>
  );
}

export function LoadingState({ message = 'Loading...' }: { message?: string }) {
  return (
    <div role="status" className="flex flex-col items-center justify-center gap-3 py-14 text-[#555653]">
      <Loader2 className="h-7 w-7 animate-spin text-[#33A7F5]" />
      <p className="text-sm font-medium">{message}</p>
    </div>
  );
}

export function EmptyState({
  title,
  description,
  action,
  icon,
}: {
  title: string;
  description: string;
  action?: React.ReactNode;
  icon?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-[#D0D5DD] bg-white px-6 py-12 text-center">
      <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-[#EAF6FF] text-[#33A7F5]">
        {icon ?? <Inbox className="h-6 w-6" />}
      </div>
      <h3 className="text-base font-semibold text-[#171918]">{title}</h3>
      <p className="mt-1 max-w-md text-sm text-[#555653]">{description}</p>
      {action && <div className="mt-4">{action}</div>}
    </div>
  );
}

export function AlertBanner({
  variant = 'info',
  title,
  message,
  action,
}: {
  variant?: 'info' | 'warning' | 'error' | 'success';
  title?: string;
  message: string;
  action?: React.ReactNode;
}) {
  const styles = {
    info: 'border-[#BAE2FD] bg-[#EAF6FF] text-[#17415D]',
    warning: 'border-[#FED7AA] bg-[#FFF5EB] text-[#9A4B04]',
    error: 'border-[#ECCACA] bg-[#F7EDED] text-[#9B2C20]',
    success: 'border-[#CBE5D1] bg-[#EEF5F0] text-[#0F6E1B]',
  }[variant];

  const Icon = variant === 'success' ? CheckCircle2 : variant === 'warning' ? Clock : AlertCircle;

  return (
    <div role="alert" className={`flex flex-wrap items-center justify-between gap-3 rounded-xl border px-4 py-3 text-sm ${styles}`}>
      <div className="flex items-start gap-2.5">
        <Icon className="mt-0.5 h-4 w-4 shrink-0" />
        <div>
          {title && <p className="font-semibold">{title}</p>}
          <p>{message}</p>
        </div>
      </div>
      {action && <div>{action}</div>}
    </div>
  );
}

export function SubPageView({
  title,
  backLabel,
  onBack,
  children,
}: {
  title: string;
  backLabel: string;
  onBack: () => void;
  children: React.ReactNode;
}) {
  return (
    <div className="mx-auto max-w-2xl space-y-5">
      <button
        type="button"
        onClick={onBack}
        className="inline-flex items-center gap-1.5 rounded-xl border border-[#E4E4E4] bg-white px-3.5 py-2 text-xs font-semibold text-[#555653] hover:bg-[#FAF9F6]"
      >
        <ArrowLeft className="h-3.5 w-3.5" /> {backLabel}
      </button>
      <Card>
        <h2 className="mb-5 text-lg font-bold text-[#171918]">{title}</h2>
        {children}
      </Card>
    </div>
  );
}

// Catch unexpected React render errors and show a recovery screen.
export class ErrorBoundary extends React.Component<
  { children: React.ReactNode },
  { hasError: boolean }
> {
  constructor(props: { children: React.ReactNode }) {
    super(props);
    this.state = { hasError: false };
  }

  static getDerivedStateFromError(): { hasError: boolean } {
    return { hasError: true };
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="flex min-h-screen flex-col items-center justify-center bg-[#FAF9F6] px-6 text-center">
          <div className="max-w-md rounded-2xl border border-[#E4E4E4] bg-white p-8 shadow-sm">
            <h1 className="text-lg font-bold text-[#171918]">Something went wrong</h1>
            <p className="mt-2 text-sm text-[#555653]">
              An unexpected display error occurred. Your account and balances are safe.
            </p>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="mt-5 rounded-xl bg-[#33A7F5] px-5 py-2.5 text-sm font-semibold text-white hover:bg-[#2393df]"
            >
              Reload Page
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
