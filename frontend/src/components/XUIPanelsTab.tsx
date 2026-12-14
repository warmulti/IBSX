"use client";

import React, { useState } from "react";
import { Plus, Radio, RefreshCw, Server, Trash2, CheckCircle2, AlertTriangle, Edit3, KeyRound, User } from "lucide-react";
import { apiFetch, XUIInbound, XUIPanel } from "@/lib/api";

interface Props {
  token: string;
  panels: XUIPanel[];
  onRefresh: () => void;
}

const EMPTY_XUI = {
  name: "",
  base_url: "https://",
  auth_mode: "api_key" as "api_key" | "password",
  api_key: "",
  username: "",
  password: "",
  public_host: "",
  sub_base_url: "",
  insecure_tls: true,
  is_active: true,
  description: "",
};

export function XUIPanelsTab({ token, panels, onRefresh }: Props) {
  const [showForm, setShowForm] = useState(false);
  const [editID, setEditID] = useState<string | null>(null);
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [testState, setTestState] = useState<
    Record<string, { loading?: boolean; ok?: boolean; message?: string; inbounds?: XUIInbound[] }>
  >({});

  const [form, setForm] = useState(EMPTY_XUI);

  function startAdd() {
    setEditID(null);
    setForm(EMPTY_XUI);
    setErr("");
    setMsg("");
    setShowForm(true);
  }

  function startEdit(p: XUIPanel) {
    setEditID(p.id);
    const usesKey = Boolean(p.api_key) || !p.username;
    setForm({
      name: p.name || "",
      base_url: p.base_url || "https://",
      auth_mode: usesKey ? "api_key" : "password",
      api_key: "",
      username: p.username || "",
      password: "",
      public_host: p.public_host || "",
      sub_base_url: p.sub_base_url || "",
      insecure_tls: p.insecure_tls ?? true,
      is_active: p.is_active ?? true,
      description: p.description || "",
    });
    setErr("");
    setMsg("");
    setShowForm(true);
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      const payload = {
        name: form.name,
        base_url: form.base_url,
        api_key: form.auth_mode === "api_key" ? form.api_key : "",
        username: form.auth_mode === "password" ? form.username : "",
        password: form.auth_mode === "password" ? form.password : "",
        public_host: form.public_host,
        sub_base_url: form.sub_base_url,
        insecure_tls: form.insecure_tls,
        is_active: form.is_active,
        description: form.description,
      };
      if (editID) {
        await apiFetch(`/api/v1/xui-panels/${editID}`, token, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
        setMsg(`تنظیمات پنل 3X-UI «${form.name}» با موفقیت ذخیره شد.`);
      } else {
        await apiFetch("/api/v1/xui-panels", token, {
          method: "POST",
          body: JSON.stringify(payload),
        });
        setMsg(`پنل 3X-UI «${form.name}» با موفقیت اضافه شد.`);
      }
      setShowForm(false);
      setEditID(null);
      setForm(EMPTY_XUI);
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ذخیره پنل 3X-UI");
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
            اتصال به پنل‌های سنایی 3X-UI (API Key / Bearer Token و نام کاربری)
          </h3>
          <p className="text-xs text-slate-400 mt-0.5">
            پشتیبانی کامل از <strong>API Key (Authorization: Bearer)</strong> نسخه‌های جدید سنایی 3X-UI و همچنین روش قدیمی یوزرنیم/رمز عبور.
          </p>
        </div>
        <button
          onClick={() => (showForm && !editID ? setShowForm(false) : startAdd())}
          className="px-4 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-bold text-sm flex items-center gap-1.5"
        >
          <Plus className="w-4 h-4" /> افزودن سرور 3X-UI
        </button>
      </div>

      {msg && <div className="p-3 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs">{msg}</div>}
      {err && <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs">{err}</div>}

      {showForm && (
        <form onSubmit={handleSave} className="p-5 rounded-2xl bg-slate-900/90 border border-cyan-500/30 grid grid-cols-1 md:grid-cols-3 gap-3">
          <div className="md:col-span-3 flex flex-wrap items-center justify-between gap-2 border-b border-slate-800 pb-2">
            <h4 className="font-bold text-cyan-300 text-sm">
              {editID ? `✏️ ویرایش پنل 3X-UI (${form.name})` : "➕ افزودن سرور 3X-UI جدید"}
            </h4>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setForm({ ...form, auth_mode: "api_key" })}
                className={`px-3 py-1 rounded-lg text-xs font-semibold flex items-center gap-1 ${
                  form.auth_mode === "api_key"
                    ? "bg-emerald-500 text-slate-950"
                    : "bg-slate-800 text-slate-300"
                }`}
              >
                <KeyRound className="w-3.5 h-3.5" /> API Key (پیشنهادی)
              </button>
              <button
                type="button"
                onClick={() => setForm({ ...form, auth_mode: "password" })}
                className={`px-3 py-1 rounded-lg text-xs font-semibold flex items-center gap-1 ${
                  form.auth_mode === "password"
                    ? "bg-cyan-500 text-slate-950"
                    : "bg-slate-800 text-slate-300"
                }`}
              >
                <User className="w-3.5 h-3.5" /> یوزر و رمز عبور
              </button>
              <label className="flex items-center gap-1.5 text-xs text-slate-300 cursor-pointer mr-2">
                <input type="checkbox" checked={form.is_active} onChange={(e) => setForm({ ...form, is_active: e.target.checked })} />
                فعال
              </label>
            </div>
          </div>

          <input required placeholder="نام سرور (مثلاً SibSub-3XUI)" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
          <input required placeholder="آدرس کامل پنل (https://domain:8080/webpath/)" value={form.base_url} onChange={(e) => setForm({ ...form, base_url: e.target.value })} className="md:col-span-2 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono dir-ltr text-left" />

          {form.auth_mode === "api_key" ? (
            <input
              required={!editID}
              type="password"
              placeholder={editID ? "کلید API جدید (خالی = حفظ کلید فعلی)" : "API Key (Bearer Token از تنظیمات 3X-UI)"}
              value={form.api_key}
              onChange={(e) => setForm({ ...form, api_key: e.target.value })}
              className="md:col-span-2 rounded-xl bg-slate-950 border border-emerald-500/40 px-3 py-2 text-sm font-mono dir-ltr text-left"
            />
          ) : (
            <>
              <input required={!editID} placeholder="نام کاربری 3X-UI" value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
              <input required={!editID} type="password" placeholder={editID ? "رمز جدید (خالی = بدون تغییر)" : "رمز عبور 3X-UI"} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
            </>
          )}

          <input placeholder="دامنه/IP عمومی برای لینک vless:// (اختیاری)" value={form.public_host} onChange={(e) => setForm({ ...form, public_host: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono dir-ltr text-left" />
          <input placeholder="آدرس پایه سابسکریپشن (https://sub.domain:2096/sub)" value={form.sub_base_url} onChange={(e) => setForm({ ...form, sub_base_url: e.target.value })} className="md:col-span-2 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono dir-ltr text-left" />
          <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
            <input type="checkbox" checked={form.insecure_tls} onChange={(e) => setForm({ ...form, insecure_tls: e.target.checked })} />
            پذیرش گواهی SSL خودامضا (Self-Signed)
          </label>

          <div className="md:col-span-3 flex justify-end gap-2">
            <button type="button" onClick={() => { setShowForm(false); setEditID(null); }} className="px-4 py-2 rounded-xl bg-slate-800 text-sm">انصراف</button>
            <button type="submit" className="px-5 py-2 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm">
              {editID ? "ذخیره تغییرات پنل" : "ذخیره پنل 3X-UI"}
            </button>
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
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-bold text-white text-base">{p.name}</span>
                    <span className="px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 text-[11px] font-mono">Sanaei 3X-UI</span>
                    <span className={`px-2 py-0.5 rounded text-[11px] font-mono ${p.api_key ? "bg-violet-500/15 text-violet-300" : "bg-slate-800 text-slate-300"}`}>
                      {p.api_key ? "🔑 API Key" : "👤 User/Pass"}
                    </span>
                    {!p.is_active && <span className="px-2 py-0.5 rounded bg-rose-500/15 text-rose-300 text-[10px]">غیرفعال</span>}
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
                    onClick={() => startEdit(p)}
                    className="px-3 py-1.5 rounded-xl bg-slate-800 hover:bg-cyan-500/20 text-cyan-300 text-xs font-semibold flex items-center gap-1"
                  >
                    <Edit3 className="w-3.5 h-3.5" /> ویرایش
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
