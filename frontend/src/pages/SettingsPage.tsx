import React, { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Copy, Download, LogOut, Moon, Sun } from 'lucide-react';
import { AppLayout } from '../components/Layout';
import { AlertBanner, Card, PasswordInput, StatusBadge } from '../components/UI';
import { useAuth } from '../context/AuthContext';
import { apiRequest, downloadProtectedFile } from '../lib/api';
import { applyTheme, getStoredTheme, type ThemeMode } from '../lib/theme';
import type { KycOverview, NotificationPreferences, UserProfile } from '../types/api';

export function SettingsPage() {
  const { user, refreshProfile, logout } = useAuth();
  const navigate = useNavigate();
  const [kyc, setKyc] = useState<KycOverview | null>(null);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const [firstName, setFirstName] = useState(user?.first_name || '');
  const [lastName, setLastName] = useState(user?.last_name || '');
  const [phone, setPhone] = useState(user?.phone_number || '');
  const [payDay, setPayDay] = useState(String(user?.pay_day_of_month || 25));

  const [prefs, setPrefs] = useState<NotificationPreferences>(
    user?.notification_preferences || {
      email_salary_received: true,
      email_split_receipt: true,
      email_transfer_failed: true,
      email_monthly_summary: true,
    },
  );

  const [pwd, setPwd] = useState({ current_password: '', new_password: '', confirm_password: '' });
  const [theme, setTheme] = useState<ThemeMode>(() => getStoredTheme());

  const handleToggleTheme = () => {
    const next: ThemeMode = theme === 'dark' ? 'light' : 'dark';
    setTheme(next);
    applyTheme(next);
  };

  useEffect(() => {
    if (user) {
      setFirstName(user.first_name);
      setLastName(user.last_name);
      setPhone(user.phone_number || '');
      setPayDay(String(user.pay_day_of_month || 25));
      setPrefs(user.notification_preferences);
    }
    if (user?.role !== 'admin') {
      apiRequest<KycOverview>('/api/kyc/status').then(setKyc).catch(() => {});
    }
  }, [user]);

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    const parsedDay = Number(payDay);
    if (user?.role !== 'admin' && (!payDay.trim() || !Number.isInteger(parsedDay) || parsedDay < 1 || parsedDay > 31)) {
      setError('Expected Salary Day must be between 1 and 31.');
      return;
    }
    try {
      await apiRequest<{ user: UserProfile }>('/api/profile', {
        method: 'PUT',
        body: JSON.stringify({
          first_name: firstName,
          last_name: lastName,
          phone_number: phone || undefined,
          pay_day_of_month: user?.role === 'admin' ? undefined : parsedDay,
        }),
      });
      await refreshProfile();
      setSuccess('Profile settings updated.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update profile');
    }
  };

  const handleSavePrefs = async (next: NotificationPreferences) => {
    setPrefs(next);
    setError('');
    try {
      await apiRequest('/api/profile/notifications', {
        method: 'PUT',
        body: JSON.stringify(next),
      });
      await refreshProfile();
      setSuccess('Notification preferences updated.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save preferences');
    }
  };

  const handlePasswordChange = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    try {
      await apiRequest('/api/auth/change-password', {
        method: 'POST',
        body: JSON.stringify(pwd),
      });
      setPwd({ current_password: '', new_password: '', confirm_password: '' });
      setSuccess('Password changed successfully.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to change password');
    }
  };

  const handleExportData = async () => {
    setError('');
    setSuccess('');
    try {
      await downloadProtectedFile('/api/profile/export', 'paysplit-my-data.json');
      setSuccess('Your account data export has been downloaded.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to export account data');
    }
  };

  const handleLogout = () => {
    const isAdmin = user?.role === 'admin';
    logout();
    navigate(isAdmin ? '/admin/login' : '/login');
  };

  return (
    <AppLayout title="Settings">
      <div className="space-y-6">
        {user?.role !== 'admin' && (
          <div className="inline-flex rounded-xl border border-[#E4E4E4] bg-white p-1">
            <Link
              to="/settings"
              className="rounded-lg bg-[#EAF6FF] px-4 py-2 text-sm font-semibold text-[#17415D]"
            >
              Profile & Preferences
            </Link>
            <Link
              to="/kyc"
              className="inline-flex items-center gap-1.5 rounded-lg px-4 py-2 text-sm font-medium text-[#555653] hover:text-[#171918]"
            >
              Verification
              {user?.kyc_status !== 'approved' && (
                <span className="h-2 w-2 rounded-full bg-[#FF9538]" />
              )}
            </Link>
          </div>
        )}

        {error && <AlertBanner variant="error" message={error} />}
        {success && <AlertBanner variant="success" message={success} />}

        <Card>
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-3.5">
              <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-[#33A7F5] text-base font-semibold text-white">
                {user?.first_name?.[0] || 'U'}
              </div>
              <div className="min-w-0">
                <p className="truncate text-base font-semibold text-[#171918]">
                  {user?.first_name} {user?.last_name}
                </p>
                <p className="truncate text-xs text-[#727A90]">{user?.email}</p>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <button
                type="button"
                onClick={handleToggleTheme}
                aria-label="Toggle dark mode"
                className="inline-flex items-center gap-2 rounded-xl border border-[#E4E4E4] bg-[#FAF9F6] px-4 py-2 text-sm font-semibold text-[#171918] hover:bg-white"
              >
                {theme === 'dark' ? <Sun className="h-4 w-4 text-[#FF9538]" /> : <Moon className="h-4 w-4 text-[#33A7F5]" />}
                {theme === 'dark' ? 'Light Mode' : 'Dark Mode'}
              </button>
              <button
                type="button"
                onClick={handleLogout}
                className="inline-flex items-center gap-2 rounded-xl border border-[#ECCACA] bg-[#F7EDED] px-4 py-2 text-sm font-semibold text-[#C65948] hover:bg-[#f2dede]"
              >
                <LogOut className="h-4 w-4" />
                Sign out
              </button>
            </div>
          </div>
        </Card>

        <div className="grid gap-6 lg:grid-cols-2">
          <Card>
            <h2 className="mb-4 text-base font-semibold text-[#171918]">
              {user?.role === 'admin' ? 'Admin Profile' : 'Profile & Salary Schedule'}
            </h2>
            <form onSubmit={handleSaveProfile} className="space-y-4">
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label htmlFor="st-first" className="mb-1 block text-xs font-medium">First name</label>
                  <input
                    id="st-first"
                    required
                    value={firstName}
                    onChange={(e) => setFirstName(e.target.value)}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-sm"
                  />
                </div>
                <div>
                  <label htmlFor="st-last" className="mb-1 block text-xs font-medium">Last name</label>
                  <input
                    id="st-last"
                    required
                    value={lastName}
                    onChange={(e) => setLastName(e.target.value)}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-sm"
                  />
                </div>
              </div>
              <div>
                <label htmlFor="st-phone" className="mb-1 block text-xs font-medium">Phone number</label>
                <input
                  id="st-phone"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-sm"
                />
              </div>
              {user?.role !== 'admin' && (
                <div>
                  <label htmlFor="st-day" className="mb-1 block text-xs font-medium">Expected Salary Day (1–31)</label>
                  <input
                    id="st-day"
                    type="text"
                    inputMode="numeric"
                    maxLength={2}
                    placeholder="e.g. 25"
                    required
                    value={payDay}
                    onChange={(e) => setPayDay(e.target.value.replace(/\D/g, '').slice(0, 2))}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-sm"
                  />
                </div>
              )}
              <button type="submit" className="rounded-xl bg-[#33A7F5] px-5 py-2.5 text-sm font-semibold text-white">
                Save Changes
              </button>
            </form>
          </Card>

          <Card>
            <h2 className="mb-4 text-base font-semibold text-[#171918]">Security & Password</h2>
            <form onSubmit={handlePasswordChange} className="space-y-3">
              <div>
                <label htmlFor="pw-curr" className="mb-1 block text-xs font-medium">Current Password</label>
                <PasswordInput
                  id="pw-curr"
                  required
                  value={pwd.current_password}
                  onChange={(e) => setPwd({ ...pwd, current_password: e.target.value })}
                  className="py-2"
                />
              </div>
              <div>
                <label htmlFor="pw-new" className="mb-1 block text-xs font-medium">New Password</label>
                <PasswordInput
                  id="pw-new"
                  required
                  value={pwd.new_password}
                  onChange={(e) => setPwd({ ...pwd, new_password: e.target.value })}
                  className="py-2"
                />
              </div>
              <div>
                <label htmlFor="pw-conf" className="mb-1 block text-xs font-medium">Confirm New Password</label>
                <PasswordInput
                  id="pw-conf"
                  required
                  value={pwd.confirm_password}
                  onChange={(e) => setPwd({ ...pwd, confirm_password: e.target.value })}
                  className="py-2"
                />
              </div>
              <button type="submit" className="rounded-xl bg-[#171918] px-5 py-2.5 text-sm font-semibold text-white">
                Update Password
              </button>
            </form>
            {user?.role !== 'admin' && (
              <div className="mt-5 border-t border-[#E4E4E4] pt-4">
                <button
                  type="button"
                  onClick={() => void handleExportData()}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-[#D0D5DD] px-4 py-2 text-xs font-semibold text-[#171918] hover:bg-[#FAF9F6]"
                >
                  <Download className="h-3.5 w-3.5 text-[#33A7F5]" /> Export My Account Data (JSON)
                </button>
              </div>
            )}
          </Card>
        </div>

        {user?.role !== 'admin' && (
          <div className="grid gap-6 lg:grid-cols-2">
            <Card>
              <h2 className="mb-3 text-base font-semibold text-[#171918]">Dedicated Salary Account & Verification</h2>
              <div className="mb-3 flex items-center gap-2 text-sm">
                <span>KYC Status:</span>
                <StatusBadge status={user?.kyc_status || 'unverified'} />
              </div>
              {kyc?.salary_account ? (
                <div className="flex items-center justify-between rounded-xl bg-[#EAF6FF] p-4 text-sm text-[#17415D]">
                  <div>
                    <p className="font-mono text-lg font-bold">{kyc.salary_account.virtual_account_number}</p>
                    <p className="text-xs">{kyc.salary_account.virtual_bank_name}</p>
                  </div>
                  <button
                    type="button"
                    onClick={() => void navigator.clipboard.writeText(kyc.salary_account!.virtual_account_number)}
                    className="inline-flex items-center gap-1 rounded-lg bg-white px-3 py-1.5 text-xs font-semibold"
                  >
                    <Copy className="h-3.5 w-3.5" /> Copy
                  </button>
                </div>
              ) : (
                <p className="text-sm text-[#727A90]">
                  Complete{' '}
                  <Link to="/kyc" className="font-semibold text-[#33A7F5] hover:underline">
                    identity verification
                  </Link>{' '}
                  to receive your dedicated salary account.
                </p>
              )}
            </Card>

            <Card>
              <h2 className="mb-3 text-base font-semibold text-[#171918]">Email Notification Preferences</h2>
              <p className="mb-4 text-xs text-[#727A90]">
                Mandatory security and verification notices remain active. Configure optional salary and split emails below:
              </p>
              <div className="space-y-3 text-sm">
                {[
                  { key: 'email_salary_received', label: 'Salary received alerts' },
                  { key: 'email_split_receipt', label: 'Disbursement receipts' },
                  { key: 'email_transfer_failed', label: 'Failed transfer alerts' },
                  { key: 'email_monthly_summary', label: 'Monthly split summary' },
                ].map((item) => {
                  const k = item.key as keyof NotificationPreferences;
                  return (
                    <label key={item.key} className="flex items-center justify-between rounded-xl border border-[#E4E4E4] px-4 py-2.5">
                      <span>{item.label}</span>
                      <input
                        type="checkbox"
                        checked={prefs[k]}
                        onChange={(e) => void handleSavePrefs({ ...prefs, [k]: e.target.checked })}
                        className="h-4 w-4 accent-[#33A7F5]"
                      />
                    </label>
                  );
                })}
              </div>
            </Card>
          </div>
        )}
      </div>
    </AppLayout>
  );
}
