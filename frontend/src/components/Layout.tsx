import React, { useEffect, useRef, useState } from 'react';
import { Link, NavLink, useLocation } from 'react-router-dom';
import {
  ArrowLeftRight,
  Bell,
  Check,
  ChevronDown,
  LayoutDashboard,
  Settings,
  ShieldCheck,
  Sliders,
  Users,
  Wallet,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { apiRequest } from '../lib/api';
import type { NotificationItem } from '../types/api';
import { formatDateTime } from '../lib/format';

export function PaySplitLogo({ dark = false, iconOnly = false }: { dark?: boolean; iconOnly?: boolean }) {
  return (
    <div className="flex items-center gap-[9px]">
      <img
        src="/paysplit-logo.svg"
        alt="Paysplit"
        width={30}
        height={30}
        className="h-[30px] w-[30px] shrink-0"
      />
      {!iconOnly && (
        <span
          className={`font-medium text-[16px] leading-normal tracking-tight whitespace-nowrap ${
            dark ? 'text-white' : 'text-[#171918]'
          }`}
        >
          Paysplit
        </span>
      )}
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
  const { user } = useAuth();
  const location = useLocation();
  const [sidebarHovered, setSidebarHovered] = useState(false);
  const [notifOpen, setNotifOpen] = useState(false);
  const [notifications, setNotifications] = useState<NotificationItem[]>([]);
  const [openGroup, setOpenGroup] = useState<'destinations' | 'settings' | null>(null);
  const navRef = useRef<HTMLElement | null>(null);

  const isAdmin = user?.role === 'admin';
  const kycIncomplete = !isAdmin && user?.kyc_status !== 'approved';
  const activeDestTab = new URLSearchParams(location.search).get('tab') === 'beneficiaries' ? 'beneficiaries' : 'wallets';
  const isExpanded = sidebarHovered;
  const destOpen = isExpanded && openGroup === 'destinations';
  const settingsOpen = isExpanded && openGroup === 'settings';

  const closeMenu = () => {
    setOpenGroup(null);
    setSidebarHovered(false);
  };

  // Auto-close sidebar and sub-menus on route navigation.
  useEffect(() => {
    setOpenGroup(null);
    setSidebarHovered(false);
  }, [location.pathname, location.search]);

  // Auto-close sidebar and sub-menus when clicking outside.
  useEffect(() => {
    const handleClickOutside = (e: MouseEvent) => {
      if (navRef.current && !navRef.current.contains(e.target as Node)) {
        setOpenGroup(null);
        setSidebarHovered(false);
      }
    };
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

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

  const adminNavItems = [
    { to: '/admin', label: 'Overview', icon: LayoutDashboard, end: true },
    { to: '/admin/users', label: 'Manage Users', icon: Users },
    { to: '/admin/transactions', label: 'Salary Ledger', icon: ArrowLeftRight },
    { to: '/admin/settings', label: 'Settings', icon: Settings },
  ];

  const todayLabel = new Date().toLocaleDateString('en-US', {
    weekday: 'long',
    month: 'short',
    day: 'numeric',
  });

  return (
    <div className="min-h-screen bg-[#FAF9F6] text-[#171918]">
      <aside
        ref={navRef}
        aria-label="Primary navigation"
        onMouseEnter={() => setSidebarHovered(true)}
        onMouseLeave={() => {
          setSidebarHovered(false);
          setOpenGroup(null);
        }}
        className={`fixed inset-y-0 left-0 z-50 hidden flex-col overflow-hidden border-r border-[#E4E4E4] bg-white transition-all duration-200 lg:flex ${
          isExpanded ? 'w-64 shadow-xl' : 'w-[72px]'
        }`}
      >
        <div className={`flex h-16 items-center border-b border-[#E4E4E4] ${isExpanded ? 'justify-between px-5' : 'justify-center px-3'}`}>
          <Link to={isAdmin ? '/admin' : '/dashboard'} onClick={closeMenu} className="focus:outline-none">
            <PaySplitLogo iconOnly={!isExpanded} />
          </Link>
        </div>

        <nav className={`flex-1 space-y-1 overflow-y-auto ${isExpanded ? 'p-4' : 'p-3'}`}>
          {isAdmin ? (
            <>
              {isExpanded && (
                <p className="mb-2 px-3 text-[11px] font-semibold uppercase tracking-wider text-[#727A90]">
                  Admin Console
                </p>
              )}
              {adminNavItems.map((item) => {
                const Icon = item.icon;
                return (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    end={item.end}
                    title={item.label}
                    onClick={closeMenu}
                    className={({ isActive }) =>
                      `flex items-center rounded-xl py-2.5 text-sm font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-[#33A7F5] ${
                        isExpanded ? 'gap-3 px-3.5' : 'justify-center px-2'
                      } ${
                        isActive
                          ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                          : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                      }`
                    }
                  >
                    <Icon className="h-4 w-4 shrink-0" />
                    {isExpanded && <span className="truncate">{item.label}</span>}
                  </NavLink>
                );
              })}
            </>
          ) : (
            <>
              <NavLink
                to="/dashboard"
                title="Dashboard"
                onClick={closeMenu}
                className={({ isActive }) =>
                  `flex items-center rounded-xl py-2.5 text-sm font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-[#33A7F5] ${
                    isExpanded ? 'gap-3 px-3.5' : 'justify-center px-2'
                  } ${
                    isActive
                      ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                      : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                  }`
                }
              >
                <LayoutDashboard className="h-4 w-4 shrink-0" />
                {isExpanded && <span className="truncate">Dashboard</span>}
              </NavLink>

              <div>
                <button
                  type="button"
                  title="Destinations"
                  onClick={() => {
                    if (!isExpanded) setSidebarHovered(true);
                    setOpenGroup((g) => (g === 'destinations' ? null : 'destinations'));
                  }}
                  className={`flex w-full items-center rounded-xl py-2.5 text-sm font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-[#33A7F5] ${
                    isExpanded ? 'justify-between px-3.5' : 'justify-center px-2'
                  } ${
                    location.pathname === '/destinations'
                      ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                      : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                  }`}
                >
                  <span className="flex items-center gap-3">
                    <Wallet className="h-4 w-4 shrink-0" />
                    {isExpanded && <span className="truncate">Destinations</span>}
                  </span>
                  {isExpanded && (
                    <ChevronDown className={`h-4 w-4 transition-transform ${destOpen ? 'rotate-180' : ''}`} />
                  )}
                </button>
                {destOpen && (
                  <div className="mt-1 space-y-1 pl-7">
                    <Link
                      to="/destinations?tab=wallets"
                      onClick={closeMenu}
                      className={`flex items-center gap-2.5 rounded-xl px-3 py-2 text-sm transition-colors ${
                        location.pathname === '/destinations' && activeDestTab === 'wallets'
                          ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                          : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                      }`}
                    >
                      <Wallet className="h-3.5 w-3.5 shrink-0" />
                      Wallets
                    </Link>
                    <Link
                      to="/destinations?tab=beneficiaries"
                      onClick={closeMenu}
                      className={`flex items-center gap-2.5 rounded-xl px-3 py-2 text-sm transition-colors ${
                        location.pathname === '/destinations' && activeDestTab === 'beneficiaries'
                          ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                          : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                      }`}
                    >
                      <Users className="h-3.5 w-3.5 shrink-0" />
                      Beneficiaries
                    </Link>
                  </div>
                )}
              </div>

              <NavLink
                to="/split-rules"
                title="Split Rules"
                onClick={closeMenu}
                className={({ isActive }) =>
                  `flex items-center rounded-xl py-2.5 text-sm font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-[#33A7F5] ${
                    isExpanded ? 'gap-3 px-3.5' : 'justify-center px-2'
                  } ${
                    isActive
                      ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                      : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                  }`
                }
              >
                <Sliders className="h-4 w-4 shrink-0" />
                {isExpanded && <span className="truncate">Split Rules</span>}
              </NavLink>

              <NavLink
                to="/transactions"
                title="Transactions"
                onClick={closeMenu}
                className={({ isActive }) =>
                  `flex items-center rounded-xl py-2.5 text-sm font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-[#33A7F5] ${
                    isExpanded ? 'gap-3 px-3.5' : 'justify-center px-2'
                  } ${
                    isActive
                      ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                      : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                  }`
                }
              >
                <ArrowLeftRight className="h-4 w-4 shrink-0" />
                {isExpanded && <span className="truncate">Transactions</span>}
              </NavLink>

              <div>
                <button
                  type="button"
                  title="Settings"
                  onClick={() => {
                    if (!isExpanded) setSidebarHovered(true);
                    setOpenGroup((g) => (g === 'settings' ? null : 'settings'));
                  }}
                  className={`relative flex w-full items-center rounded-xl py-2.5 text-sm font-medium transition-colors focus:outline-none focus:ring-2 focus:ring-[#33A7F5] ${
                    isExpanded ? 'justify-between px-3.5' : 'justify-center px-2'
                  } ${
                    location.pathname === '/settings' || location.pathname === '/kyc'
                      ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                      : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                  }`}
                >
                  <span className="flex items-center gap-3">
                    <Settings className="h-4 w-4 shrink-0" />
                    {isExpanded && <span className="truncate">Settings</span>}
                    {kycIncomplete && (
                      <span
                        className={`h-2 w-2 rounded-full bg-[#FF9538] ${isExpanded ? '' : 'absolute right-2.5 top-2'}`}
                        title="Verification incomplete"
                      />
                    )}
                  </span>
                  {isExpanded && (
                    <ChevronDown className={`h-4 w-4 transition-transform ${settingsOpen ? 'rotate-180' : ''}`} />
                  )}
                </button>
                {settingsOpen && (
                  <div className="mt-1 space-y-1 pl-7">
                    <NavLink
                      to="/settings"
                      onClick={closeMenu}
                      className={({ isActive }) =>
                        `flex items-center gap-2.5 rounded-xl px-3 py-2 text-sm transition-colors ${
                          isActive
                            ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                            : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                        }`
                      }
                    >
                      <Settings className="h-3.5 w-3.5 shrink-0" />
                      Profile & Preferences
                    </NavLink>
                    <NavLink
                      to="/kyc"
                      onClick={closeMenu}
                      className={({ isActive }) =>
                        `flex items-center justify-between rounded-xl px-3 py-2 text-sm transition-colors ${
                          isActive
                            ? 'bg-[#EAF6FF] text-[#17415D] font-semibold'
                            : 'text-[#555653] hover:bg-[#FAF9F6] hover:text-[#171918]'
                        }`
                      }
                    >
                      <span className="flex items-center gap-2.5">
                        <ShieldCheck className="h-3.5 w-3.5 shrink-0" />
                        Verification
                      </span>
                      {kycIncomplete && (
                        <span className="rounded-full bg-[#FFF5EB] px-1.5 py-0.5 text-[10px] font-semibold text-[#C86609]">
                          Action
                        </span>
                      )}
                    </NavLink>
                  </div>
                )}
              </div>
            </>
          )}
        </nav>
      </aside>

      <div className="lg:pl-[72px]">
        <header className="sticky top-0 z-30 flex h-16 items-center justify-between border-b border-[#E4E4E4] bg-white/95 px-4 backdrop-blur sm:px-8">
          <div className="flex items-center gap-3">
            <Link to={isAdmin ? '/admin' : '/dashboard'} className="lg:hidden focus:outline-none">
              <PaySplitLogo iconOnly />
            </Link>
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

        <main className="mx-auto max-w-7xl px-4 py-6 pb-24 sm:px-8 lg:pb-8">{children}</main>
      </div>

      {/* Mobile bottom footer navigation */}
      <nav
        aria-label="Mobile navigation"
        className="fixed inset-x-0 bottom-0 z-40 border-t border-[#E4E4E4] bg-white/95 backdrop-blur lg:hidden"
      >
        <div className={`mx-auto grid max-w-lg ${isAdmin ? 'grid-cols-4' : 'grid-cols-5'}`}>
          {isAdmin ? (
            adminNavItems.map((item) => {
              const Icon = item.icon;
              return (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) =>
                    `flex flex-col items-center justify-center gap-1 py-2.5 text-[11px] font-medium transition-colors ${
                      isActive ? 'text-[#33A7F5] font-semibold' : 'text-[#555653]'
                    }`
                  }
                >
                  <Icon className="h-5 w-5" />
                  <span>{item.label.split(' ')[0]}</span>
                </NavLink>
              );
            })
          ) : (
            <>
              <NavLink
                to="/dashboard"
                className={({ isActive }) =>
                  `flex flex-col items-center justify-center gap-1 py-2.5 text-[11px] font-medium transition-colors ${
                    isActive ? 'text-[#33A7F5] font-semibold' : 'text-[#555653]'
                  }`
                }
              >
                <LayoutDashboard className="h-5 w-5" />
                <span>Home</span>
              </NavLink>
              <Link
                to="/destinations"
                className={`flex flex-col items-center justify-center gap-1 py-2.5 text-[11px] font-medium transition-colors ${
                  location.pathname === '/destinations' ? 'text-[#33A7F5] font-semibold' : 'text-[#555653]'
                }`}
              >
                <Wallet className="h-5 w-5" />
                <span>Destinations</span>
              </Link>
              <NavLink
                to="/split-rules"
                className={({ isActive }) =>
                  `flex flex-col items-center justify-center gap-1 py-2.5 text-[11px] font-medium transition-colors ${
                    isActive ? 'text-[#33A7F5] font-semibold' : 'text-[#555653]'
                  }`
                }
              >
                <Sliders className="h-5 w-5" />
                <span>Splits</span>
              </NavLink>
              <NavLink
                to="/transactions"
                className={({ isActive }) =>
                  `flex flex-col items-center justify-center gap-1 py-2.5 text-[11px] font-medium transition-colors ${
                    isActive ? 'text-[#33A7F5] font-semibold' : 'text-[#555653]'
                  }`
                }
              >
                <ArrowLeftRight className="h-5 w-5" />
                <span>History</span>
              </NavLink>
              <Link
                to="/settings"
                className={`relative flex flex-col items-center justify-center gap-1 py-2.5 text-[11px] font-medium transition-colors ${
                  location.pathname === '/settings' || location.pathname === '/kyc'
                    ? 'text-[#33A7F5] font-semibold'
                    : 'text-[#555653]'
                }`}
              >
                <span className="relative">
                  <Settings className="h-5 w-5" />
                  {kycIncomplete && (
                    <span className="absolute -right-1 -top-0.5 h-2 w-2 rounded-full bg-[#FF9538]" />
                  )}
                </span>
                <span>Settings</span>
              </Link>
            </>
          )}
        </div>
      </nav>
    </div>
  );
}
