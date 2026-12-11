"use client";

import React, { useState } from "react";
import { Activity, Gauge, PowerOff, ShieldAlert, CheckCircle2, History } from "lucide-react";
import {
  ActiveSession,
  apiFetch,
  AuthLog,
  ConnectionLog,
  formatBytes,
  formatDuration,
} from "@/lib/api";

export function SessionsTab({
  token,
  sessions,
  onRefresh,
}: {
  token: string;
  sessions: ActiveSession[];
  onRefresh: () => void;
}) {
  const [statusMsg, setStatusMsg] = useState("");

  async function handleKick(s: ActiveSession) {
    setStatusMsg("");
    try {
      await apiFetch(`/api/v1/sessions/${s.id}/kick?force=true`, token, {
        method: "POST",
      });
      setStatusMsg(`نشست کاربر ${s.username} قطع شد.`);
      onRefresh();
    } catch (err: unknown) {
      setStatusMsg(err instanceof Error ? err.message : "خطا در قطع اتصال");
    }
  }

  async function handleCoASpeed(s: ActiveSession) {
    const down = prompt("سرعت دانلود جدید (Kbps) مثلاً 4096:", "4096");
    if (!down) return;
    const up = prompt("سرعت آپلود جدید (Kbps) مثلاً 2048:", "2048");
    if (!up) return;
    try {
      await apiFetch(`/api/v1/sessions/${s.id}/rate-limit`, token, {
        method: "POST",
        body: JSON.stringify({
          download_kbps: parseInt(down, 10),
          upload_kbps: parseInt(up, 10),
        }),
      });
      setStatusMsg(`درخواست CoA تغییر سرعت برای ${s.username} ارسال شد.`);
      onRefresh();
    } catch (err: unknown) {
      setStatusMsg(err instanceof Error ? err.message : "خطا در ارسال CoA");
    }
  }

  return (
    <div className="space-y-4">
      {statusMsg && (
        <div className="p-3 rounded-xl bg-cyan-500/10 border border-cyan-500/30 text-cyan-200 text-sm">
          {statusMsg}
        </div>
      )}
      <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
        <table className="w-full text-sm text-right">
          <thead className="bg-slate-950/60 text-slate-400 text-xs uppercase border-b border-slate-800">
            <tr>
              <th className="px-4 py-3">کاربر</th>
              <th className="px-4 py-3">RAS / پروتکل</th>
              <th className="px-4 py-3">Framed IP / Caller</th>
              <th className="px-4 py-3">مدت اتصال</th>
              <th className="px-4 py-3">دانلود / آپلود</th>
              <th className="px-4 py-3 text-left">کنترل زنده (CoA / PoD)</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-800/70">
            {sessions.map((s) => (
              <tr key={s.id} className="hover:bg-slate-800/30">
                <td className="px-4 py-3 font-mono font-semibold text-white flex items-center gap-2">
                  <span className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse" />
                  {s.username}
                </td>
                <td className="px-4 py-3">
                  <div className="text-slate-200 text-xs">{s.ras_name}</div>
                  <span className="text-[10px] font-mono uppercase px-1.5 py-0.5 rounded bg-cyan-500/15 text-cyan-300">
                    {s.protocol}
                  </span>
                </td>
                <td className="px-4 py-3 font-mono text-xs text-slate-300">
                  <div>{s.framed_ip_address || "—"}</div>
                  <div className="text-slate-500">{s.calling_station_id || s.nas_ip_address}</div>
                </td>
                <td className="px-4 py-3 font-mono text-xs text-slate-300">
                  {formatDuration(s.session_time_sec)}
                </td>
                <td className="px-4 py-3 font-mono text-xs">
                  <span className="text-emerald-300">↓ {formatBytes(s.output_octets)}</span>
                  <span className="mx-1.5 text-slate-600">/</span>
                  <span className="text-sky-300">↑ {formatBytes(s.input_octets)}</span>
                </td>
                <td className="px-4 py-3">
                  <div className="flex justify-end gap-2">
                    <button
                      onClick={() => handleCoASpeed(s)}
                      className="px-2.5 py-1.5 rounded-lg bg-amber-500/10 hover:bg-amber-500/20 text-amber-300 text-xs flex items-center gap-1"
                    >
                      <Gauge className="w-3.5 h-3.5" />
                      CoA سرعت
                    </button>
                    <button
                      onClick={() => handleKick(s)}
                      className="px-2.5 py-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 text-xs flex items-center gap-1"
                    >
                      <PowerOff className="w-3.5 h-3.5" />
                      قطع (Kick)
                    </button>
                  </div>
                </td>
              </tr>
            ))}
            {sessions.length === 0 && (
              <tr>
                <td colSpan={6} className="px-4 py-12 text-center text-slate-500">
                  <Activity className="w-6 h-6 mx-auto mb-2 opacity-40" />
                  در حال حاضر هیچ کاربر آنلاینی متصل نیست. (با ابزار <code className="text-cyan-400">radtest</code> یا روتر میکروتیک تست کنید)
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function LogsTab({
  authLogs,
  connLogs,
}: {
  authLogs: AuthLog[];
  connLogs: ConnectionLog[];
}) {
  const [sub, setSub] = useState<"auth" | "cdr">("auth");

  return (
    <div className="space-y-4">
      <div className="flex gap-2">
        <button
          onClick={() => setSub("auth")}
          className={`px-4 py-2 rounded-xl text-sm font-medium flex items-center gap-1.5 ${
            sub === "auth"
              ? "bg-cyan-500 text-slate-950 font-bold"
              : "bg-slate-900 text-slate-300 border border-slate-800"
          }`}
        >
          <ShieldAlert className="w-4 h-4" />
          لاگ احراز هویت RADIUS ({authLogs.length})
        </button>
        <button
          onClick={() => setSub("cdr")}
          className={`px-4 py-2 rounded-xl text-sm font-medium flex items-center gap-1.5 ${
            sub === "cdr"
              ? "bg-cyan-500 text-slate-950 font-bold"
              : "bg-slate-900 text-slate-300 border border-slate-800"
          }`}
        >
          <History className="w-4 h-4" />
          تاریخچه اتصال‌ها / CDR ({connLogs.length})
        </button>
      </div>

      {sub === "auth" ? (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800">
              <tr>
                <th className="px-4 py-3">زمان</th>
                <th className="px-4 py-3">نام کاربری</th>
                <th className="px-4 py-3">پروتکل Auth</th>
                <th className="px-4 py-3">RAS</th>
                <th className="px-4 py-3">نتیجه</th>
                <th className="px-4 py-3">علت / جزئیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70 font-mono">
              {authLogs.map((l) => (
                <tr key={l.id}>
                  <td className="px-4 py-2.5 text-slate-400">
                    {new Date(l.created_at).toLocaleTimeString("fa-IR")}
                  </td>
                  <td className="px-4 py-2.5 text-white font-semibold">{l.username}</td>
                  <td className="px-4 py-2.5 text-cyan-300">{l.auth_method}</td>
                  <td className="px-4 py-2.5 text-slate-300">{l.ras_name}</td>
                  <td className="px-4 py-2.5">
                    {l.result === "ACCEPT" ? (
                      <span className="inline-flex items-center gap-1 text-emerald-400">
                        <CheckCircle2 className="w-3.5 h-3.5" /> ACCEPT
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1 text-rose-400">
                        <ShieldAlert className="w-3.5 h-3.5" /> REJECT
                      </span>
                    )}
                  </td>
                  <td className="px-4 py-2.5 text-rose-300">{l.reject_reason || "—"}</td>
                </tr>
              ))}
              {authLogs.length === 0 && (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-slate-500 font-sans">
                    هنوز رویداد احراز هویتی ثبت نشده است.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
          <table className="w-full text-xs text-right">
            <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800">
              <tr>
                <th className="px-4 py-3">کاربر</th>
                <th className="px-4 py-3">RAS / پروتکل</th>
                <th className="px-4 py-3">IP</th>
                <th className="px-4 py-3">مدت</th>
                <th className="px-4 py-3">دانلود / آپلود</th>
                <th className="px-4 py-3">علت قطع</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70 font-mono">
              {connLogs.map((c) => (
                <tr key={c.id}>
                  <td className="px-4 py-2.5 text-white font-semibold">{c.username}</td>
                  <td className="px-4 py-2.5 text-slate-300">
                    {c.ras_name} ({c.protocol})
                  </td>
                  <td className="px-4 py-2.5 text-slate-400">{c.framed_ip_address || "—"}</td>
                  <td className="px-4 py-2.5 text-slate-300">{formatDuration(c.session_time_sec)}</td>
                  <td className="px-4 py-2.5">
                    <span className="text-emerald-300">↓ {formatBytes(c.output_octets)}</span>
                    {" / "}
                    <span className="text-sky-300">↑ {formatBytes(c.input_octets)}</span>
                  </td>
                  <td className="px-4 py-2.5 text-amber-300">{c.terminate_cause}</td>
                </tr>
              ))}
              {connLogs.length === 0 && (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-slate-500 font-sans">
                    تاریخچه اتصالی ثبت نشده است.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
