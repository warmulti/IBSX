"use client";

import React from "react";
import {
  Activity,
  BarChart3,
  FileText,
  Gauge,
  History,
  PowerOff,
  ShieldAlert,
  Wallet,
  ClipboardList,
  CheckCircle2,
} from "lucide-react";
import {
  ActiveSession,
  apiFetch,
  AuditLog,
  AuthLog,
  ConnectionLog,
  CreditLog,
  DashboardStats,
  DepositLog,
  formatBytes,
  formatDuration,
  UsageSummary,
} from "@/lib/api";

export type ReportSubTab = "online" | "cdr" | "usages" | "credit" | "deposit" | "audit" | "auth";

interface ReportProps {
  token: string;
  subTab: ReportSubTab;
  onSubTab: (t: ReportSubTab) => void;
  sessions: ActiveSession[];
  connLogs: ConnectionLog[];
  usages: UsageSummary[];
  creditLogs: CreditLog[];
  depositLogs: DepositLog[];
  auditLogs: AuditLog[];
  authLogs: AuthLog[];
  onRefresh: () => void;
}

export function ReportsSection({
  token,
  subTab,
  onSubTab,
  sessions,
  connLogs,
  usages,
  creditLogs,
  depositLogs,
  auditLogs,
  authLogs,
  onRefresh,
}: ReportProps) {
  async function handleKick(s: ActiveSession) {
    await apiFetch(`/api/v1/sessions/${s.id}/kick?force=true`, token, { method: "POST" });
    onRefresh();
  }

  async function handleCoA(s: ActiveSession) {
    const down = prompt("سرعت دانلود جدید (Kbps):", "4096");
    if (!down) return;
    const up = prompt("سرعت آپلود جدید (Kbps):", "2048");
    if (!up) return;
    await apiFetch(`/api/v1/sessions/${s.id}/rate-limit`, token, {
      method: "POST",
      body: JSON.stringify({ download_kbps: parseInt(down, 10), upload_kbps: parseInt(up, 10) }),
    });
    onRefresh();
  }

  const tabs: [ReportSubTab, string, React.ReactNode][] = [
    ["online", `Online Users (${sessions.length})`, <Activity key="o" className="w-3.5 h-3.5" />],
    ["cdr", `Connection Logs (${connLogs.length})`, <History key="c" className="w-3.5 h-3.5" />],
    ["usages", `Connection Usages (${usages.length})`, <BarChart3 key="u" className="w-3.5 h-3.5" />],
    ["credit", `Credit Changes (${creditLogs.length})`, <FileText key="cr" className="w-3.5 h-3.5" />],
    ["deposit", `Deposit Changes (${depositLogs.length})`, <Wallet key="d" className="w-3.5 h-3.5" />],
    ["audit", `User Audit Logs (${auditLogs.length})`, <ClipboardList key="au" className="w-3.5 h-3.5" />],
    ["auth", `Log Console / Auth (${authLogs.length})`, <ShieldAlert key="at" className="w-3.5 h-3.5" />],
  ];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-1.5 border-b border-slate-800 pb-3">
        {tabs.map(([k, label, icon]) => (
          <button
            key={k}
            onClick={() => onSubTab(k)}
            className={`px-3 py-2 rounded-xl text-xs font-semibold flex items-center gap-1.5 transition ${
              subTab === k
                ? "bg-cyan-500 text-slate-950"
                : "bg-slate-900 text-slate-300 border border-slate-800 hover:bg-slate-800"
            }`}
          >
            {icon}
            {label}
          </button>
        ))}
      </div>

      {subTab === "online" && (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800">
              <tr>
                <th className="px-4 py-3">کاربر</th>
                <th className="px-4 py-3">RAS / پروتکل</th>
                <th className="px-4 py-3">Framed IP / Caller</th>
                <th className="px-4 py-3">مدت</th>
                <th className="px-4 py-3">دانلود / آپلود</th>
                <th className="px-4 py-3 text-left">CoA / Kick</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70 font-mono">
              {sessions.map((s) => (
                <tr key={s.id}>
                  <td className="px-4 py-2.5 text-white font-bold flex items-center gap-2">
                    <span className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse" /> {s.username}
                  </td>
                  <td className="px-4 py-2.5">{s.ras_name} <span className="text-cyan-400 uppercase">({s.protocol})</span></td>
                  <td className="px-4 py-2.5">{s.framed_ip_address || "—"} • {s.calling_station_id}</td>
                  <td className="px-4 py-2.5">{formatDuration(s.session_time_sec)}</td>
                  <td className="px-4 py-2.5"><span className="text-emerald-300">↓ {formatBytes(s.output_octets)}</span> / <span className="text-sky-300">↑ {formatBytes(s.input_octets)}</span></td>
                  <td className="px-4 py-2.5">
                    <div className="flex justify-end gap-1.5 font-sans">
                      <button onClick={() => handleCoA(s)} className="px-2 py-1 rounded bg-amber-500/15 text-amber-300 flex items-center gap-1"><Gauge className="w-3 h-3" /> CoA</button>
                      <button onClick={() => handleKick(s)} className="px-2 py-1 rounded bg-rose-500/15 text-rose-300 flex items-center gap-1"><PowerOff className="w-3 h-3" /> Kick</button>
                    </div>
                  </td>
                </tr>
              ))}
              {sessions.length === 0 && <tr><td colSpan={6} className="py-10 text-center text-slate-500 font-sans">هیچ کاربر آنلاینی متصل نیست.</td></tr>}
            </tbody>
          </table>
        </div>
      )}

      {subTab === "cdr" && (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right font-mono">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800 font-sans">
              <tr><th className="px-4 py-3">کاربر</th><th className="px-4 py-3">RAS</th><th className="px-4 py-3">IP</th><th className="px-4 py-3">مدت</th><th className="px-4 py-3">دانلود / آپلود</th><th className="px-4 py-3">علت قطع</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {connLogs.map((c) => (
                <tr key={c.id}>
                  <td className="px-4 py-2.5 text-white font-bold">{c.username}</td>
                  <td className="px-4 py-2.5">{c.ras_name} ({c.protocol})</td>
                  <td className="px-4 py-2.5">{c.framed_ip_address || "—"}</td>
                  <td className="px-4 py-2.5">{formatDuration(c.session_time_sec)}</td>
                  <td className="px-4 py-2.5 text-emerald-300">↓ {formatBytes(c.output_octets)} / ↑ {formatBytes(c.input_octets)}</td>
                  <td className="px-4 py-2.5 text-amber-300">{c.terminate_cause}</td>
                </tr>
              ))}
              {connLogs.length === 0 && <tr><td colSpan={6} className="py-10 text-center text-slate-500 font-sans">تاریخچه اتصالی وجود ندارد.</td></tr>}
            </tbody>
          </table>
        </div>
      )}

      {subTab === "usages" && (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right font-mono">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800 font-sans">
              <tr><th className="px-4 py-3">نام کاربری</th><th className="px-4 py-3">تعداد نشست</th><th className="px-4 py-3">کل زمان</th><th className="px-4 py-3">آپلود کل</th><th className="px-4 py-3">دانلود کل</th><th className="px-4 py-3">مجموع ترافیک</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {usages.map((u) => (
                <tr key={u.username}>
                  <td className="px-4 py-2.5 text-white font-bold">{u.username}</td>
                  <td className="px-4 py-2.5">{u.sessions_count}</td>
                  <td className="px-4 py-2.5">{formatDuration(u.total_time_sec)}</td>
                  <td className="px-4 py-2.5 text-sky-300">{formatBytes(u.total_input_bytes)}</td>
                  <td className="px-4 py-2.5 text-emerald-300">{formatBytes(u.total_output_bytes)}</td>
                  <td className="px-4 py-2.5 text-cyan-300 font-bold">{formatBytes(u.total_bytes)}</td>
                </tr>
              ))}
              {usages.length === 0 && <tr><td colSpan={6} className="py-10 text-center text-slate-500 font-sans">گزارش مصرفی ثبت نشده است.</td></tr>}
            </tbody>
          </table>
        </div>
      )}

      {subTab === "credit" && (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right font-mono">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800 font-sans">
              <tr><th className="px-4 py-3">زمان</th><th className="px-4 py-3">کاربر</th><th className="px-4 py-3">ادمین</th><th className="px-4 py-3">عملیات</th><th className="px-4 py-3">تغییر حجم</th><th className="px-4 py-3">توضیحات</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {creditLogs.map((l) => (
                <tr key={l.id}>
                  <td className="px-4 py-2.5 text-slate-400">{new Date(l.created_at).toLocaleString("fa-IR")}</td>
                  <td className="px-4 py-2.5 text-white font-bold">{l.username}</td>
                  <td className="px-4 py-2.5 text-cyan-300">{l.admin_username}</td>
                  <td className="px-4 py-2.5">{l.action}</td>
                  <td className="px-4 py-2.5 text-emerald-300">{l.delta_bytes > 0 ? `+${formatBytes(l.delta_bytes)}` : "—"}</td>
                  <td className="px-4 py-2.5 font-sans text-slate-300">{l.comment}</td>
                </tr>
              ))}
              {creditLogs.length === 0 && <tr><td colSpan={6} className="py-10 text-center text-slate-500 font-sans">تغییر اعتباری ثبت نشده است.</td></tr>}
            </tbody>
          </table>
        </div>
      )}

      {subTab === "deposit" && (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right font-mono">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800 font-sans">
              <tr><th className="px-4 py-3">زمان</th><th className="px-4 py-3">نماینده</th><th className="px-4 py-3">توسط</th><th className="px-4 py-3">مبلغ تغییر</th><th className="px-4 py-3">مانده جدید</th><th className="px-4 py-3">توضیحات</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {depositLogs.map((d) => (
                <tr key={d.id}>
                  <td className="px-4 py-2.5 text-slate-400">{new Date(d.created_at).toLocaleString("fa-IR")}</td>
                  <td className="px-4 py-2.5 text-white font-bold">{d.admin_username}</td>
                  <td className="px-4 py-2.5 text-cyan-300">{d.actor_username}</td>
                  <td className={`px-4 py-2.5 font-bold ${d.delta_deposit >= 0 ? "text-emerald-400" : "text-rose-400"}`}>{d.delta_deposit.toLocaleString()}</td>
                  <td className="px-4 py-2.5 text-white">{d.balance_after.toLocaleString()}</td>
                  <td className="px-4 py-2.5 font-sans text-slate-300">{d.comment}</td>
                </tr>
              ))}
              {depositLogs.length === 0 && <tr><td colSpan={6} className="py-10 text-center text-slate-500 font-sans">تغییر Deposit ثبت نشده است.</td></tr>}
            </tbody>
          </table>
        </div>
      )}

      {subTab === "audit" && (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right font-mono">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800 font-sans">
              <tr><th className="px-4 py-3">زمان</th><th className="px-4 py-3">ادمین</th><th className="px-4 py-3">عملیات</th><th className="px-4 py-3">بخش</th><th className="px-4 py-3">شناسه</th><th className="px-4 py-3">جزئیات</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {auditLogs.map((a) => (
                <tr key={a.id}>
                  <td className="px-4 py-2.5 text-slate-400">{new Date(a.created_at).toLocaleString("fa-IR")}</td>
                  <td className="px-4 py-2.5 text-cyan-300">{a.admin_username}</td>
                  <td className="px-4 py-2.5 text-white">{a.action}</td>
                  <td className="px-4 py-2.5">{a.entity_type}</td>
                  <td className="px-4 py-2.5 text-amber-300">{a.entity_id}</td>
                  <td className="px-4 py-2.5 text-slate-400">{a.details ? JSON.stringify(a.details) : "—"}</td>
                </tr>
              ))}
              {auditLogs.length === 0 && <tr><td colSpan={6} className="py-10 text-center text-slate-500 font-sans">لاگ Audit ثبت نشده است.</td></tr>}
            </tbody>
          </table>
        </div>
      )}

      {subTab === "auth" && (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right font-mono">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800 font-sans">
              <tr><th className="px-4 py-3">زمان</th><th className="px-4 py-3">نام کاربری</th><th className="px-4 py-3">روش</th><th className="px-4 py-3">RAS</th><th className="px-4 py-3">نتیجه</th><th className="px-4 py-3">علت</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {authLogs.map((l) => (
                <tr key={l.id}>
                  <td className="px-4 py-2.5 text-slate-400">{new Date(l.created_at).toLocaleTimeString("fa-IR")}</td>
                  <td className="px-4 py-2.5 text-white font-bold">{l.username}</td>
                  <td className="px-4 py-2.5 text-cyan-300">{l.auth_method}</td>
                  <td className="px-4 py-2.5">{l.ras_name}</td>
                  <td className="px-4 py-2.5">
                    {l.result === "ACCEPT" ? (
                      <span className="text-emerald-400 flex items-center gap-1"><CheckCircle2 className="w-3.5 h-3.5" /> ACCEPT</span>
                    ) : (
                      <span className="text-rose-400 flex items-center gap-1"><ShieldAlert className="w-3.5 h-3.5" /> REJECT</span>
                    )}
                  </td>
                  <td className="px-4 py-2.5 text-rose-300">{l.reject_reason || "—"}</td>
                </tr>
              ))}
              {authLogs.length === 0 && <tr><td colSpan={6} className="py-10 text-center text-slate-500 font-sans">لاگ احراز هویتی ثبت نشده است.</td></tr>}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

export function GraphsSection({ stats }: { stats: DashboardStats | null }) {
  const byGroup = Object.entries(stats?.users_by_group || {});
  const maxGroup = Math.max(1, ...byGroup.map(([, v]) => v));
  const byRAS = Object.entries(stats?.online_by_ras || {});
  const byProto = Object.entries(stats?.online_by_protocol || {});
  const totalAuth = (stats?.recent_auth_accepts || 0) + (stats?.recent_auth_rejects || 0);
  const acceptPct = totalAuth > 0 ? Math.round(((stats?.recent_auth_accepts || 0) / totalAuth) * 100) : 100;

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-4">
        <h3 className="font-bold text-white text-sm">توزیع کاربران بر اساس گروه‌ها (1/3/6/12 ماهه و حجمی)</h3>
        <div className="space-y-3">
          {byGroup.map(([name, count]) => (
            <div key={name} className="space-y-1">
              <div className="flex justify-between text-xs font-mono">
                <span className="text-slate-200">{name}</span>
                <span className="text-cyan-300 font-bold">{count} کاربر</span>
              </div>
              <div className="h-2.5 rounded-full bg-slate-950 overflow-hidden">
                <div className="h-full bg-gradient-to-l from-cyan-400 to-violet-500 rounded-full" style={{ width: `${Math.round((count / maxGroup) * 100)}%` }} />
              </div>
            </div>
          ))}
          {byGroup.length === 0 && <div className="text-xs text-slate-500 py-6 text-center">هنوز کاربری در گروه‌ها ثبت نشده است.</div>}
        </div>
      </div>

      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-4">
        <h3 className="font-bold text-white text-sm">نسبت سلامت احراز هویت (۲۴ ساعت اخیر)</h3>
        <div className="flex items-center gap-6">
          <div className="w-28 h-28 rounded-full border-8 border-slate-800 flex items-center justify-center relative" style={{ background: `conic-gradient(#10b981 ${acceptPct}%, #f43f5e 0)` }}>
            <div className="w-20 h-20 rounded-full bg-slate-950 flex flex-col items-center justify-center">
              <span className="text-lg font-extrabold font-mono text-white">{acceptPct}%</span>
              <span className="text-[10px] text-slate-400">Accept</span>
            </div>
          </div>
          <div className="space-y-2 text-xs font-mono">
            <div className="text-emerald-400">✓ Access-Accept: {stats?.recent_auth_accepts ?? 0}</div>
            <div className="text-rose-400">✗ Access-Reject: {stats?.recent_auth_rejects ?? 0}</div>
            <div className="text-cyan-300">↓ ترافیک آنلاین دانلود: {formatBytes(stats?.live_download_bytes ?? 0)}</div>
            <div className="text-sky-300">↑ ترافیک آنلاین آپلود: {formatBytes(stats?.live_upload_bytes ?? 0)}</div>
          </div>
        </div>
      </div>

      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-3">
        <h3 className="font-bold text-white text-sm">کاربران آنلاین به تفکیک RAS</h3>
        {byRAS.length > 0 ? (
          byRAS.map(([r, c]) => (
            <div key={r} className="flex justify-between text-xs font-mono p-2.5 rounded-xl bg-slate-950 border border-slate-800">
              <span>{r}</span>
              <span className="text-emerald-400 font-bold">{c} آنلاین</span>
            </div>
          ))
        ) : (
          <div className="text-xs text-slate-500 py-6 text-center">در حال حاضر نشست آنلاینی روی RASها وجود ندارد.</div>
        )}
      </div>

      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-3">
        <h3 className="font-bold text-white text-sm">کاربران آنلاین به تفکیک پروتکل (L2TP / PPTP / SSTP / WireGuard / OpenVPN)</h3>
        {byProto.length > 0 ? (
          byProto.map(([p, c]) => (
            <div key={p} className="flex justify-between text-xs font-mono p-2.5 rounded-xl bg-slate-950 border border-slate-800">
              <span className="uppercase text-cyan-300">{p}</span>
              <span className="text-white font-bold">{c} نشست</span>
            </div>
          ))
        ) : (
          <div className="text-xs text-slate-500 py-6 text-center">در حال حاضر نشست فعالی وجود ندارد.</div>
        )}
      </div>
    </div>
  );
}
