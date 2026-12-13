import React, { useEffect, useState } from 'react';
import { Link, NavLink, useNavigate } from 'react-router-dom';
import {
  ArrowLeftRight,
  Bell,
  Check,
  LayoutDashboard,
  LogOut,
  Menu,
  Settings,
  ShieldCheck,
  Sliders,
  Users,
  Wallet,
  X,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { apiRequest } from '../lib/api';
import type { NotificationItem } from '../types/api';
import { formatDateTime } from '../lib/format';

export function PaySplitLogo({ dark = false }: { dark?: boolean }) {
  return (
    <div className="flex items-center gap-2.5">
      <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-[#33A7F5] text-white font-bold shadow-sm">
        P
      </div>
      <span className={`font-[family-name:var(--font-display)] text-lg font-bold tracking-tight ${dark ? 'text-white' : 'text-[#171918]'}`}>
        Paysplit
      </span>
    </div>
  );
}

export function AppLayout({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [notifOpen, setNotifOpen] = useState(false);
  const [notifications, setNotifications] = useState<NotificationItem[]>([]);

  const isAdmin = user?.role === 'admin';

  useEffect(() => {
    if (!user) return;
    apiRequest<{ notifications: NotificationItem[] }>('/api/notifications')
      .then((res) => setNotifications(res.notifications || []))
      .catch(() => {});
  }, [user]);

  const unreadCount = notifications.filter((n) => !n.is_read).length;

  const markRead = async (id: string) => {
    try {
      await apiRequest(`/api/notifications/${id}/read`, { method: 'POST' });
      setNotifications((prev) =>
        prev.map((n) => (id === 'all' || n.id === id ? { ...n, is_read: true } : n)),
      );
    } catch {
      // ignore non-critical notification toggle error
    }
  };

  const navItems = isAdmin
    ? [
        { to: '/admin', label: 'Overview', icon: LayoutDashboard, end: true },
        { to: '/admin/users', label: 'Manage Users', icon: Users },
        { to: '/admin/transactions', label: 'Salary Ledger', icon: ArrowLeftRight },
        { to: '/admin/settings', label: 'Settings', icon: Settings },
      ]
    : [
        { to: '/dashboard', label: 'Dashboard', icon: LayoutDashboard },
        { to: '/transactions', label: 'Transactions', icon: ArrowLeftRight },
        { to: '/destinations', label: 'Destination', icon: Wallet },
        { to: '/split-rules', label: 'Split Rules', icon: Sliders },
        { to: '/kyc', label: 'Verification', icon: ShieldCheck },
        { to: '/settings', label: 'Settings', icon: Settings },
      ];

  const handleLogout = () => {
    logout();
    navigate(isAdmin ? '/admin/login' : '/login');
  };

  const todayLabel = new Date().toLocaleDateString('en-US', {
    weekday: 'long',
    month: 'short',
    day: 'numeric',
  });

  return (
    <div className="min-h-screen bg-[#FAF9F6] text-[#171918]">
      {sidebarOpen && (
        <div
          className="fixed inset-0 z-40 bg-black/40 lg:hidden"
          onClick={() => setSidebarOpen(false)}
          aria-hidden="true"
        />
      )}

      <aside
        aria-label="Primary navigation"
        className={`fixed inset-y-0 left-0 z-50 flex w-64 flex-col border-r border-[#E4E4E4] bg-white transition-transform lg:translate-x-0 ${
          sidebarOpen ? 'translate-x-0' : '-translate-x-full'
        }`}
      >
        <div className="flex h-16 items-center justify-between border-b border-[#E4E4E4] px-5">
          <Link to={isAdmin ? '/admin' : '/dashboard'} className="focus:outline-none">
            <PaySplitLogo />
          </Link>
          <button
            type="button"
            onClick={() => setSidebarOpen(false)}
            aria-label="Close navigation menu"
            className="rounded-lg p-1.5 text-[#555653] hover:bg-[#FAF9F6] lg:hidden"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <nav className="flex-1 space-y-1 p-4">
          {isAdmin && (
            <p className="mb-2 px-3 text-[11px] font-semibold uppercase tracking-wider text-[#727A90]">
              Admin Console
            </p>
          )}
          {navItems.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                onClick={() => setSidebarOpen(false)}
                className={({ isActive }) =>
                  `flex items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-[#33A7F5] ${
                    isActive
                      ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                      : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                  }`
                }
              >
                <Icon className="h-4 w-4 shrink-0" />
                {item.label}
              </NavLink>
            );
          })}
        </nav>

        <div className="border-t border-[#E4E4E4] p-4">
          <div className="mb-3 flex items-center gap-3 rounded-xl bg-[#FAF9F6] px-3 py-2.5">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[#33A7F5] text-sm font-semibold text-white">
              {user?.first_name?.[0] || 'U'}
            </div>
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold text-[#171918]">
                {user?.first_name} {user?.last_name}
              </p>
              <p className="truncate text-xs text-[#727A90]">{user?.email}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={handleLogout}
            className="flex w-full items-center gap-2.5 rounded-xl px-3.5 py-2 text-sm font-medium text-[#C65948] hover:bg-[#F7EDED] focus:outline-none focus:ring-2 focus:ring-[#C65948]"
          >
            <LogOut className="h-4 w-4" />
            Sign out
          </button>
        </div>
      </aside>

      <div className="lg:pl-64">
        <header className="sticky top-0 z-30 flex h-16 items-center justify-between border-b border-[#E4E4E4] bg-white/95 px-4 backdrop-blur sm:px-8">
          <div className="flex items-center gap-3">
            <button
              type="button"
              onClick={() => setSidebarOpen(true)}
              aria-label="Open navigation menu"
              className="rounded-lg border border-[#E4E4E4] p-2 text-[#555653] hover:bg-[#FAF9F6] lg:hidden"
            >
              <Menu className="h-5 w-5" />
            </button>
            <div>
              <h1 className="text-base font-semibold text-[#171918] sm:text-lg">{title}</h1>
              <p className="hidden text-xs text-[#727A90] sm:block">{todayLabel}</p>
            </div>
          </div>

          <div className="relative flex items-center gap-3">
            <button
              type="button"
              onClick={() => setNotifOpen((o) => !o)}
              aria-label={`Notifications (${unreadCount} unread)`}
              className="relative rounded-xl border border-[#E4E4E4] bg-white p-2 text-[#555653] hover:bg-[#FAF9F6] focus:outline-none focus:ring-2 focus:ring-[#33A7F5]"
            >
              <Bell className="h-4 w-4" />
              {unreadCount > 0 && (
                <span className="absolute -right-1 -top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-[#33A7F5] px-1 text-[10px] font-bold text-white">
                  {unreadCount}
                </span>
              )}
            </button>

            {notifOpen && (
              <div className="absolute right-0 top-12 z-50 w-80 rounded-2xl border border-[#E4E4E4] bg-white p-4 shadow-xl">
                <div className="mb-3 flex items-center justify-between">
                  <span className="text-sm font-semibold text-[#171918]">Notifications</span>
                  {unreadCount > 0 && (
                    <button
                      type="button"
                      onClick={() => void markRead('all')}
                      className="inline-flex items-center gap-1 text-xs font-medium text-[#33A7F5] hover:underline"
                    >
                      <Check className="h-3.5 w-3.5" /> Mark all read
                    </button>
                  )}
                </div>
                {notifications.length === 0 ? (
                  <p className="py-6 text-center text-xs text-[#727A90]">No notifications yet.</p>
                ) : (
                  <div className="max-h-72 space-y-2 overflow-y-auto">
                    {notifications.slice(0, 12).map((n) => (
                      <button
                        key={n.id}
                        type="button"
                        onClick={() => void markRead(n.id)}
                        className={`w-full rounded-xl border p-2.5 text-left text-xs transition ${
                          n.is_read
                            ? 'border-transparent bg-[#FAF9F6] text-[#555653]'
                            : 'border-[#BAE2FD] bg-[#EAF6FF]/60 text-[#171918]'
                        }`}
                      >
                        <p className="font-semibold">{n.title}</p>
                        <p className="mt-0.5 leading-relaxed">{n.message}</p>
                        <p className="mt-1 text-[10px] text-[#727A90]">{formatDateTime(n.created_at)}</p>
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}
          </div>
        </header>

        <main className="mx-auto max-w-7xl px-4 py-6 sm:px-8">{children}</main>
      </div>
    </div>
  );
}
