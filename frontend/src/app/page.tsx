"use client";

import React, { useCallback, useEffect, useState } from "react";
import {
  Activity,
  BarChart3,
  Database,
  FileText,
  Home,
  Layers,
  LogOut,
  Radio,
  Settings,
  Shield,
  UserCog,
  Users,
} from "lucide-react";
import {
  ActiveSession,
  AddUserSave,
  AdminUser,
  apiFetch,
  AuditLog,
  AuthLog,
  ChargePlan,
  ConnectionLog,
  CreditLog,
  DashboardStats,
  DepositLog,
  formatBytes,
  getApiBase,
  IPPool,
  RASDevice,
  UsageSummary,
  User,
  UserGroup,
  VSADef,
  XUIPanel,
} from "@/lib/api";
import { UsersSection, UserSubTab } from "@/components/UsersSection";
import { GroupsSection } from "@/components/GroupsSection";
import { GraphsSection, ReportsSection, ReportSubTab } from "@/components/ReportsGraphsSection";
import { AdminsSection, SettingsSection, SettingSubTab } from "@/components/AdminSettingsSection";
import { ResellerPortal } from "@/components/ResellerPortal";

type MainNav = "home" | "user" | "group" | "report" | "graph" | "admin" | "setting";

export default function HomePage() {
  const [token, setToken] = useState<string | null>(null);
  const [me, setMe] = useState<AdminUser | null>(null);
  const [nav, setNav] = useState<MainNav>("home");
  const [userSub, setUserSub] = useState<UserSubTab>("search");
  const [reportSub, setReportSub] = useState<ReportSubTab>("online");
  const [settingSub, setSettingSub] = useState<SettingSubTab>("restore");

  // Login
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const [loginErr, setLoginErr] = useState("");
  const [loading, setLoading] = useState(false);

  // Full IBSng Data State (backed by PostgreSQL)
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [groups, setGroups] = useState<UserGroup[]>([]);
  const [saves, setSaves] = useState<AddUserSave[]>([]);
  const [plans, setPlans] = useState<ChargePlan[]>([]);
  const [ipPools, setIPPools] = useState<IPPool[]>([]);
  const [admins, setAdmins] = useState<AdminUser[]>([]);
  const [xuiPanels, setXuiPanels] = useState<XUIPanel[]>([]);
  const [rasList, setRasList] = useState<RASDevice[]>([]);
  const [vendors, setVendors] = useState<string[]>([]);
  const [dictionaries, setDictionaries] = useState<{ builtin: VSADef[]; custom: VSADef[] }>({ builtin: [], custom: [] });
  const [sessions, setSessions] = useState<ActiveSession[]>([]);
  const [authLogs, setAuthLogs] = useState<AuthLog[]>([]);
  const [connLogs, setConnLogs] = useState<ConnectionLog[]>([]);
  const [usages, setUsages] = useState<UsageSummary[]>([]);
  const [creditLogs, setCreditLogs] = useState<CreditLog[]>([]);
  const [depositLogs, setDepositLogs] = useState<DepositLog[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);

  useEffect(() => {
    const saved = localStorage.getItem("ibs_token");
    if (saved) setToken(saved);
  }, []);

  const loadAll = useCallback(async (tok: string) => {
    try {
      const [st, us, gr, sv, pl, ip, ad, xp, rl, vn, dt, ss, al, cl, ug, cr, dp, au] = await Promise.all([
        apiFetch<DashboardStats>("/api/v1/dashboard/stats", tok),
        apiFetch<User[]>("/api/v1/users", tok),
        apiFetch<UserGroup[]>("/api/v1/groups", tok),
        apiFetch<AddUserSave[]>("/api/v1/user-saves?limit=50", tok),
        apiFetch<ChargePlan[]>("/api/v1/plans", tok),
        apiFetch<IPPool[]>("/api/v1/ip-pools", tok),
        apiFetch<AdminUser[]>("/api/v1/admins", tok).catch(() => []),
        apiFetch<XUIPanel[]>("/api/v1/xui-panels", tok).catch(() => []),
        apiFetch<RASDevice[]>("/api/v1/ras", tok).catch(() => []),
        apiFetch<{ vendors: string[] }>("/api/v1/ras/vendors", tok),
        apiFetch<{ builtin: VSADef[]; custom: VSADef[] }>("/api/v1/dictionaries", tok).catch(() => ({ builtin: [], custom: [] })),
        apiFetch<ActiveSession[]>("/api/v1/sessions", tok),
        apiFetch<AuthLog[]>("/api/v1/logs/auth?limit=100", tok),
        apiFetch<ConnectionLog[]>("/api/v1/logs/connections?limit=100", tok),
        apiFetch<UsageSummary[]>("/api/v1/reports/usages?limit=100", tok),
        apiFetch<CreditLog[]>("/api/v1/logs/credit?limit=100", tok),
        apiFetch<DepositLog[]>("/api/v1/logs/deposits?limit=100", tok),
        apiFetch<AuditLog[]>("/api/v1/logs/audit?limit=100", tok).catch(() => []),
      ]);
      setStats(st);
      setUsers(us || []);
      setGroups(gr || []);
      setSaves(sv || []);
      setPlans(pl || []);
      setIPPools(ip || []);
      setAdmins(ad || []);
      setXuiPanels(xp || []);
      setRasList(rl || []);
      setVendors(vn.vendors || []);
      setDictionaries(dt || { builtin: [], custom: [] });
      setSessions(ss || []);
      setAuthLogs(al || []);
      setConnLogs(cl || []);
      setUsages(ug || []);
      setCreditLogs(cr || []);
      setDepositLogs(dp || []);
      setAuditLogs(au || []);
    } catch {
      // ignore transient error
    }
  }, []);

  useEffect(() => {
    if (!token) return;
    loadAll(token);
    apiFetch<AdminUser>("/api/v1/auth/me", token)
      .then(setMe)
      .catch(() => {
        localStorage.removeItem("ibs_token");
        setToken(null);
      });

    const es = new EventSource(`${getApiBase()}/api/v1/events/stream?token=${encodeURIComponent(token)}`);
    es.onmessage = () => loadAll(token);
    return () => es.close();
  }, [token, loadAll]);

  async function handleLogin(e: React.FormEvent) {
    e.preventDefault();
    setLoading(true);
    setLoginErr("");
    try {
      const res = await apiFetch<{ token: string; admin: AdminUser }>("/api/v1/auth/login", null, {
        method: "POST",
        body: JSON.stringify({ username, password }),
      });
      localStorage.setItem("ibs_token", res.token);
      setToken(res.token);
      setMe(res.admin);
    } catch (err: unknown) {
      setLoginErr(err instanceof Error ? err.message : "خطا در ورود");
    } finally {
      setLoading(false);
    }
  }

  function logout() {
    localStorage.removeItem("ibs_token");
    setToken(null);
    setMe(null);
  }

  if (!token) {
    return (
      <main className="min-h-screen flex items-center justify-center p-4 bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-cyan-950/40 via-[#090d16] to-[#090d16]">
        <form onSubmit={handleLogin} className="w-full max-w-md p-8 rounded-3xl bg-slate-900/80 border border-slate-800 shadow-2xl space-y-6">
          <div className="text-center space-y-2">
            <div className="w-14 h-14 mx-auto rounded-2xl bg-cyan-500/15 border border-cyan-400/30 flex items-center justify-center text-cyan-400">
              <Shield className="w-7 h-7" />
            </div>
            <h1 className="text-2xl font-extrabold text-white">IBS-Next <span className="text-cyan-400">AAA</span></h1>
            <p className="text-xs text-slate-400">ورود ادمین اصلی و نمایندگان (Resellers) • RADIUS + سنایی 3X-UI</p>
          </div>
          {loginErr && <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs text-center">{loginErr}</div>}
          <div className="space-y-3">
            <div>
              <label className="text-xs text-slate-400 block mb-1.5">نام کاربری (ادمین یا نماینده)</label>
              <input required value={username} onChange={(e) => setUsername(e.target.value)} className="w-full rounded-xl bg-slate-950 border border-slate-800 px-4 py-3 text-sm font-mono" />
            </div>
            <div>
              <label className="text-xs text-slate-400 block mb-1.5">رمز عبور</label>
              <input required type="password" value={password} onChange={(e) => setPassword(e.target.value)} className="w-full rounded-xl bg-slate-950 border border-slate-800 px-4 py-3 text-sm font-mono" />
            </div>
          </div>
          <button disabled={loading} type="submit" className="w-full py-3 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-bold text-sm">
            {loading ? "در حال ورود..." : "ورود به سیستم"}
          </button>
        </form>
      </main>
    );
  }

  // Dedicated Reseller Portal when logged in as a reseller
  if (me?.role === "reseller") {
    return <ResellerPortal token={token} me={me} onLogout={logout} />;
  }

  // Exact IBSng top navigation: HOME | USER | GROUP | REPORT | GRAPH | ADMIN | SETTING
  const topNav: { key: MainNav; label: string; fa: string; icon: React.ReactNode; badge?: number }[] = [
    { key: "home", label: "HOME", fa: "خانه", icon: <Home className="w-4 h-4" /> },
    { key: "user", label: "USER", fa: "کاربران", icon: <Users className="w-4 h-4" />, badge: users.length },
    { key: "group", label: "GROUP", fa: "گروه‌ها", icon: <Layers className="w-4 h-4" />, badge: groups.length },
    { key: "report", label: "REPORT", fa: "گزارش‌ها", icon: <FileText className="w-4 h-4" />, badge: sessions.length },
    { key: "graph", label: "GRAPH", fa: "نمودارها", icon: <BarChart3 className="w-4 h-4" /> },
    { key: "admin", label: "ADMIN", fa: "نماینده‌ها", icon: <UserCog className="w-4 h-4" />, badge: admins.length },
    { key: "setting", label: "SETTING", fa: "تنظیمات و Restore", icon: <Settings className="w-4 h-4" /> },
  ];

  const jump = (m: MainNav, sub?: string) => {
    setNav(m);
    if (m === "user" && sub) setUserSub(sub as UserSubTab);
    if (m === "report" && sub) setReportSub(sub as ReportSubTab);
    if (m === "setting" && sub) setSettingSub(sub as SettingSubTab);
  };

  return (
    <div className="min-h-screen flex flex-col">
      {/* Top IBSng-style Navigation Bar */}
      <header className="sticky top-0 z-30 bg-slate-950/95 backdrop-blur-md border-b border-slate-800">
        <div className="max-w-7xl mx-auto px-4 py-3 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="w-9 h-9 rounded-xl bg-gradient-to-br from-cyan-500 to-violet-600 flex items-center justify-center text-white shadow-lg shadow-cyan-500/20">
              <Shield className="w-5 h-5" />
            </div>
            <div>
              <div className="font-extrabold text-white text-sm tracking-wide">IBS-Next <span className="text-cyan-400">NEXT GENERATION</span></div>
              <div className="text-[10px] text-emerald-400 flex items-center gap-1 font-mono">
                <Radio className="w-3 h-3 animate-pulse" /> PostgreSQL + RADIUS :1812/:1813 Active
              </div>
            </div>
          </div>

          <nav className="flex flex-wrap items-center gap-1">
            {topNav.map((item) => (
              <button
                key={item.key}
                onClick={() => setNav(item.key)}
                className={`px-3 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 transition ${
                  nav === item.key
                    ? "bg-cyan-500 text-slate-950 shadow-md shadow-cyan-500/20"
                    : "text-slate-300 hover:bg-slate-900 hover:text-white"
                }`}
              >
                {item.icon}
                <span>{item.fa}</span>
                {item.badge !== undefined && (
                  <span className={`px-1.5 py-0.5 rounded-full text-[10px] font-mono ${nav === item.key ? "bg-slate-950/20 text-slate-950" : "bg-slate-800 text-slate-300"}`}>
                    {item.badge}
                  </span>
                )}
              </button>
            ))}
          </nav>

          <div className="flex items-center gap-2">
            <span className="text-xs font-mono text-slate-400 hidden sm:inline">{me?.username || "admin"}</span>
            <button onClick={logout} title="خروج" className="p-2 rounded-lg bg-slate-900 hover:bg-rose-500/20 text-slate-400 hover:text-rose-300">
              <LogOut className="w-4 h-4" />
            </button>
          </div>
        </div>
      </header>

      {/* Main Content */}
      <main className="flex-1 max-w-7xl w-full mx-auto p-4 lg:p-6 space-y-6">
        {/* HOME — Exact IBSng Control Center + Live KPIs */}
        {nav === "home" && (
          <div className="space-y-6">
            <div className="grid grid-cols-2 lg:grid-cols-5 gap-3">
              <KPI label="کاربران آنلاین" value={String(stats?.online_sessions ?? 0)} sub={`↓ ${formatBytes(stats?.live_download_bytes ?? 0)}`} accent="text-emerald-400" />
              <KPI label="کل مشترکین DB" value={String(stats?.total_users ?? 0)} sub={`${stats?.active_users ?? 0} فعال • ${stats?.locked_users ?? 0} قفل`} accent="text-cyan-400" />
              <KPI label="گروه‌های 1-3-6-12m" value={String(stats?.total_groups ?? 0)} sub="نامحدود / ماهانه / حجمی" accent="text-violet-400" />
              <KPI label="RASهای متصل" value={`${stats?.active_ras ?? 0}/${stats?.total_ras ?? 0}`} sub={`${vendors.length} درایور وندور`} accent="text-amber-400" />
              <KPI label="Auth ۲۴ ساعت" value={`${stats?.recent_auth_accepts ?? 0} ✓`} sub={`${stats?.recent_auth_rejects ?? 0} Reject`} accent="text-sky-400" />
            </div>

            {/* IBSng Classic Home Directory Grid */}
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
              <HomeCard
                title="User (مدیریت کاربران)"
                icon={<Users className="w-4 h-4 text-cyan-400" />}
                links={[
                  ["User Information (پروفایل و مصرف کاربر)", () => jump("user", "info")],
                  ["Search User (جستجوی پیشرفته)", () => jump("user", "search")],
                  ["Add New User (تکی و دسته‌ای)", () => jump("user", "add")],
                  ["Add User Saves (لیست دسته‌های ساخته‌شده)", () => jump("user", "saves")],
                ]}
              />
              <HomeCard
                title="Group (گروه‌های ۱-۳-۶-۱۲ ماهه و ترافیک)"
                icon={<Layers className="w-4 h-4 text-violet-400" />}
                links={[
                  ["Group List (مدیریت گروه‌ها و قالب‌های آماده)", () => jump("group")],
                  ["گروه‌های ترافیک نامحدود (Unlimited)", () => jump("group")],
                  ["گروه‌های ترافیک ماهانه (Monthly Auto-Reset)", () => jump("group")],
                ]}
              />
              <HomeCard
                title="Setting, Bot, 3X-UI & Restore"
                icon={<Database className="w-4 h-4 text-emerald-400" />}
                links={[
                  ["🤖 تنظیمات و راه‌اندازی ربات تلگرام", () => jump("setting", "bot")],
                  ["★ اتصال به پنل سنایی 3X-UI (VLESS/VMess/Trojan)", () => jump("setting", "xui")],
                  ["★ Restore دیتابیس قدیمی IBSng (.sql/.dump)", () => jump("setting", "restore")],
                  ["RAS & VSA Dictionaries / IP Pool", () => jump("setting", "ras")],
                ]}
              />
              <HomeCard
                title="Report (گزارش‌ها و مانیتورینگ)"
                icon={<Activity className="w-4 h-4 text-amber-400" />}
                links={[
                  ["Online Users (آنلاین‌ها + Kick + CoA)", () => jump("report", "online")],
                  ["Connection Logs & Usages (CDR و مصرف)", () => jump("report", "cdr")],
                  ["Credit & Deposit Changes", () => jump("report", "credit")],
                  ["User Audit Logs & Auth Console", () => jump("report", "auth")],
                ]}
              />
              <HomeCard
                title="Admin (نمایندگان و سطوح دسترسی)"
                icon={<UserCog className="w-4 h-4 text-rose-400" />}
                links={[
                  ["Admin List (لیست ادمین‌ها و نماینده‌ها)", () => jump("admin")],
                  ["Deposit Changes (تاریخچه کیف پول نماینده‌ها)", () => jump("report", "deposit")],
                ]}
              />
              <HomeCard
                title="Graph (نمودارهای زنده و تحلیلی)"
                icon={<BarChart3 className="w-4 h-4 text-sky-400" />}
                links={[
                  ["Users by Group & Traffic Analysis", () => jump("graph")],
                  ["Online Users by RAS & Protocol Graph", () => jump("graph")],
                ]}
              />
            </div>
          </div>
        )}

        {nav === "user" && (
          <UsersSection
            token={token}
            subTab={userSub}
            onSubTab={setUserSub}
            users={users}
            groups={groups}
            saves={saves}
            xuiPanels={xuiPanels}
            onRefresh={() => loadAll(token)}
          />
        )}

        {nav === "group" && (
          <GroupsSection token={token} groups={groups} ipPools={ipPools} xuiPanels={xuiPanels} onRefresh={() => loadAll(token)} />
        )}

        {nav === "report" && (
          <ReportsSection
            token={token}
            subTab={reportSub}
            onSubTab={setReportSub}
            sessions={sessions}
            connLogs={connLogs}
            usages={usages}
            creditLogs={creditLogs}
            depositLogs={depositLogs}
            auditLogs={auditLogs}
            authLogs={authLogs}
            onRefresh={() => loadAll(token)}
          />
        )}

        {nav === "graph" && <GraphsSection stats={stats} />}

        {nav === "admin" && <AdminsSection token={token} admins={admins} onRefresh={() => loadAll(token)} />}

        {nav === "setting" && (
          <SettingsSection
            token={token}
            subTab={settingSub}
            onSubTab={setSettingSub}
            groups={groups}
            xuiPanels={xuiPanels}
            rasList={rasList}
            vendors={vendors}
            dictionaries={dictionaries}
            ipPools={ipPools}
            plans={plans}
            onRefresh={() => loadAll(token)}
          />
        )}
      </main>
    </div>
  );
}

function KPI({ label, value, sub, accent }: { label: string; value: string; sub: string; accent: string }) {
  return (
    <div className="p-4 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-1">
      <div className="text-[11px] text-slate-400">{label}</div>
      <div className={`text-2xl font-extrabold font-mono ${accent}`}>{value}</div>
      <div className="text-[11px] text-slate-500 font-mono">{sub}</div>
    </div>
  );
}

function HomeCard({ title, icon, links }: { title: string; icon: React.ReactNode; links: [string, () => void][] }) {
  return (
    <div className="rounded-2xl bg-slate-900/80 border border-slate-800 overflow-hidden">
      <div className="px-4 py-3 bg-slate-950/90 border-b border-slate-800 flex items-center gap-2 font-bold text-sm text-white">
        {icon}
        {title}
      </div>
      <div className="p-2 divide-y divide-slate-800/50">
        {links.map(([label, fn]) => (
          <button
            key={label}
            onClick={fn}
            className="w-full text-right px-3 py-2.5 text-xs text-slate-300 hover:text-cyan-300 hover:bg-slate-800/40 rounded-lg transition flex items-center justify-between"
          >
            <span>{label}</span>
            <span className="text-slate-600">←</span>
          </button>
        ))}
      </div>
    </div>
  );
}
