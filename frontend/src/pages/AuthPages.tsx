import React, { useEffect, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { Eye, EyeOff } from 'lucide-react';
import { apiRequest } from '../lib/api';
import { useAuth } from '../context/AuthContext';
import type { UserProfile } from '../types/api';
import { AlertBanner } from '../components/UI';
import { PaySplitLogo } from '../components/Layout';

function AuthShell({
  title,
  subtitle,
  children,
}: {
  title: string;
  subtitle: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-[#FAF9F6] px-4 py-10">
      <Link to="/" className="mb-6">
        <PaySplitLogo />
      </Link>
      <div className="w-full max-w-md rounded-2xl border border-[#E4E4E4] bg-white p-7 shadow-sm">
        <h1 className="font-[family-name:var(--font-display)] text-2xl font-bold text-[#171918]">{title}</h1>
        <p className="mt-1 text-sm text-[#555653]">{subtitle}</p>
        <div className="mt-6">{children}</div>
      </div>
    </div>
  );
}

export function RegisterPage() {
  const navigate = useNavigate();
  const [form, setForm] = useState({
    first_name: '',
    last_name: '',
    email: '',
    password: '',
    confirm_password: '',
  });
  const [showPwd, setShowPwd] = useState(false);
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (form.password !== form.confirm_password) {
      setError('Password and confirm password do not match.');
      return;
    }
    setSubmitting(true);
    try {
      await apiRequest('/api/auth/register', {
        method: 'POST',
        body: JSON.stringify(form),
      });
      navigate(`/verify-email?email=${encodeURIComponent(form.email)}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Registration failed');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AuthShell title="Create your PaySplit account" subtitle="Automate your salary splits in minutes.">
      <form onSubmit={handleSubmit} className="space-y-4">
        {error && <AlertBanner variant="error" message={error} />}
        <div className="grid grid-cols-2 gap-3">
          <div>
            <label htmlFor="reg-first" className="mb-1 block text-xs font-medium text-[#171918]">
              First name *
            </label>
            <input
              id="reg-first"
              required
              value={form.first_name}
              onChange={(e) => setForm({ ...form, first_name: e.target.value })}
              className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
            />
          </div>
          <div>
            <label htmlFor="reg-last" className="mb-1 block text-xs font-medium text-[#171918]">
              Last name *
            </label>
            <input
              id="reg-last"
              required
              value={form.last_name}
              onChange={(e) => setForm({ ...form, last_name: e.target.value })}
              className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
            />
          </div>
        </div>
        <div>
          <label htmlFor="reg-email" className="mb-1 block text-xs font-medium text-[#171918]">
            Email address *
          </label>
          <input
            id="reg-email"
            type="email"
            required
            value={form.email}
            onChange={(e) => setForm({ ...form, email: e.target.value })}
            className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
          />
        </div>
        <div>
          <label htmlFor="reg-pass" className="mb-1 block text-xs font-medium text-[#171918]">
            Password *
          </label>
          <div className="relative">
            <input
              id="reg-pass"
              type={showPwd ? 'text' : 'password'}
              required
              minLength={8}
              value={form.password}
              onChange={(e) => setForm({ ...form, password: e.target.value })}
              className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 pr-10 text-sm focus:border-[#33A7F5] focus:outline-none"
            />
            <button
              type="button"
              onClick={() => setShowPwd((v) => !v)}
              aria-label={showPwd ? 'Hide password' : 'Show password'}
              className="absolute right-3 top-2.5 text-[#727A90]"
            >
              {showPwd ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>
          <p className="mt-1 text-[11px] text-[#727A90]">
            Must be at least 8 characters with uppercase, lowercase, and a number.
          </p>
        </div>
        <div>
          <label htmlFor="reg-confirm" className="mb-1 block text-xs font-medium text-[#171918]">
            Confirm password *
          </label>
          <input
            id="reg-confirm"
            type={showPwd ? 'text' : 'password'}
            required
            value={form.confirm_password}
            onChange={(e) => setForm({ ...form, confirm_password: e.target.value })}
            className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
          />
        </div>
        <button
          type="submit"
          disabled={submitting}
          className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white hover:bg-[#2393df] disabled:opacity-60"
        >
          {submitting ? 'Creating account...' : 'Create account'}
        </button>
        <p className="text-center text-xs text-[#555653]">
          Already have an account?{' '}
          <Link to="/login" className="font-semibold text-[#33A7F5] hover:underline">
            Sign in
          </Link>
        </p>
      </form>
    </AuthShell>
  );
}

export function VerifyEmailPage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const { setSession } = useAuth();
  const [email, setEmail] = useState(params.get('email') || '');
  const [code, setCode] = useState('');
  const [error, setError] = useState('');
  const [info, setInfo] = useState('');
  const [loading, setLoading] = useState(false);

  const handleVerify = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setInfo('');
    setLoading(true);
    try {
      const res = await apiRequest<{ token: string; user: UserProfile }>('/api/auth/verify-email', {
        method: 'POST',
        body: JSON.stringify({ email, code }),
      });
      setSession(res.token, res.user);
      navigate('/kyc');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Verification failed');
    } finally {
      setLoading(false);
    }
  };

  const handleResend = async () => {
    setError('');
    setInfo('');
    try {
      const res = await apiRequest<{ message: string }>('/api/auth/resend-verification', {
        method: 'POST',
        body: JSON.stringify({ email }),
      });
      setInfo(res.message);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not resend code');
    }
  };

  return (
    <AuthShell title="Verify your email" subtitle="Enter the 6-digit verification code sent to your inbox.">
      <form onSubmit={handleVerify} className="space-y-4">
        {error && <AlertBanner variant="error" message={error} />}
        {info && <AlertBanner variant="success" message={info} />}
        <div>
          <label htmlFor="ver-email" className="mb-1 block text-xs font-medium text-[#171918]">
            Email address
          </label>
          <input
            id="ver-email"
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
          />
        </div>
        <div>
          <label htmlFor="ver-code" className="mb-1 block text-xs font-medium text-[#171918]">
            6-digit verification code
          </label>
          <input
            id="ver-code"
            required
            maxLength={6}
            placeholder="123456"
            value={code}
            onChange={(e) => setCode(e.target.value)}
            className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-center font-mono text-lg tracking-widest focus:border-[#33A7F5] focus:outline-none"
          />
        </div>
        <button
          type="submit"
          disabled={loading}
          className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white hover:bg-[#2393df] disabled:opacity-60"
        >
          {loading ? 'Verifying...' : 'Verify & Continue'}
        </button>
        <div className="flex items-center justify-between text-xs">
          <button type="button" onClick={handleResend} className="font-semibold text-[#33A7F5] hover:underline">
            Resend code
          </button>
          <Link to="/login" className="text-[#555653] hover:underline">
            Back to Sign in
          </Link>
        </div>
      </form>
    </AuthShell>
  );
}

export function LoginPage({ adminMode = false }: { adminMode?: boolean }) {
  const navigate = useNavigate();
  const { setSession } = useAuth();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  // Clear credentials when switching between customer and admin login.
  useEffect(() => {
    setEmail('');
    setPassword('');
    setError('');
  }, [adminMode]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const res = await apiRequest<{ token: string; user: UserProfile }>('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ email, password }),
      });
      if (adminMode && res.user.role !== 'admin') {
        setError('This portal is restricted to PaySplit administrators.');
        setLoading(false);
        return;
      }
      setSession(res.token, res.user);
      navigate(res.user.role === 'admin' ? '/admin' : '/dashboard');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Login failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthShell
      title={adminMode ? 'Admin Sign In' : 'Welcome back'}
      subtitle={adminMode ? 'Sign in to the PaySplit Administrator Console.' : 'Sign in to manage your salary splits and wallets.'}
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        {error && <AlertBanner variant="error" message={error} />}
        <div>
          <label htmlFor="login-email" className="mb-1 block text-xs font-medium text-[#171918]">
            Email address
          </label>
          <input
            id="login-email"
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
          />
        </div>
        <div>
          <label htmlFor="login-password" className="mb-1 block text-xs font-medium text-[#171918]">
            Password
          </label>
          <input
            id="login-password"
            type="password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
          />
        </div>
        <div className="flex items-center justify-between text-xs">
          <Link to="/forgot-password" className="font-medium text-[#33A7F5] hover:underline">
            Forgot password?
          </Link>
          {!adminMode ? (
            <Link to="/verify-email" className="text-[#555653] hover:underline">
              Verify email
            </Link>
          ) : (
            <Link to="/login" className="text-[#555653] hover:underline">
              Customer sign in
            </Link>
          )}
        </div>
        <button
          type="submit"
          disabled={loading}
          className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white hover:bg-[#2393df] disabled:opacity-60"
        >
          {loading ? 'Signing in...' : 'Sign in'}
        </button>
        {!adminMode && (
          <p className="text-center text-xs text-[#555653]">
            New to PaySplit?{' '}
            <Link to="/register" className="font-semibold text-[#33A7F5] hover:underline">
              Create an account
            </Link>
          </p>
        )}
      </form>
    </AuthShell>
  );
}

export function ForgotPasswordPage() {
  const navigate = useNavigate();
  const [step, setStep] = useState<'request' | 'reset'>('request');
  const [email, setEmail] = useState('');
  const [code, setCode] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');
  const [info, setInfo] = useState('');
  const [loading, setLoading] = useState(false);

  const handleRequest = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const res = await apiRequest<{ message: string }>('/api/auth/forgot-password', {
        method: 'POST',
        body: JSON.stringify({ email }),
      });
      setInfo(res.message);
      setStep('reset');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Request failed');
    } finally {
      setLoading(false);
    }
  };

  const handleReset = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      await apiRequest('/api/auth/reset-password', {
        method: 'POST',
        body: JSON.stringify({
          email,
          code,
          new_password: newPassword,
          confirm_password: confirmPassword,
        }),
      });
      navigate('/login');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Reset failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthShell title="Reset your password" subtitle="Enter your email to receive a 6-digit reset code.">
      {step === 'request' ? (
        <form onSubmit={handleRequest} className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          <div>
            <label htmlFor="fp-email" className="mb-1 block text-xs font-medium text-[#171918]">
              Email address
            </label>
            <input
              id="fp-email"
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
            />
          </div>
          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white hover:bg-[#2393df]"
          >
            {loading ? 'Sending code...' : 'Send Reset Code'}
          </button>
        </form>
      ) : (
        <form onSubmit={handleReset} className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          {info && <AlertBanner variant="info" message={info} />}
          <div>
            <label htmlFor="rp-code" className="mb-1 block text-xs font-medium text-[#171918]">
              6-digit reset code
            </label>
            <input
              id="rp-code"
              required
              maxLength={6}
              value={code}
              onChange={(e) => setCode(e.target.value)}
              className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
            />
          </div>
          <div>
            <label htmlFor="rp-pass" className="mb-1 block text-xs font-medium text-[#171918]">
              New password
            </label>
            <input
              id="rp-pass"
              type="password"
              required
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
            />
          </div>
          <div>
            <label htmlFor="rp-confirm" className="mb-1 block text-xs font-medium text-[#171918]">
              Confirm new password
            </label>
            <input
              id="rp-confirm"
              type="password"
              required
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm focus:border-[#33A7F5] focus:outline-none"
            />
          </div>
          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white hover:bg-[#2393df]"
          >
            {loading ? 'Updating password...' : 'Update Password'}
          </button>
        </form>
      )}
    </AuthShell>
  );
}
