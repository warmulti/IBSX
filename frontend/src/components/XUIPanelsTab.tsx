"use client";

import React, { useState } from "react";
import { Plus, Radio, RefreshCw, Server, Trash2, CheckCircle2, AlertTriangle } from "lucide-react";
import { apiFetch, XUIInbound, XUIPanel } from "@/lib/api";

interface Props {
  token: string;
  panels: XUIPanel[];
  onRefresh: () => void;
}

export function XUIPanelsTab({ token, panels, onRefresh }: Props) {
  const [showAdd, setShowAdd] = useState(false);
  const [err, setErr] = useState("");
  const [testState, setTestState] = useState<
    Record<string, { loading?: boolean; ok?: boolean; message?: string; inbounds?: XUIInbound[] }>
  >({});

  const [form, setForm] = useState({
    name: "",
    base_url: "https://",
    username: "admin",
    password: "",
    public_host: "",
    sub_base_url: "",
    insecure_tls: true,
    description: "",
  });

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    try {
      await apiFetch("/api/v1/xui-panels", token, {
        method: "POST",
        body: JSON.stringify(form),
      });
      setShowAdd(false);
      setForm({
        name: "",
        base_url: "https://",
        username: "admin",
        password: "",
        public_host: "",
        sub_base_url: "",
        insecure_tls: true,
        description: "",
      });
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ثبت پنل 3X-UI");
    }
  }

  async function testPanel(p: XUIPanel) {
    setTestState((s) => ({ ...s, [p.id]: { loading: true } }));
    try {
      const res = await apiFetch<{ ok: boolean; message: string; inbounds?: XUIInbound[] }>(
        `/api/v1/xui-panels/${p.id}/test`,
        token,
        { method: "POST" }
      );
      setTestState((s) => ({ ...s, [p.id]: { loading: false, ...res } }));
    } catch (e: unknown) {
      setTestState((s) => ({
        ...s,
        [p.id]: { loading: false, ok: false, message: e instanceof Error ? e.message : "خطا" },
      }));
    }
  }

  async function syncPanel(p: XUIPanel) {
    setTestState((s) => ({ ...s, [p.id]: { ...s[p.id], loading: true } }));
    try {
      const res = await apiFetch<{ synced_users: number }>(`/api/v1/xui-panels/${p.id}/sync`, token, {
        method: "POST",
      });
      setTestState((s) => ({
        ...s,
        [p.id]: { ...s[p.id], loading: false, ok: true, message: `همگام‌سازی انجام شد (${res.synced_users} کاربر بروزرسانی شد)` },
      }));
      onRefresh();
    } catch (e: unknown) {
      setTestState((s) => ({
        ...s,
        [p.id]: { ...s[p.id], loading: false, ok: false, message: e instanceof Error ? e.message : "خطا در سینک" },
      }));
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="text-base font-bold text-white flex items-center gap-2">
            <Server className="w-5 h-5 text-cyan-400" />
            اتصال به پنل‌های سنایی 3X-UI (VLESS / VMess / Trojan / Reality)
          </h3>
          <p className="text-xs text-slate-400 mt-0.5">
            می‌توانید چندین سرور 3X-UI اضافه کنید و هر گروه (۱/۳/۶/۱۲ ماهه یا حجمی) را به Inbound دلخواه متصل کنید تا اکانت‌ها خودکار ساخته و ترافیک‌شان همگام‌سازی شود.
          </p>
        </div>
        <button
          onClick={() => setShowAdd(!showAdd)}
          className="px-4 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-bold text-sm flex items-center gap-1.5"
        >
          <Plus className="w-4 h-4" /> افزودن سرور 3X-UI
        </button>
      </div>

      {err && <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs">{err}</div>}

      {showAdd && (
        <form onSubmit={handleCreate} className="p-5 rounded-2xl bg-slate-900/90 border border-cyan-500/30 grid grid-cols-1 md:grid-cols-3 gap-3">
          <input required placeholder="نام سرور (مثلاً Germany-3XUI)" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
          <input required placeholder="آدرس کامل پنل (https://ip:2053/webpath)" value={form.base_url} onChange={(e) => setForm({ ...form, base_url: e.target.value })} className="md:col-span-2 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono dir-ltr text-left" />
          <input required placeholder="نام کاربری 3X-UI" value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          <input required type="password" placeholder="رمز عبور 3X-UI" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          <input placeholder="دامنه/IP عمومی برای لینک vless:// (اختیاری)" value={form.public_host} onChange={(e) => setForm({ ...form, public_host: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          <input placeholder="آدرس پایه سابسکریپشن (https://sub.domain:2096/sub)" value={form.sub_base_url} onChange={(e) => setForm({ ...form, sub_base_url: e.target.value })} className="md:col-span-2 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono dir-ltr text-left" />
          <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
            <input type="checkbox" checked={form.insecure_tls} onChange={(e) => setForm({ ...form, insecure_tls: e.target.checked })} />
            پذیرش گواهی SSL خودامضا (Self-Signed)
          </label>
          <div className="md:col-span-3 flex justify-end gap-2">
            <button type="button" onClick={() => setShowAdd(false)} className="px-4 py-2 rounded-xl bg-slate-800 text-sm">انصراف</button>
            <button type="submit" className="px-5 py-2 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm">ذخیره پنل 3X-UI</button>
          </div>
        </form>
      )}

      <div className="grid grid-cols-1 gap-4">
        {panels.map((p) => {
          const st = testState[p.id];
          return (
            <div key={p.id} className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-3">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-bold text-white text-base">{p.name}</span>
                    <span className="px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 text-[11px] font-mono">Sanaei 3X-UI</span>
                  </div>
                  <div className="text-xs font-mono text-cyan-300 mt-1 dir-ltr text-right">{p.base_url}</div>
                  <div className="text-[11px] text-slate-400 mt-0.5">
                    آخرین وضعیت سینک: <span className="font-mono text-slate-300">{p.last_status || "در انتظار همگام‌سازی"}</span>
                  </div>
                </div>
                <div className="flex flex-wrap gap-2">
                  <button
                    disabled={st?.loading}
                    onClick={() => testPanel(p)}
                    className="px-3 py-1.5 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-300 text-xs font-semibold flex items-center gap-1"
                  >
                    <Radio className="w-3.5 h-3.5" /> تست و لیست Inboundها
                  </button>
                  <button
                    disabled={st?.loading}
                    onClick={() => syncPanel(p)}
                    className="px-3 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-300 text-xs font-semibold flex items-center gap-1"
                  >
                    <RefreshCw className="w-3.5 h-3.5" /> همگام‌سازی ترافیک
                  </button>
                  <button
                    onClick={async () => {
                      if (!confirm(`پنل ${p.name} حذف شود؟`)) return;
                      await apiFetch(`/api/v1/xui-panels/${p.id}`, token, { method: "DELETE" });
                      onRefresh();
                    }}
                    className="p-2 rounded-xl bg-rose-500/10 hover:bg-rose-500/20 text-rose-300"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>

              {st?.message && (
                <div
                  className={`p-3 rounded-xl text-xs flex items-center gap-2 ${
                    st.ok
                      ? "bg-emerald-500/10 text-emerald-300 border border-emerald-500/30"
                      : "bg-rose-500/10 text-rose-300 border border-rose-500/30"
                  }`}
                >
                  {st.ok ? <CheckCircle2 className="w-4 h-4 shrink-0" /> : <AlertTriangle className="w-4 h-4 shrink-0" />}
                  {st.message}
                </div>
              )}

              {st?.inbounds && st.inbounds.length > 0 && (
                <div className="rounded-xl bg-slate-950 border border-slate-800 overflow-x-auto">
                  <table className="w-full text-xs text-right font-mono">
                    <thead className="text-slate-400 border-b border-slate-800 font-sans">
                      <tr>
                        <th className="px-3 py-2">Inbound ID</th>
                        <th className="px-3 py-2">Remark</th>
                        <th className="px-3 py-2">پروتکل</th>
                        <th className="px-3 py-2">پورت</th>
                        <th className="px-3 py-2">تعداد کلاینت</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-800/60">
                      {st.inbounds.map((inb) => (
                        <tr key={inb.id}>
                          <td className="px-3 py-2 text-cyan-300 font-bold">#{inb.id}</td>
                          <td className="px-3 py-2 text-white">{inb.remark}</td>
                          <td className="px-3 py-2 uppercase text-violet-300">{inb.protocol}</td>
                          <td className="px-3 py-2">{inb.port}</td>
                          <td className="px-3 py-2 text-emerald-300">{inb.client_count}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          );
        })}

        {panels.length === 0 && (
          <div className="p-10 rounded-2xl bg-slate-900/50 border border-slate-800 text-center text-slate-400 text-sm">
            هنوز پنل سنایی 3X-UI اضافه نشده است. روی دکمه <strong>«افزودن سرور 3X-UI»</strong> کلیک کنید.
          </div>
        )}
      </div>
    </div>
  );
}
