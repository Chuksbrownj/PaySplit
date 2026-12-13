import React, { useEffect, useState } from 'react';
import { Copy, Download } from 'lucide-react';
import { AppLayout } from '../components/Layout';
import { AlertBanner, Card, StatusBadge } from '../components/UI';
import { useAuth } from '../context/AuthContext';
import { apiRequest } from '../lib/api';
import type { KycOverview, NotificationPreferences, UserProfile } from '../types/api';

export function SettingsPage() {
  const { user, refreshProfile } = useAuth();
  const [kyc, setKyc] = useState<KycOverview | null>(null);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const [firstName, setFirstName] = useState(user?.first_name || '');
  const [lastName, setLastName] = useState(user?.last_name || '');
  const [phone, setPhone] = useState(user?.phone_number || '');
  const [payDay, setPayDay] = useState(user?.pay_day_of_month || 25);
  const [timezone, setTimezone] = useState(user?.timezone || 'Africa/Lagos');

  const [prefs, setPrefs] = useState<NotificationPreferences>(
    user?.notification_preferences || {
      email_salary_received: true,
      email_split_receipt: true,
      email_transfer_failed: true,
      email_monthly_summary: true,
    },
  );

  const [pwd, setPwd] = useState({ current_password: '', new_password: '', confirm_password: '' });

  useEffect(() => {
    if (user) {
      setFirstName(user.first_name);
      setLastName(user.last_name);
      setPhone(user.phone_number || '');
      setPayDay(user.pay_day_of_month);
      setTimezone(user.timezone);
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
    try {
      await apiRequest<{ user: UserProfile }>('/api/profile', {
        method: 'PUT',
        body: JSON.stringify({
          first_name: firstName,
          last_name: lastName,
          phone_number: phone || undefined,
          pay_day_of_month: Number(payDay),
          timezone,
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
    try {
      const data = await apiRequest<Record<string, unknown>>('/api/profile/export');
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'paysplit-my-data.json';
      a.click();
      URL.revokeObjectURL(url);
    } catch {
      setError('Failed to export account data.');
    }
  };

  return (
    <AppLayout title="Profile & Settings">
      <div className="space-y-6">
        {error && <AlertBanner variant="error" message={error} />}
        {success && <AlertBanner variant="success" message={success} />}

        <div className="grid gap-6 lg:grid-cols-2">
          <Card>
            <h2 className="mb-4 text-base font-semibold text-[#171918]">Profile & Salary Schedule</h2>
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
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label htmlFor="st-day" className="mb-1 block text-xs font-medium">Expected Salary Day (1–31)</label>
                    <input
                      id="st-day"
                      type="number"
                      min={1}
                      max={31}
                      value={payDay}
                      onChange={(e) => setPayDay(Number(e.target.value))}
                      className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-sm"
                    />
                  </div>
                  <div>
                    <label htmlFor="st-tz" className="mb-1 block text-xs font-medium">Timezone</label>
                    <select
                      id="st-tz"
                      value={timezone}
                      onChange={(e) => setTimezone(e.target.value)}
                      className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3.5 py-2 text-sm"
                    >
                      <option value="Africa/Lagos">Africa/Lagos</option>
                      <option value="UTC">UTC</option>
                      <option value="Europe/London">Europe/London</option>
                      <option value="America/New_York">America/New_York</option>
                    </select>
                  </div>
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
                <input
                  id="pw-curr"
                  type="password"
                  required
                  value={pwd.current_password}
                  onChange={(e) => setPwd({ ...pwd, current_password: e.target.value })}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-sm"
                />
              </div>
              <div>
                <label htmlFor="pw-new" className="mb-1 block text-xs font-medium">New Password</label>
                <input
                  id="pw-new"
                  type="password"
                  required
                  value={pwd.new_password}
                  onChange={(e) => setPwd({ ...pwd, new_password: e.target.value })}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-sm"
                />
              </div>
              <div>
                <label htmlFor="pw-conf" className="mb-1 block text-xs font-medium">Confirm New Password</label>
                <input
                  id="pw-conf"
                  type="password"
                  required
                  value={pwd.confirm_password}
                  onChange={(e) => setPwd({ ...pwd, confirm_password: e.target.value })}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-sm"
                />
              </div>
              <button type="submit" className="rounded-xl bg-[#171918] px-5 py-2.5 text-sm font-semibold text-white">
                Update Password
              </button>
            </form>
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
                <p className="text-sm text-[#727A90]">Complete KYC verification to receive your dedicated salary account.</p>
              )}

              <button
                type="button"
                onClick={handleExportData}
                className="mt-5 inline-flex items-center gap-2 rounded-xl border border-[#E4E4E4] px-4 py-2 text-xs font-semibold hover:bg-[#FAF9F6]"
              >
                <Download className="h-4 w-4" /> Export My Data (JSON)
              </button>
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
