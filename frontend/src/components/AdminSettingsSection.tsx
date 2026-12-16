"use client";

import React, { useState } from "react";
import {
  Database,
  Upload,
  Plus,
  Trash2,
  Edit3,
  Wallet,
  Network,
  Sparkles,
  CheckCircle2,
  AlertTriangle,
  Router,
  Gauge,
  Eraser,
  Server,
  Bot,
  Smartphone,
} from "lucide-react";
import {
  AdminUser,
  apiFetch,
  ChargePlan,
  IBSngRestoreReport,
  IPPool,
  RASDevice,
  UserGroup,
  VSADef,
  XUIPanel,
} from "@/lib/api";
import { RASTab } from "@/components/RASTab";
import { XUIPanelsTab } from "@/components/XUIPanelsTab";
import { TelegramBotTab } from "@/components/TelegramBotTab";
import { SibVPNTab } from "@/components/SibVPNTab";

export function AdminsSection({
  token,
  admins,
  onRefresh,
}: {
  token: string;
  admins: AdminUser[];
  onRefresh: () => void;
}) {
  const [showAdd, setShowAdd] = useState(false);
  const [editID, setEditID] = useState<string | null>(null);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [form, setForm] = useState({
    username: "",
    password: "",
    full_name: "",
    role: "reseller",
    deposit_balance: "1000000",
    deposit_limit: "0",
    discount_percent: "20",
    max_users: "0",
    comment: "",
    is_active: true,
  });

  function startEdit(a: AdminUser) {
    setEditID(a.id);
    setErr("");
    setMsg("");
    setForm({
      username: a.username,
      password: "",
      full_name: a.full_name || "",
      role: a.role || "reseller",
      deposit_balance: String(a.deposit_balance ?? 0),
      deposit_limit: String(a.deposit_limit ?? 0),
      discount_percent: String(a.discount_percent ?? 0),
      max_users: String(a.max_users ?? 0),
      comment: a.comment || "",
      is_active: a.is_active ?? true,
    });
    setShowAdd(true);
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      if (editID) {
        await apiFetch(`/api/v1/admins/${editID}`, token, {
          method: "PUT",
          body: JSON.stringify({
            password: form.password || undefined,
            full_name: form.full_name,
            role: form.role,
            deposit_limit: parseFloat(form.deposit_limit) || 0,
            discount_percent: parseFloat(form.discount_percent) || 0,
            max_users: parseInt(form.max_users, 10) || 0,
            comment: form.comment,
            is_active: form.is_active,
          }),
        });
        setMsg(`تنظیمات نماینده/ادمین «${form.username}» با موفقیت ذخیره شد.`);
      } else {
        await apiFetch("/api/v1/admins", token, {
          method: "POST",
          body: JSON.stringify({
            username: form.username,
            password: form.password,
            full_name: form.full_name,
            role: form.role,
            deposit_balance: parseFloat(form.deposit_balance) || 0,
            deposit_limit: parseFloat(form.deposit_limit) || 0,
            discount_percent: parseFloat(form.discount_percent) || 0,
            max_users: parseInt(form.max_users, 10) || 0,
            comment: form.comment,
          }),
        });
        setMsg(`نماینده/ادمین «${form.username}» با موفقیت ایجاد شد.`);
      }
      setShowAdd(false);
      setEditID(null);
      setForm({ username: "", password: "", full_name: "", role: "reseller", deposit_balance: "1000000", deposit_limit: "0", discount_percent: "20", max_users: "0", comment: "", is_active: true });
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ذخیره");
    }
  }

  async function changeDeposit(a: AdminUser) {
    const raw = prompt(`مبلغ افزایش (+) یا کسر (-) اعتبار برای نماینده ${a.username} (مثلاً 500000 یا -100000):`, "500000");
    if (!raw) return;
    const comment = prompt("توضیحات سند:", "شارژ اعتبار نماینده") || "";
    await apiFetch(`/api/v1/admins/${a.id}/deposit`, token, {
      method: "POST",
      body: JSON.stringify({ delta: parseFloat(raw) || 0, comment }),
    });
    onRefresh();
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-lg font-bold text-white">مدیریت نمایندگان و ادمین‌ها (پنل نمایندگی و اعتبار)</h2>
          <p className="text-xs text-slate-400">نمایندگان با یوزرنیم و رمز خود وارد همین آدرس پنل می‌شوند و پنل اختصاصی نمایندگی با کیف پول اعتبار و کاربران خودشان را می‌بینند.</p>
        </div>
        <button
          onClick={() => {
            setEditID(null);
            setForm({ username: "", password: "", full_name: "", role: "reseller", deposit_balance: "1000000", deposit_limit: "0", discount_percent: "20", max_users: "0", comment: "", is_active: true });
            setShowAdd(!showAdd);
          }}
          className="px-4 py-2 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm flex items-center gap-1.5"
        >
          <Plus className="w-4 h-4" /> افزودن نماینده / ادمین
        </button>
      </div>

      {msg && <div className="p-3 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs">{msg}</div>}
      {err && <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs">{err}</div>}

      {showAdd && (
        <form onSubmit={handleSave} className="p-5 rounded-2xl bg-slate-900/80 border border-cyan-500/30 grid grid-cols-1 md:grid-cols-4 gap-3">
          <div className="md:col-span-4 flex items-center justify-between border-b border-slate-800 pb-2">
            <span className="text-sm font-bold text-cyan-300">{editID ? `✏️ ویرایش نماینده/ادمین (${form.username})` : "➕ افزودن نماینده / ادمین جدید"}</span>
            {editID && (
              <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
                <input type="checkbox" checked={form.is_active} onChange={(e) => setForm({ ...form, is_active: e.target.checked })} />
                فعال (Active)
              </label>
            )}
          </div>
          <input required disabled={!!editID} placeholder="نام کاربری نماینده" value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono disabled:opacity-60" />
          <input required={!editID} type="password" placeholder={editID ? "رمز جدید (خالی = بدون تغییر)" : "رمز عبور"} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          <input placeholder="نام کامل نماینده" value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
          <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm">
            <option value="reseller">نماینده (Reseller - پنل نمایندگی)</option>
            <option value="admin">ادمین (Admin)</option>
            <option value="operator">اپراتور پشتیبانی (Operator)</option>
            <option value="superadmin">سوپر ادمین (Superadmin)</option>
          </select>
          {!editID && (
            <div>
              <label className="text-[11px] text-emerald-400">اعتبار اولیه (تومان)</label>
              <input type="number" value={form.deposit_balance} onChange={(e) => setForm({ ...form, deposit_balance: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-emerald-500/40 px-3 py-2 text-sm font-mono" />
            </div>
          )}
          <div>
            <label className="text-[11px] text-slate-400">سقف بدهی مجاز (Deposit Limit)</label>
            <input type="number" value={form.deposit_limit} onChange={(e) => setForm({ ...form, deposit_limit: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          </div>
          <div>
            <label className="text-[11px] text-amber-400">درصد تخفیف روی تعرفه‌ها (%)</label>
            <input type="number" min={0} max={100} value={form.discount_percent} onChange={(e) => setForm({ ...form, discount_percent: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-amber-500/40 px-3 py-2 text-sm font-mono" />
          </div>
          <div>
            <label className="text-[11px] text-slate-400">سقف تعداد کاربر (0 = نامحدود)</label>
            <input type="number" min={0} value={form.max_users} onChange={(e) => setForm({ ...form, max_users: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          </div>
          <input placeholder="توضیحات" value={form.comment} onChange={(e) => setForm({ ...form, comment: e.target.value })} className="md:col-span-3 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
          <div className="flex justify-end gap-2">
            <button type="button" onClick={() => { setShowAdd(false); setEditID(null); }} className="px-4 py-2 rounded-xl bg-slate-800 text-sm">انصراف</button>
            <button type="submit" className="px-5 py-2 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm">{editID ? "ذخیره تغییرات" : "ثبت نماینده"}</button>
          </div>
        </form>
      )}

      <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
        <table className="w-full text-xs text-right">
          <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800">
            <tr>
              <th className="px-4 py-3">نام کاربری</th>
              <th className="px-4 py-3">نقش</th>
              <th className="px-4 py-3">موجودی اعتبار (تومان)</th>
              <th className="px-4 py-3">سقف بدهی / تخفیف</th>
              <th className="px-4 py-3">توضیحات</th>
              <th className="px-4 py-3 text-left">عملیات</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-800/70">
            {admins.map((a) => (
              <tr key={a.id}>
                <td className="px-4 py-3 font-mono font-bold text-white">{a.username} <span className="text-slate-500 font-sans font-normal">({a.full_name})</span></td>
                <td className="px-4 py-3"><span className={`px-2 py-0.5 rounded font-mono ${a.role === "reseller" ? "bg-emerald-500/15 text-emerald-300" : "bg-violet-500/15 text-violet-300"}`}>{a.role}</span></td>
                <td className="px-4 py-3 font-mono text-emerald-300 font-bold">{Math.round(a.deposit_balance).toLocaleString()}</td>
                <td className="px-4 py-3 font-mono text-slate-300">
                  بدهی: {Math.round(a.deposit_limit || 0).toLocaleString()} • <span className="text-amber-300">{a.discount_percent || 0}% تخفیف</span>
                </td>
                <td className="px-4 py-3 text-slate-400">{a.comment || "—"}</td>
                <td className="px-4 py-3">
                  <div className="flex justify-end gap-1.5">
                    <button onClick={() => startEdit(a)} className="px-2.5 py-1 rounded-lg bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-300 flex items-center gap-1">
                      <Edit3 className="w-3.5 h-3.5" /> ویرایش
                    </button>
                    <button onClick={() => changeDeposit(a)} className="px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-300 flex items-center gap-1">
                      <Wallet className="w-3.5 h-3.5" /> شارژ / کسر اعتبار
                    </button>
                    {a.username !== "admin" && (
                      <button
                        onClick={async () => {
                          if (!confirm(`ادمین ${a.username} حذف شود؟`)) return;
                          await apiFetch(`/api/v1/admins/${a.id}`, token, { method: "DELETE" });
                          onRefresh();
                        }}
                        className="p-1.5 rounded-lg bg-rose-500/10 text-rose-300"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export type SettingSubTab = "bot" | "sibvpn" | "xui" | "restore" | "ras" | "ippool" | "charge" | "clean";

interface SettingProps {
  token: string;
  subTab: SettingSubTab;
  onSubTab: (t: SettingSubTab) => void;
  groups: UserGroup[];
  xuiPanels: XUIPanel[];
  rasList: RASDevice[];
  vendors: string[];
  dictionaries: { builtin: VSADef[]; custom: VSADef[] };
  ipPools: IPPool[];
  plans: ChargePlan[];
  onRefresh: () => void;
}

export function SettingsSection({
  token,
  subTab,
  onSubTab,
  groups,
  xuiPanels,
  rasList,
  vendors,
  dictionaries,
  ipPools,
  plans,
  onRefresh,
}: SettingProps) {
  // IBSng Restore State
  const [file, setFile] = useState<File | null>(null);
  const [conflictMode, setConflictMode] = useState("skip");
  const [importCDRs, setImportCDRs] = useState(false);
  const [defaultSecret, setDefaultSecret] = useState("testing123");
  const [busy, setBusy] = useState(false);
  const [restoreErr, setRestoreErr] = useState("");
  const [report, setReport] = useState<IBSngRestoreReport | null>(null);

  // IP Pool state
  const [poolForm, setPoolForm] = useState({ name: "", start_ip: "10.100.1.10", end_ip: "10.100.1.250", ras_pool_name: "", description: "" });
  // Clean Reports state
  const [cleanDays, setCleanDays] = useState("90");
  const [cleanMsg, setCleanMsg] = useState("");

  async function runRestore(dryRun: boolean) {
    if (!file) {
      setRestoreErr("لطفاً ابتدا فایل بکاپ دیتابیس IBSng را انتخاب کنید (.sql / .sql.gz / .dump)");
      return;
    }
    setBusy(true);
    setRestoreErr("");
    try {
      const fd = new FormData();
      fd.append("file", file);
      fd.append("dry_run", String(dryRun));
      fd.append("conflict_mode", conflictMode);
      fd.append("import_cdrs", String(importCDRs));
      fd.append("default_secret", defaultSecret);
      const rep = await apiFetch<IBSngRestoreReport>("/api/v1/settings/restore-ibsng", token, {
        method: "POST",
        body: fd,
      });
      setReport(rep);
      if (!dryRun) onRefresh();
    } catch (e: unknown) {
      setRestoreErr(e instanceof Error ? e.message : "خطا در پردازش فایل IBSng");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2 border-b border-slate-800 pb-3">
        {(
          [
            ["sibvpn", "📱 اپلیکیشن SibVPN", <Smartphone key="sv" className="w-4 h-4" />],
            ["bot", "🤖 ربات تلگرام", <Bot key="b" className="w-4 h-4" />],
            ["xui", `پنل سنایی 3X-UI (${xuiPanels.length})`, <Server key="x" className="w-4 h-4" />],
            ["restore", "Restore دیتابیس قدیمی IBSng", <Database key="r" className="w-4 h-4" />],
            ["ras", `RAS & VSA (${rasList.length})`, <Router key="ras" className="w-4 h-4" />],
            ["ippool", `IP Pool (${ipPools.length})`, <Network key="ip" className="w-4 h-4" />],
            ["charge", `Charge Rules (${plans.length})`, <Gauge key="ch" className="w-4 h-4" />],
            ["clean", "Clean Reports", <Eraser key="cl" className="w-4 h-4" />],
          ] as [SettingSubTab, string, React.ReactNode][]
        ).map(([k, label, icon]) => (
          <button
            key={k}
            onClick={() => onSubTab(k)}
            className={`px-3.5 py-2 rounded-xl text-xs font-semibold flex items-center gap-1.5 transition ${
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

      {/* SIBVPN APP SETTINGS */}
      {subTab === "sibvpn" && <SibVPNTab token={token} groups={groups} />}

      {/* NATIVE TELEGRAM BOT */}
      {subTab === "bot" && <TelegramBotTab token={token} />}

      {/* 0. SANAEI 3X-UI PANELS */}
      {subTab === "xui" && (
        <XUIPanelsTab token={token} panels={xuiPanels} onRefresh={onRefresh} />
      )}

      {/* 1. IBSng DATABASE RESTORE */}
      {subTab === "restore" && (
        <div className="space-y-4">
          <div className="p-6 rounded-2xl bg-gradient-to-br from-slate-900 to-cyan-950/30 border border-cyan-500/30 space-y-4">
            <div className="flex items-start gap-3">
              <div className="p-2.5 rounded-xl bg-cyan-500/15 text-cyan-400">
                <Database className="w-6 h-6" />
              </div>
              <div>
                <h3 className="text-base font-bold text-white">بازگردانی مستقیم دیتابیس قدیمی IBSng (PostgreSQL Migration)</h3>
                <p className="text-xs text-slate-400 mt-1 leading-relaxed">
                  بکاپ دیتابیس PostgreSQL سرور IBSng قدیمی خود را با فرمت <code className="text-cyan-300">.sql</code>، <code className="text-cyan-300">.sql.gz</code> یا <code className="text-cyan-300">.dump / .backup</code> آپلود کنید. سیستم تمام جداول واقعی IBSng (<code className="text-amber-300">admins, groups, group_attrs, users, normal_users, user_attrs, ras, ippool, charges, add_user_saves, connection_log</code>) را با حفظ یوزرنیم، رمز عبور، تاریخ اولین اتصال (<code className="text-cyan-300">first_login</code>)، انقضای ۱/۳/۶/۱۲ ماهه و قفل کاربران مستقیماً در PostgreSQL ریستور می‌کند.
                </p>
              </div>
            </div>

            <div className="p-3 rounded-xl bg-slate-950/80 border border-slate-800 text-[11px] font-mono text-emerald-300 dir-ltr text-left">
              # دستور گرفتن بکاپ از سرور IBSng قدیمی:<br />
              su - postgres -c &quot;pg_dump IBSng | gzip &gt; /tmp/ibsng_backup.sql.gz&quot;
            </div>

            <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
              <label className="md:col-span-3 flex flex-col items-center justify-center p-6 rounded-2xl border-2 border-dashed border-slate-700 hover:border-cyan-500/60 bg-slate-950/60 cursor-pointer transition">
                <Upload className="w-7 h-7 text-cyan-400 mb-2" />
                <span className="text-sm font-semibold text-white">
                  {file ? `فایل انتخاب‌شده: ${file.name} (${(file.size / 1024 / 1024).toFixed(2)} MB)` : "کلیک کنید و فایل بکاپ IBSng (.sql / .sql.gz / .dump) را انتخاب کنید"}
                </span>
                <input
                  type="file"
                  accept=".sql,.gz,.dump,.backup"
                  onChange={(e) => setFile(e.target.files?.[0] || null)}
                  className="hidden"
                />
              </label>

              <div>
                <label className="text-[11px] text-slate-400">در صورت تکراری بودن نام کاربری</label>
                <select value={conflictMode} onChange={(e) => setConflictMode(e.target.value)} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs">
                  <option value="skip">رد کردن کاربران تکراری (Skip)</option>
                  <option value="overwrite">بروزرسانی با اطلاعات بکاپ (Overwrite)</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-slate-400">Secret پیش‌فرض RAS (در صورت خالی بودن)</label>
                <input value={defaultSecret} onChange={(e) => setDefaultSecret(e.target.value)} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono" />
              </div>
              <label className="flex items-center gap-2 text-xs text-slate-300 pt-5 cursor-pointer">
                <input type="checkbox" checked={importCDRs} onChange={(e) => setImportCDRs(e.target.checked)} />
                ایمپورت تاریخچه اتصال‌ها (connection_log)
              </label>
            </div>

            {restoreErr && (
              <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs flex items-center gap-2">
                <AlertTriangle className="w-4 h-4 shrink-0" /> {restoreErr}
              </div>
            )}

            <div className="flex flex-wrap gap-3">
              <button
                disabled={busy}
                onClick={() => runRestore(true)}
                className="px-5 py-2.5 rounded-xl bg-slate-800 hover:bg-slate-700 text-white font-semibold text-sm flex items-center gap-2 disabled:opacity-50"
              >
                <Sparkles className="w-4 h-4 text-amber-400" />
                {busy ? "در حال آنالیز..." : "۱. پیش‌نمایش و تست فایل (Dry-Run)"}
              </button>
              <button
                disabled={busy}
                onClick={() => runRestore(false)}
                className="px-6 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-sm flex items-center gap-2 disabled:opacity-50"
              >
                <CheckCircle2 className="w-4 h-4" />
                {busy ? "در حال Restore..." : "۲. اجرای Restore نهایی در دیتابیس"}
              </button>
            </div>
          </div>

          {report && (
            <div className="p-5 rounded-2xl bg-slate-900/90 border border-emerald-500/30 space-y-3">
              <div className="flex items-center justify-between">
                <h4 className="font-bold text-emerald-300 text-sm">
                  {report.dry_run ? "نتیجه پیش‌نمایش فایل بکاپ (بدون تغییر در دیتابیس)" : "Restore دیتابیس IBSng با موفقیت انجام شد!"}
                </h4>
                <span className="text-xs font-mono text-slate-400">{report.format_detected}</span>
              </div>
              <div className="grid grid-cols-2 md:grid-cols-4 gap-3 text-xs font-mono">
                <MetricBox label="کاربران (normal_users)" found={report.users_found} imported={report.users_imported} dry={report.dry_run} />
                <MetricBox label="گروه‌ها (groups)" found={report.groups_found} imported={report.groups_imported} dry={report.dry_run} />
                <MetricBox label="روترها (ras)" found={report.ras_found} imported={report.ras_imported} dry={report.dry_run} />
                <MetricBox label="ادمین‌ها (admins)" found={report.admins_found} imported={report.admins_imported} dry={report.dry_run} />
                <MetricBox label="IP Pools" found={report.ip_pools_found} imported={report.ip_pools_imported} dry={report.dry_run} />
                <MetricBox label="Add User Saves" found={report.saves_found} imported={report.saves_imported} dry={report.dry_run} />
                <MetricBox label="تکراری (Skipped)" found={report.users_skipped} imported={report.users_updated} dry={true} customLabel={`رد: ${report.users_skipped} / آپدیت: ${report.users_updated}`} />
                <MetricBox label="Connection Logs" found={report.cdrs_found} imported={report.cdrs_imported} dry={report.dry_run} />
              </div>
              {report.sample_groups && report.sample_groups.length > 0 && (
                <div className="text-xs text-slate-300">
                  نمونه گروه‌های شناسایی‌شده: <span className="font-mono text-cyan-300">{report.sample_groups.join("، ")}</span>
                </div>
              )}
              {report.sample_users && report.sample_users.length > 0 && (
                <div className="text-xs text-slate-300">
                  نمونه کاربران شناسایی‌شده: <span className="font-mono text-amber-300">{report.sample_users.join("، ")}</span>
                </div>
              )}
            </div>
          )}
        </div>
      )}

      {/* 2. RAS & VSA */}
      {subTab === "ras" && (
        <RASTab token={token} rasList={rasList} vendors={vendors} dictionaries={dictionaries} onRefresh={onRefresh} />
      )}

      {/* 3. IP POOL */}
      {subTab === "ippool" && (
        <div className="space-y-4">
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              await apiFetch("/api/v1/ip-pools", token, { method: "POST", body: JSON.stringify(poolForm) });
              setPoolForm({ name: "", start_ip: "10.100.1.10", end_ip: "10.100.1.250", ras_pool_name: "", description: "" });
              onRefresh();
            }}
            className="p-4 rounded-2xl bg-slate-900/80 border border-slate-800 grid grid-cols-1 md:grid-cols-5 gap-3"
          >
            <input required placeholder="نام Pool" value={poolForm.name} onChange={(e) => setPoolForm({ ...poolForm, name: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs" />
            <input required placeholder="Start IP" value={poolForm.start_ip} onChange={(e) => setPoolForm({ ...poolForm, start_ip: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono" />
            <input required placeholder="End IP" value={poolForm.end_ip} onChange={(e) => setPoolForm({ ...poolForm, end_ip: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono" />
            <input placeholder="Framed-Pool Name on RAS" value={poolForm.ras_pool_name} onChange={(e) => setPoolForm({ ...poolForm, ras_pool_name: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono" />
            <button type="submit" className="rounded-xl bg-cyan-500 text-slate-950 font-bold text-xs">افزودن IP Pool</button>
          </form>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            {ipPools.map((p) => (
              <div key={p.id} className="p-4 rounded-2xl bg-slate-900/75 border border-slate-800 flex justify-between items-start">
                <div>
                  <div className="font-bold text-white text-sm">{p.name}</div>
                  <div className="text-xs font-mono text-cyan-300 mt-1">{p.start_ip} — {p.end_ip}</div>
                  <div className="text-[11px] text-slate-400 mt-0.5">RAS Pool: {p.ras_pool_name || p.name}</div>
                </div>
                <button
                  onClick={async () => {
                    await apiFetch(`/api/v1/ip-pools/${p.id}`, token, { method: "DELETE" });
                    onRefresh();
                  }}
                  className="p-1.5 rounded bg-rose-500/10 text-rose-300"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* 4. CHARGE PLANS */}
      {subTab === "charge" && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {plans.map((p) => (
            <div key={p.id} className="p-4 rounded-2xl bg-slate-900/75 border border-slate-800 flex justify-between items-start">
              <div>
                <div className="font-bold text-white">{p.name}</div>
                <div className="text-xs text-slate-400 mt-1">{p.description}</div>
              </div>
              <span className="text-xs font-mono text-cyan-300">{p.validity_days}d</span>
            </div>
          ))}
          {plans.length === 0 && <div className="text-xs text-slate-500 p-6">تعرفه‌ها اکنون مستقیماً در بخش Group (۱/۳/۶/۱۲ ماهه و حجمی) مدیریت می‌شوند.</div>}
        </div>
      )}

      {/* 5. CLEAN REPORTS */}
      {subTab === "clean" && (
        <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 max-w-lg space-y-3">
          <h3 className="font-bold text-white text-sm">پاکسازی گزارش‌های قدیمی (Clean Reports)</h3>
          <p className="text-xs text-slate-400">حذف لاگ‌های Connection Log و Auth Log قدیمی‌تر از تعداد روز مشخص برای بهینه‌سازی فضای دیتابیس PostgreSQL.</p>
          <div className="flex gap-2">
            <input type="number" min={1} value={cleanDays} onChange={(e) => setCleanDays(e.target.value)} className="w-28 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
            <button
              onClick={async () => {
                if (!confirm(`لاگ‌های قدیمی‌تر از ${cleanDays} روز حذف شوند؟`)) return;
                const res = await apiFetch<{ removed: number }>("/api/v1/settings/clean-reports", token, {
                  method: "POST",
                  body: JSON.stringify({ older_than_days: parseInt(cleanDays, 10) || 90 }),
                });
                setCleanMsg(`${res.removed} رکورد قدیمی با موفقیت پاکسازی شد.`);
                onRefresh();
              }}
              className="px-4 py-2 rounded-xl bg-rose-500/20 hover:bg-rose-500/30 text-rose-200 border border-rose-500/30 text-sm font-semibold"
            >
              پاکسازی لاگ‌های قدیمی‌تر از {cleanDays} روز
            </button>
          </div>
          {cleanMsg && <div className="text-xs text-emerald-400">{cleanMsg}</div>}
        </div>
      )}
    </div>
  );
}

function MetricBox({ label, found, imported, dry, customLabel }: { label: string; found: number; imported: number; dry: boolean; customLabel?: string }) {
  return (
    <div className="p-3 rounded-xl bg-slate-950 border border-slate-800">
      <div className="text-[11px] text-slate-400 font-sans">{label}</div>
      <div className="text-sm font-bold text-white mt-1">
        {customLabel || (dry ? `یافت‌شده: ${found}` : `ایمپورت: ${imported} از ${found}`)}
      </div>
    </div>
  );
}
