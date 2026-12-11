"use client";

import React, { useState } from "react";
import {
  Plus,
  RefreshCw,
  Search,
  Trash2,
  Zap,
  UserX,
  CheckCircle2,
  Ban,
} from "lucide-react";
import {
  apiFetch,
  ChargePlan,
  formatBytes,
  User,
  UserGroup,
} from "@/lib/api";

interface Props {
  token: string;
  users: User[];
  groups: UserGroup[];
  plans: ChargePlan[];
  onRefresh: () => void;
}

export function UsersTab({ token, users, groups, plans, onRefresh }: Props) {
  const [search, setSearch] = useState("");
  const [showCreate, setShowCreate] = useState(false);
  const [rechargeUser, setRechargeUser] = useState<User | null>(null);
  const [error, setError] = useState("");

  const [form, setForm] = useState({
    username: "",
    password_plain: "",
    full_name: "",
    phone: "",
    group_id: groups[0]?.id || "",
    charge_plan_id: plans[0]?.id || "",
    traffic_gb: "50",
    simultaneous_use: "2",
    static_ip: "",
    mac_binding: "",
  });

  const [rechargeForm, setRechargeForm] = useState({
    add_traffic_gb: "20",
    add_days: "30",
    reset_usage: false,
    comment: "شارژ دستی ادمین",
  });

  const filtered = users.filter(
    (u) =>
      u.username.toLowerCase().includes(search.toLowerCase()) ||
      u.full_name.toLowerCase().includes(search.toLowerCase()) ||
      u.phone.includes(search)
  );

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    try {
      const gb = parseFloat(form.traffic_gb) || 0;
      const sim = parseInt(form.simultaneous_use, 10) || 1;
      await apiFetch("/api/v1/users", token, {
        method: "POST",
        body: JSON.stringify({
          username: form.username,
          password_plain: form.password_plain,
          full_name: form.full_name,
          phone: form.phone,
          group_id: form.group_id || null,
          charge_plan_id: form.charge_plan_id || null,
          traffic_limit_bytes: Math.round(gb * 1024 * 1024 * 1024),
          simultaneous_use: sim,
          static_ip: form.static_ip,
          mac_binding: form.mac_binding,
          status: "active",
        }),
      });
      setShowCreate(false);
      setForm({ ...form, username: "", password_plain: "", full_name: "", phone: "" });
      onRefresh();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "خطا در ایجاد کاربر");
    }
  }

  async function handleRecharge(e: React.FormEvent) {
    e.preventDefault();
    if (!rechargeUser) return;
    try {
      await apiFetch(`/api/v1/users/${rechargeUser.id}/recharge`, token, {
        method: "POST",
        body: JSON.stringify({
          add_traffic_gb: parseFloat(rechargeForm.add_traffic_gb) || 0,
          add_days: parseInt(rechargeForm.add_days, 10) || 0,
          reset_usage: rechargeForm.reset_usage,
          comment: rechargeForm.comment,
        }),
      });
      setRechargeUser(null);
      onRefresh();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "خطا در شارژ کاربر");
    }
  }

  async function toggleStatus(u: User) {
    const nextStatus = u.status === "active" ? "disabled" : "active";
    await apiFetch(`/api/v1/users/${u.id}`, token, {
      method: "PUT",
      body: JSON.stringify({ ...u, status: nextStatus }),
    });
    onRefresh();
  }

  async function deleteUser(u: User) {
    if (!confirm(`کاربر ${u.username} حذف شود؟`)) return;
    await apiFetch(`/api/v1/users/${u.id}`, token, { method: "DELETE" });
    onRefresh();
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="relative flex-1 min-w-[240px] max-w-md">
          <Search className="w-4 h-4 text-slate-400 absolute right-3 top-1/2 -translate-y-1/2" />
          <input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="جستجوی نام کاربری، نام یا شماره موبایل..."
            className="w-full rounded-xl bg-slate-900/90 border border-slate-800 pr-10 pl-4 py-2.5 text-sm focus:outline-none focus:border-cyan-500"
          />
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={onRefresh}
            className="px-3 py-2.5 rounded-xl bg-slate-900 border border-slate-800 hover:bg-slate-800 text-slate-300 text-sm flex items-center gap-1.5"
          >
            <RefreshCw className="w-4 h-4" />
            بروزرسانی
          </button>
          <button
            onClick={() => setShowCreate(!showCreate)}
            className="px-4 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold text-sm flex items-center gap-1.5 shadow-lg shadow-cyan-500/20"
          >
            <Plus className="w-4 h-4" />
            کاربر جدید
          </button>
        </div>
      </div>

      {error && (
        <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-sm">
          {error}
        </div>
      )}

      {showCreate && (
        <form
          onSubmit={handleCreate}
          className="p-5 rounded-2xl bg-slate-900/90 border border-slate-800 grid grid-cols-1 md:grid-cols-3 gap-4"
        >
          <h3 className="md:col-span-3 text-base font-bold text-cyan-300">
            ساخت اکانت مشترک جدید (VPN / PPP / Hotspot)
          </h3>
          <input
            required
            placeholder="نام کاربری (Username)"
            value={form.username}
            onChange={(e) => setForm({ ...form, username: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm dir-ltr"
          />
          <input
            required
            placeholder="رمز عبور (برای PAP/CHAP/MS-CHAPv2)"
            value={form.password_plain}
            onChange={(e) => setForm({ ...form, password_plain: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm dir-ltr"
          />
          <input
            placeholder="نام و نام خانوادگی"
            value={form.full_name}
            onChange={(e) => setForm({ ...form, full_name: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
          />
          <select
            value={form.group_id}
            onChange={(e) => setForm({ ...form, group_id: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
          >
            <option value="">بدون گروه</option>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                گروه: {g.name}
              </option>
            ))}
          </select>
          <select
            value={form.charge_plan_id}
            onChange={(e) => setForm({ ...form, charge_plan_id: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
          >
            <option value="">ارث‌بری تعرفه از گروه</option>
            {plans.map((p) => (
              <option key={p.id} value={p.id}>
                تعرفه: {p.name}
              </option>
            ))}
          </select>
          <input
            type="number"
            placeholder="سقف حجم (GB) - صفر = از تعرفه"
            value={form.traffic_gb}
            onChange={(e) => setForm({ ...form, traffic_gb: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
          />
          <input
            type="number"
            placeholder="تعداد کاربر همزمان (Simultaneous-Use)"
            value={form.simultaneous_use}
            onChange={(e) => setForm({ ...form, simultaneous_use: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
          />
          <input
            placeholder="Static IP (اختیاری)"
            value={form.static_ip}
            onChange={(e) => setForm({ ...form, static_ip: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
          />
          <input
            placeholder="قفل MAC / Caller-ID (اختیاری)"
            value={form.mac_binding}
            onChange={(e) => setForm({ ...form, mac_binding: e.target.value })}
            className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
          />
          <div className="md:col-span-3 flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setShowCreate(false)}
              className="px-4 py-2 rounded-xl bg-slate-800 text-sm"
            >
              انصراف
            </button>
            <button
              type="submit"
              className="px-5 py-2 rounded-xl bg-cyan-500 text-slate-950 font-semibold text-sm"
            >
              ذخیره کاربر
            </button>
          </div>
        </form>
      )}

      {rechargeUser && (
        <form
          onSubmit={handleRecharge}
          className="p-5 rounded-2xl bg-emerald-950/30 border border-emerald-500/30 grid grid-cols-1 md:grid-cols-4 gap-3 items-end"
        >
          <div className="md:col-span-4 flex items-center justify-between">
            <h4 className="font-bold text-emerald-300">
              شارژ سریع کاربر: <span className="font-mono">{rechargeUser.username}</span>
            </h4>
            <button
              type="button"
              onClick={() => setRechargeUser(null)}
              className="text-xs text-slate-400 hover:text-white"
            >
              بستن
            </button>
          </div>
          <div>
            <label className="text-xs text-slate-400 block mb-1">افزایش حجم (GB)</label>
            <input
              type="number"
              value={rechargeForm.add_traffic_gb}
              onChange={(e) =>
                setRechargeForm({ ...rechargeForm, add_traffic_gb: e.target.value })
              }
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="text-xs text-slate-400 block mb-1">تمدید اعتبار (روز)</label>
            <input
              type="number"
              value={rechargeForm.add_days}
              onChange={(e) =>
                setRechargeForm({ ...rechargeForm, add_days: e.target.value })
              }
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
            />
          </div>
          <label className="flex items-center gap-2 text-sm text-slate-200 pb-2 cursor-pointer">
            <input
              type="checkbox"
              checked={rechargeForm.reset_usage}
              onChange={(e) =>
                setRechargeForm({ ...rechargeForm, reset_usage: e.target.checked })
              }
              className="rounded accent-emerald-500"
            />
            صفر کردن مصرف قبلی
          </label>
          <button
            type="submit"
            className="px-4 py-2 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-semibold text-sm"
          >
            اعمال شارژ
          </button>
        </form>
      )}

      <div className="rounded-2xl bg-slate-900/70 border border-slate-800 overflow-x-auto">
        <table className="w-full text-sm text-right">
          <thead className="bg-slate-950/60 text-slate-400 text-xs uppercase border-b border-slate-800">
            <tr>
              <th className="px-4 py-3">نام کاربری</th>
              <th className="px-4 py-3">وضعیت</th>
              <th className="px-4 py-3">مصرف حجم</th>
              <th className="px-4 py-3">تاریخ انقضا</th>
              <th className="px-4 py-3">IP ثابت / همزمانی</th>
              <th className="px-4 py-3 text-left">عملیات</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-800/70">
            {filtered.map((u) => {
              const pct =
                u.traffic_limit_bytes > 0
                  ? Math.min(100, Math.round((u.traffic_used_bytes / u.traffic_limit_bytes) * 100))
                  : 0;
              return (
                <tr key={u.id} className="hover:bg-slate-800/30 transition">
                  <td className="px-4 py-3">
                    <div className="font-mono font-semibold text-white">{u.username}</div>
                    <div className="text-xs text-slate-400">{u.full_name || "—"}</div>
                  </td>
                  <td className="px-4 py-3">
                    <span
                      className={`inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-xs font-medium ${
                        u.status === "active"
                          ? "bg-emerald-500/15 text-emerald-300 border border-emerald-500/30"
                          : u.status === "expired"
                          ? "bg-amber-500/15 text-amber-300 border border-amber-500/30"
                          : "bg-rose-500/15 text-rose-300 border border-rose-500/30"
                      }`}
                    >
                      {u.status === "active" ? "فعال" : u.status === "expired" ? "منقضی" : "غیرفعال"}
                    </span>
                  </td>
                  <td className="px-4 py-3 min-w-[180px]">
                    <div className="flex justify-between text-xs mb-1 font-mono">
                      <span className="text-cyan-300">{formatBytes(u.traffic_used_bytes)}</span>
                      <span className="text-slate-400">
                        {u.traffic_limit_bytes > 0 ? formatBytes(u.traffic_limit_bytes) : "نامحدود"}
                      </span>
                    </div>
                    {u.traffic_limit_bytes > 0 && (
                      <div className="h-1.5 rounded-full bg-slate-800 overflow-hidden">
                        <div
                          className={`h-full rounded-full ${
                            pct > 90 ? "bg-rose-500" : pct > 70 ? "bg-amber-400" : "bg-cyan-400"
                          }`}
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                    )}
                  </td>
                  <td className="px-4 py-3 text-xs font-mono text-slate-300">
                    {u.expires_at
                      ? new Date(u.expires_at).toLocaleDateString("fa-IR")
                      : "فعال‌سازی در اولین اتصال"}
                  </td>
                  <td className="px-4 py-3 text-xs font-mono text-slate-400">
                    {u.static_ip || "Pool"} • {u.simultaneous_use ?? "گروه"} همزمان
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center justify-end gap-1.5">
                      <button
                        title="شارژ / تمدید"
                        onClick={() => setRechargeUser(u)}
                        className="p-1.5 rounded-lg bg-emerald-500/10 hover:bg-emerald-500/20 text-emerald-300"
                      >
                        <Zap className="w-4 h-4" />
                      </button>
                      <button
                        title={u.status === "active" ? "غیرفعال‌سازی" : "فعال‌سازی"}
                        onClick={() => toggleStatus(u)}
                        className="p-1.5 rounded-lg bg-amber-500/10 hover:bg-amber-500/20 text-amber-300"
                      >
                        {u.status === "active" ? (
                          <Ban className="w-4 h-4" />
                        ) : (
                          <CheckCircle2 className="w-4 h-4" />
                        )}
                      </button>
                      <button
                        title="قطع نشست‌های کاربر"
                        onClick={async () => {
                          await apiFetch(`/api/v1/users/${u.id}/kick`, token, { method: "POST" });
                          onRefresh();
                        }}
                        className="p-1.5 rounded-lg bg-sky-500/10 hover:bg-sky-500/20 text-sky-300"
                      >
                        <UserX className="w-4 h-4" />
                      </button>
                      <button
                        title="حذف"
                        onClick={() => deleteUser(u)}
                        className="p-1.5 rounded-lg bg-rose-500/10 hover:bg-rose-500/20 text-rose-300"
                      >
                        <Trash2 className="w-4 h-4" />
                      </button>
                    </div>
                  </td>
                </tr>
              );
            })}
            {filtered.length === 0 && (
              <tr>
                <td colSpan={6} className="px-4 py-10 text-center text-slate-500">
                  کاربری یافت نشد.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
