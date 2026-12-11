"use client";

import React, { useCallback, useEffect, useState } from "react";
import {
  Activity,
  FileText,
  Gauge,
  LayoutDashboard,
  LogOut,
  Radio,
  Router,
  Shield,
  Users,
  Wifi,
} from "lucide-react";
import {
  ActiveSession,
  AdminUser,
  apiFetch,
  AuthLog,
  ChargePlan,
  ConnectionLog,
  DashboardStats,
  formatBytes,
  getApiBase,
  RASDevice,
  User,
  UserGroup,
  VSADef,
} from "@/lib/api";
import { UsersTab } from "@/components/UsersTab";
import { RASTab } from "@/components/RASTab";
import { PlansGroupsTab } from "@/components/PlansGroupsTab";
import { LogsTab, SessionsTab } from "@/components/SessionsLogsTab";

type TabKey = "dashboard" | "online" | "users" | "plans" | "ras" | "logs";

export default function HomePage() {
  const [token, setToken] = useState<string | null>(null);
  const [admin, setAdmin] = useState<AdminUser | null>(null);
  const [tab, setTab] = useState<TabKey>("dashboard");

  // Login state
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("admin123");
  const [loginErr, setLoginErr] = useState("");
  const [loading, setLoading] = useState(false);

  // Live data state
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [groups, setGroups] = useState<UserGroup[]>([]);
  const [plans, setPlans] = useState<ChargePlan[]>([]);
  const [rasList, setRasList] = useState<RASDevice[]>([]);
  const [vendors, setVendors] = useState<string[]>([]);
  const [dictionaries, setDictionaries] = useState<{ builtin: VSADef[]; custom: VSADef[] }>({
    builtin: [],
    custom: [],
  });
  const [sessions, setSessions] = useState<ActiveSession[]>([]);
  const [authLogs, setAuthLogs] = useState<AuthLog[]>([]);
  const [connLogs, setConnLogs] = useState<ConnectionLog[]>([]);
  const [liveEvents, setLiveEvents] = useState<{ type: string; time: string; summary: string }[]>([]);

  useEffect(() => {
    const saved = localStorage.getItem("ibs_token");
    if (saved) setToken(saved);
  }, []);

  const loadAll = useCallback(async (tok: string) => {
    try {
      const [st, us, gr, pl, rl, vn, dt, ss, al, cl] = await Promise.all([
        apiFetch<DashboardStats>("/api/v1/dashboard/stats", tok),
        apiFetch<User[]>("/api/v1/users", tok),
        apiFetch<UserGroup[]>("/api/v1/groups", tok),
        apiFetch<ChargePlan[]>("/api/v1/plans", tok),
        apiFetch<RASDevice[]>("/api/v1/ras", tok),
        apiFetch<{ vendors: string[] }>("/api/v1/ras/vendors", tok),
        apiFetch<{ builtin: VSADef[]; custom: VSADef[] }>("/api/v1/dictionaries", tok),
        apiFetch<ActiveSession[]>("/api/v1/sessions", tok),
        apiFetch<AuthLog[]>("/api/v1/logs/auth?limit=100", tok),
        apiFetch<ConnectionLog[]>("/api/v1/logs/connections?limit=100", tok),
      ]);
      setStats(st);
      setUsers(us || []);
      setGroups(gr || []);
      setPlans(pl || []);
      setRasList(rl || []);
      setVendors(vn.vendors || []);
      setDictionaries(dt || { builtin: [], custom: [] });
      setSessions(ss || []);
      setAuthLogs(al || []);
      setConnLogs(cl || []);
    } catch {
      // Token may have expired
    }
  }, []);

  useEffect(() => {
    if (!token) return;
    loadAll(token);
    apiFetch<AdminUser>("/api/v1/auth/me", token)
      .then(setAdmin)
      .catch(() => {
        localStorage.removeItem("ibs_token");
        setToken(null);
      });

    // Subscribe to live RADIUS / Session SSE stream
    const es = new EventSource(`${getApiBase()}/api/v1/events/stream?token=${encodeURIComponent(token)}`);
    es.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(ev.data);
        setLiveEvents((prev) => [
          {
            type: parsed.type,
            time: new Date().toLocaleTimeString("fa-IR"),
            summary: JSON.stringify(parsed.data).slice(0, 110),
          },
          ...prev.slice(0, 14),
        ]);
        loadAll(token);
      } catch {
        // ignore ping
      }
    };
    return () => es.close();
  }, [token, loadAll]);

  async function handleLogin(e: React.FormEvent) {
    e.preventDefault();
    setLoading(true);
    setLoginErr("");
    try {
      const res = await apiFetch<{ token: string; admin: AdminUser }>(
        "/api/v1/auth/login",
        null,
        {
          method: "POST",
          body: JSON.stringify({ username, password }),
        }
      );
      localStorage.setItem("ibs_token", res.token);
      setToken(res.token);
      setAdmin(res.admin);
    } catch (err: unknown) {
      setLoginErr(err instanceof Error ? err.message : "خطا در ورود");
    } finally {
      setLoading(false);
    }
  }

  function logout() {
    localStorage.removeItem("ibs_token");
    setToken(null);
    setAdmin(null);
  }

  if (!token) {
    return (
      <main className="min-h-screen flex items-center justify-center p-4 bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-cyan-950/40 via-[#090d16] to-[#090d16]">
        <form
          onSubmit={handleLogin}
          className="w-full max-w-md p-8 rounded-3xl bg-slate-900/80 border border-slate-800 backdrop-blur-xl shadow-2xl space-y-6"
        >
          <div className="text-center space-y-2">
            <div className="w-14 h-14 mx-auto rounded-2xl bg-cyan-500/15 border border-cyan-400/30 flex items-center justify-center text-cyan-400">
              <Shield className="w-7 h-7" />
            </div>
            <h1 className="text-2xl font-extrabold text-white tracking-tight">
              IBS-Next <span className="text-cyan-400">AAA</span>
            </h1>
            <p className="text-xs text-slate-400">
              پنل مدیریت هوشمند اکانتینگ، RADIUS و تمام RASها
            </p>
          </div>

          {loginErr && (
            <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs text-center">
              {loginErr}
            </div>
          )}

          <div className="space-y-3">
            <div>
              <label className="text-xs text-slate-400 block mb-1.5">نام کاربری ادمین</label>
              <input
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-4 py-3 text-sm font-mono focus:outline-none focus:border-cyan-500"
              />
            </div>
            <div>
              <label className="text-xs text-slate-400 block mb-1.5">رمز عبور</label>
              <input
                required
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-4 py-3 text-sm font-mono focus:outline-none focus:border-cyan-500"
              />
            </div>
          </div>

          <button
            disabled={loading}
            type="submit"
            className="w-full py-3 rounded-xl bg-cyan-500 hover:bg-cyan-400 disabled:opacity-50 text-slate-950 font-bold text-sm transition shadow-lg shadow-cyan-500/20"
          >
            {loading ? "در حال احراز هویت..." : "ورود به پنل مدیریت"}
          </button>
        </form>
      </main>
    );
  }

  const navItems: { key: TabKey; label: string; icon: React.ReactNode; badge?: number }[] = [
    { key: "dashboard", label: "داشبورد زنده", icon: <LayoutDashboard className="w-4 h-4" /> },
    { key: "online", label: "کاربران آنلاین", icon: <Wifi className="w-4 h-4" />, badge: sessions.length },
    { key: "users", label: "مدیریت کاربران", icon: <Users className="w-4 h-4" />, badge: users.length },
    { key: "plans", label: "تعرفه‌ها و گروه‌ها", icon: <Gauge className="w-4 h-4" /> },
    { key: "ras", label: "RASها و دیکشنری VSA", icon: <Router className="w-4 h-4" />, badge: rasList.length },
    { key: "logs", label: "لاگ‌ها و CDR", icon: <FileText className="w-4 h-4" /> },
  ];

  return (
    <div className="min-h-screen flex flex-col lg:flex-row">
      {/* Sidebar */}
      <aside className="w-full lg:w-64 bg-slate-950/90 border-b lg:border-b-0 lg:border-l border-slate-800/80 p-4 flex flex-col justify-between">
        <div className="space-y-6">
          <div className="flex items-center gap-3 px-2 pt-1">
            <div className="w-10 h-10 rounded-xl bg-cyan-500/15 border border-cyan-500/30 flex items-center justify-center text-cyan-400">
              <Shield className="w-5 h-5" />
            </div>
            <div>
              <div className="font-extrabold text-white text-base">IBS-Next</div>
              <div className="text-[11px] text-emerald-400 flex items-center gap-1">
                <Radio className="w-3 h-3 animate-pulse" />
                RADIUS :1812 / :1813
              </div>
            </div>
          </div>

          <nav className="space-y-1">
            {navItems.map((item) => (
              <button
                key={item.key}
                onClick={() => setTab(item.key)}
                className={`w-full flex items-center justify-between px-3.5 py-2.5 rounded-xl text-sm transition ${
                  tab === item.key
                    ? "bg-cyan-500/15 text-cyan-300 border border-cyan-500/30 font-semibold"
                    : "text-slate-400 hover:bg-slate-900 hover:text-slate-200"
                }`}
              >
                <span className="flex items-center gap-2.5">
                  {item.icon}
                  {item.label}
                </span>
                {item.badge !== undefined && (
                  <span className="text-[11px] font-mono px-2 py-0.5 rounded-full bg-slate-900 text-slate-300">
                    {item.badge}
                  </span>
                )}
              </button>
            ))}
          </nav>
        </div>

        <div className="pt-4 mt-4 border-t border-slate-800/80 flex items-center justify-between px-2">
          <div>
            <div className="text-xs font-semibold text-white">{admin?.username || "admin"}</div>
            <div className="text-[11px] text-slate-500">{admin?.role || "superadmin"}</div>
          </div>
          <button
            onClick={logout}
            title="خروج"
            className="p-2 rounded-lg bg-slate-900 hover:bg-rose-500/20 text-slate-400 hover:text-rose-300 transition"
          >
            <LogOut className="w-4 h-4" />
          </button>
        </div>
      </aside>

      {/* Main Content */}
      <main className="flex-1 p-5 lg:p-8 max-w-7xl w-full mx-auto space-y-6">
        <header className="flex flex-wrap items-center justify-between gap-2 pb-4 border-b border-slate-800/70">
          <h1 className="text-xl font-bold text-white">
            {navItems.find((n) => n.key === tab)?.label}
          </h1>
          <div className="text-xs font-mono text-slate-400">
            API: {getApiBase()} • Universal RAS Engine Active
          </div>
        </header>

        {tab === "dashboard" && (
          <div className="space-y-6">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
              <StatCard
                label="کاربران آنلاین"
                value={String(stats?.online_sessions ?? 0)}
                sub={`↓ ${formatBytes(stats?.live_download_bytes ?? 0)} / ↑ ${formatBytes(stats?.live_upload_bytes ?? 0)}`}
                accent="text-emerald-400"
              />
              <StatCard
                label="کل مشترکین"
                value={String(stats?.total_users ?? 0)}
                sub={`${stats?.active_users ?? 0} فعال • ${stats?.expired_users ?? 0} منقضی`}
                accent="text-cyan-400"
              />
              <StatCard
                label="RAS / روترهای متصل"
                value={`${stats?.active_ras ?? 0} / ${stats?.total_ras ?? 0}`}
                sub={`${vendors.length} درایور وندور فعال`}
                accent="text-violet-400"
              />
              <StatCard
                label="احراز هویت ۲۴ ساعت اخیر"
                value={`${stats?.recent_auth_accepts ?? 0} ✓`}
                sub={`${stats?.recent_auth_rejects ?? 0} رد شده (Reject)`}
                accent="text-amber-400"
              />
            </div>

            <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
              <div className="p-5 rounded-2xl bg-slate-900/75 border border-slate-800 space-y-3">
                <h3 className="font-bold text-white flex items-center gap-2 text-sm">
                  <Activity className="w-4 h-4 text-cyan-400" />
                  فید زنده رویدادهای RADIUS (Real-time SSE)
                </h3>
                <div className="space-y-2 max-h-64 overflow-y-auto font-mono text-xs">
                  {liveEvents.map((ev, i) => (
                    <div key={i} className="p-2.5 rounded-xl bg-slate-950/80 border border-slate-800/80 flex items-start justify-between gap-2">
                      <div>
                        <span className="text-cyan-400 font-bold">{ev.type}</span>
                        <div className="text-slate-400 text-[11px] break-all mt-0.5">{ev.summary}</div>
                      </div>
                      <span className="text-slate-500 shrink-0">{ev.time}</span>
                    </div>
                  ))}
                  {liveEvents.length === 0 && (
                    <div className="text-slate-500 font-sans py-8 text-center">
                      در انتظار دریافت پکت‌های RADIUS از روترها یا ابزار شبیه‌ساز <code className="text-cyan-400">radtest</code>...
                    </div>
                  )}
                </div>
              </div>

              <div className="p-5 rounded-2xl bg-slate-900/75 border border-slate-800 space-y-3">
                <h3 className="font-bold text-white text-sm">راهنمای سریع اتصال MikroTik (L2TP / PPTP / SSTP)</h3>
                <pre className="p-3.5 rounded-xl bg-slate-950 border border-slate-800 text-[11px] font-mono text-emerald-300 overflow-x-auto dir-ltr text-left">
{`/radius add service=ppp,hotspot address=<IBS_SERVER_IP> secret=testing123
/radius incoming set accept=yes port=3799
/ppp aaa set use-radius=yes accounting=yes interim-update=1m`}
                </pre>
                <p className="text-xs text-slate-400 leading-relaxed">
                  پس از اجرای این ۳ دستور روی میکروتیک، تمام سرویس‌های <span className="font-mono text-cyan-300">L2TP / PPTP / SSTP / PPPoE</span> با پشتیبانی کامل از <span className="font-mono text-cyan-300">MS-CHAPv2 + MPPE</span>، اعمال سرعت خودکار، FUP زنده و قطع آنی (PoD) به سیستم متصل می‌شوند.
                </p>
              </div>
            </div>
          </div>
        )}

        {tab === "online" && (
          <SessionsTab token={token} sessions={sessions} onRefresh={() => loadAll(token)} />
        )}
        {tab === "users" && (
          <UsersTab
            token={token}
            users={users}
            groups={groups}
            plans={plans}
            onRefresh={() => loadAll(token)}
          />
        )}
        {tab === "plans" && (
          <PlansGroupsTab
            token={token}
            plans={plans}
            groups={groups}
            onRefresh={() => loadAll(token)}
          />
        )}
        {tab === "ras" && (
          <RASTab
            token={token}
            rasList={rasList}
            vendors={vendors}
            dictionaries={dictionaries}
            onRefresh={() => loadAll(token)}
          />
        )}
        {tab === "logs" && <LogsTab authLogs={authLogs} connLogs={connLogs} />}
      </main>
    </div>
  );
}

function StatCard({
  label,
  value,
  sub,
  accent,
}: {
  label: string;
  value: string;
  sub: string;
  accent: string;
}) {
  return (
    <div className="p-5 rounded-2xl bg-slate-900/75 border border-slate-800 space-y-1.5">
      <div className="text-xs text-slate-400">{label}</div>
      <div className={`text-2xl font-extrabold font-mono ${accent}`}>{value}</div>
      <div className="text-[11px] text-slate-500 font-mono">{sub}</div>
    </div>
  );
}
