"use client";

import React, { useEffect, useMemo, useState } from "react";
import {
  Check,
  Copy,
  Download,
  FileText,
  RefreshCw,
  Save,
  Sparkles,
  Wand2,
} from "lucide-react";
import { apiFetch, formatTrafficMode, UserGroup } from "@/lib/api";

export interface AccountPatternForm {
  count: number;
  username_mode: "sequential" | "random_digits" | "random_alpha" | "random_alnum" | "custom_mask";
  username_prefix: string;
  username_suffix: string;
  username_mask: string;
  username_length: number;
  start_number: number;
  password_mode: "random_digits" | "random_alnum" | "random_alpha" | "random_strong" | "fixed" | "same_as_username" | "custom_mask";
  password_prefix: string;
  password_mask: string;
  password_length: number;
  fixed_password: string;
  group_id: string;
  full_name: string;
  phone: string;
  comment: string;
}

export interface CreatedAccountItem {
  user_id: string;
  username: string;
  password_plain: string;
  xui_share_link?: string;
  xui_sub_url?: string;
}

const STORAGE_KEY = "ibs_account_creator_pattern_v1";

const DEFAULT_PATTERN: AccountPatternForm = {
  count: 1,
  username_mode: "sequential",
  username_prefix: "vpn",
  username_suffix: "",
  username_mask: "vip-###-aa",
  username_length: 4,
  start_number: 1001,
  password_mode: "random_digits",
  password_prefix: "",
  password_mask: "####-aa",
  password_length: 6,
  fixed_password: "",
  group_id: "",
  full_name: "",
  phone: "",
  comment: "",
};

const PRESETS: { label: string; patch: Partial<AccountPatternForm> }[] = [
  {
    label: "شمارشی + رمز ۶ رقمی (vpn1001 / 482915)",
    patch: { username_mode: "sequential", username_prefix: "vpn", username_suffix: "", username_length: 4, start_number: 1001, password_mode: "random_digits", password_prefix: "", password_length: 6 },
  },
  {
    label: "عددی تصادفی (u482913 / 938471)",
    patch: { username_mode: "random_digits", username_prefix: "u", username_suffix: "", username_length: 6, password_mode: "random_digits", password_prefix: "", password_length: 6 },
  },
  {
    label: "حروف+عدد امن (pro_a8k2m4 / x9p3q7n2)",
    patch: { username_mode: "random_alnum", username_prefix: "pro_", username_suffix: "", username_length: 6, password_mode: "random_alnum", password_prefix: "", password_length: 8 },
  },
  {
    label: "ماسک سفارشی (vip-###-aa / A####)",
    patch: { username_mode: "custom_mask", username_prefix: "", username_suffix: "", username_mask: "vip-###-aa", password_mode: "custom_mask", password_prefix: "", password_mask: "A####" },
  },
  {
    label: "یوزر و رمز یکسان",
    patch: { username_mode: "random_digits", username_prefix: "acc", username_suffix: "", username_length: 6, password_mode: "same_as_username", password_prefix: "" },
  },
];

function randFrom(chars: string, len: number): string {
  let out = "";
  for (let i = 0; i < len; i++) {
    out += chars[Math.floor(Math.random() * chars.length)];
  }
  return out;
}

function expandMaskLocal(mask: string): string {
  let out = "";
  for (const ch of mask) {
    if (ch === "#") out += randFrom("0123456789", 1);
    else if (ch === "a") out += randFrom("abcdefghjkmnpqrstuvwxyz", 1);
    else if (ch === "A") out += randFrom("ABCDEFGHJKLMNPQRSTUVWXYZ", 1);
    else if (ch === "*") out += randFrom("abcdefghjkmnpqrstuvwxyz23456789", 1);
    else out += ch;
  }
  return out;
}

export function generateOnePreview(p: AccountPatternForm, idx: number): { username: string; password: string } {
  let username = "";
  const len = Math.max(1, Math.min(32, p.username_length || 6));
  switch (p.username_mode) {
    case "sequential":
      username = p.username_prefix + String((p.start_number || 1001) + idx).padStart(len, "0") + p.username_suffix;
      break;
    case "random_digits":
      username = p.username_prefix + randFrom("0123456789", len) + p.username_suffix;
      break;
    case "random_alpha":
      username = p.username_prefix + randFrom("abcdefghjkmnpqrstuvwxyz", len) + p.username_suffix;
      break;
    case "random_alnum":
      username = p.username_prefix + randFrom("abcdefghjkmnpqrstuvwxyz23456789", len) + p.username_suffix;
      break;
    case "custom_mask":
      username = p.username_prefix + expandMaskLocal(p.username_mask || "user-####") + p.username_suffix;
      break;
  }

  let password = "";
  const plen = Math.max(1, Math.min(32, p.password_length || 6));
  switch (p.password_mode) {
    case "fixed":
      password = p.fixed_password || "123456";
      break;
    case "same_as_username":
      password = username;
      break;
    case "random_digits":
      password = p.password_prefix + randFrom("0123456789", plen);
      break;
    case "random_alpha":
      password = p.password_prefix + randFrom("abcdefghjkmnpqrstuvwxyz", plen);
      break;
    case "random_alnum":
      password = p.password_prefix + randFrom("abcdefghjkmnpqrstuvwxyz23456789", plen);
      break;
    case "random_strong":
      password = p.password_prefix + randFrom("abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789@#$!", plen);
      break;
    case "custom_mask":
      password = p.password_prefix + expandMaskLocal(p.password_mask || "######");
      break;
  }
  return { username, password };
}

interface Props {
  token: string;
  groups: UserGroup[];
  resellerDiscount?: number;
  onCreated: () => void;
}

export function AccountCreatorPanel({ token, groups, resellerDiscount = 0, onCreated }: Props) {
  const [form, setForm] = useState<AccountPatternForm>({
    ...DEFAULT_PATTERN,
    group_id: groups[0]?.id || "",
  });
  const [seed, setSeed] = useState(1);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [savedNotice, setSavedNotice] = useState(false);
  const [copiedAll, setCopiedAll] = useState(false);
  const [createdList, setCreatedList] = useState<CreatedAccountItem[]>([]);

  // Restore user's saved default pattern from localStorage
  useEffect(() => {
    try {
      const raw = localStorage.getItem(STORAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw) as Partial<AccountPatternForm>;
        setForm((prev) => ({ ...prev, ...parsed, group_id: parsed.group_id || prev.group_id || groups[0]?.id || "" }));
      } else if (groups.length > 0 && !form.group_id) {
        setForm((prev) => ({ ...prev, group_id: groups[0].id }));
      }
    } catch {
      // ignore
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [groups.length]);

  const previews = useMemo(() => {
    void seed;
    const n = Math.min(3, Math.max(1, form.count || 1));
    return Array.from({ length: n }, (_, i) => generateOnePreview(form, i));
  }, [form, seed]);

  const selectedGroup = groups.find((g) => g.id === form.group_id);
  const unitPrice = selectedGroup ? Math.round((selectedGroup.price || 0) * (1 - resellerDiscount / 100)) : 0;
  const totalCost = unitPrice * Math.max(1, form.count || 1);

  function saveDefaultPattern() {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(form));
    setSavedNotice(true);
    setTimeout(() => setSavedNotice(false), 2000);
  }

  async function handleGenerate(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      const res = await apiFetch<{ created: CreatedAccountItem[] }>("/api/v1/users/batch", token, {
        method: "POST",
        body: JSON.stringify(form),
      });
      setCreatedList(res.created || []);
      // Auto-advance start_number for sequential mode so next click continues smoothly!
      if (form.username_mode === "sequential") {
        setForm((prev) => ({ ...prev, start_number: (prev.start_number || 1001) + (prev.count || 1) }));
      }
      onCreated();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ساخت اکانت");
    } finally {
      setBusy(false);
    }
  }

  function copyFormatted() {
    const lines = createdList.map((c) => {
      let s = `👤 Username: ${c.username}\n🔑 Password: ${c.password_plain}`;
      if (c.xui_share_link) s += `\n🔗 3X-UI: ${c.xui_share_link}`;
      if (c.xui_sub_url) s += `\n🌐 Sub: ${c.xui_sub_url}`;
      return s;
    });
    navigator.clipboard.writeText(lines.join("\n----------------\n"));
    setCopiedAll(true);
    setTimeout(() => setCopiedAll(false), 2500);
  }

  function downloadFile(kind: "csv" | "txt") {
    const content =
      kind === "csv"
        ? ["username,password,xui_link,sub_url", ...createdList.map((c) => `${c.username},${c.password_plain},"${c.xui_share_link || ""}","${c.xui_sub_url || ""}"`)].join("\n")
        : createdList.map((c) => `${c.username} : ${c.password_plain}${c.xui_share_link ? ` | ${c.xui_share_link}` : ""}`).join("\n");
    const blob = new Blob([content], { type: "text/plain;charset=utf-8" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `ibs-accounts-${createdList.length}.${kind}`;
    a.click();
  }

  return (
    <div className="space-y-4">
      {/* One-Click Presets */}
      <div className="p-4 rounded-2xl bg-slate-900/70 border border-slate-800 space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-xs font-bold text-cyan-300 flex items-center gap-1.5">
            <Wand2 className="w-4 h-4" />
            الگوهای آماده IBSng Account Creator (کلیک برای اعمال):
          </span>
          <button
            type="button"
            onClick={saveDefaultPattern}
            className="px-3 py-1 rounded-lg bg-slate-800 hover:bg-emerald-500/20 text-emerald-300 text-xs flex items-center gap-1"
          >
            {savedNotice ? <Check className="w-3.5 h-3.5" /> : <Save className="w-3.5 h-3.5" />}
            {savedNotice ? "الگو ذخیره شد ✓" : "ذخیره به عنوان الگوی پیش‌فرض من"}
          </button>
        </div>
        <div className="flex flex-wrap gap-2">
          {PRESETS.map((pr) => (
            <button
              key={pr.label}
              type="button"
              onClick={() => setForm((f) => ({ ...f, ...pr.patch }))}
              className="px-3 py-1.5 rounded-lg bg-slate-950 hover:bg-cyan-500/15 border border-slate-800 hover:border-cyan-500/40 text-xs text-slate-200 transition"
            >
              {pr.label}
            </button>
          ))}
        </div>
      </div>

      {err && <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-sm">{err}</div>}

      <form onSubmit={handleGenerate} className="p-5 rounded-2xl bg-slate-900/85 border border-cyan-500/30 space-y-5">
        {/* Top Row: Group + Single/Batch Count */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div className="md:col-span-2">
            <label className="text-xs text-slate-400 block mb-1">گروه اشتراک (۱/۳/۶/۱۲ ماهه • ترافیک ماهانه / نامحدود • اتصال 3X-UI)</label>
            <select
              required
              value={form.group_id}
              onChange={(e) => setForm({ ...form, group_id: e.target.value })}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm"
            >
              <option value="">انتخاب گروه...</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name} — {g.duration_value} {g.duration_unit} • {formatTrafficMode(g.traffic_mode)}
                  {g.xui_panel_id ? " [3X-UI ✓]" : ""}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="text-xs text-slate-400 block mb-1">تعداد ساخت (تک = 1 یا تعداد دلخواه تا 500)</label>
            <div className="flex items-center gap-1.5">
              <input
                required
                type="number"
                min={1}
                max={500}
                value={form.count}
                onChange={(e) => setForm({ ...form, count: Math.max(1, parseInt(e.target.value, 10) || 1) })}
                className="w-24 rounded-xl bg-slate-950 border border-cyan-500/40 px-3 py-2.5 text-sm font-mono font-bold text-cyan-300"
              />
              {[1, 5, 10, 20, 50].map((n) => (
                <button
                  key={n}
                  type="button"
                  onClick={() => setForm({ ...form, count: n })}
                  className={`px-2.5 py-2 rounded-lg text-xs font-mono ${
                    form.count === n ? "bg-cyan-500 text-slate-950 font-bold" : "bg-slate-950 border border-slate-800 text-slate-300"
                  }`}
                >
                  {n === 1 ? "تک" : n}
                </button>
              ))}
            </div>
          </div>
        </div>

        {/* Two Pattern Columns: Username Pattern | Password Pattern */}
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {/* Username Pattern */}
          <div className="p-4 rounded-2xl bg-slate-950/70 border border-slate-800 space-y-3">
            <h4 className="text-xs font-bold text-cyan-300">۱. الگوی نام کاربری (Username Pattern)</h4>
            <div className="grid grid-cols-2 gap-2.5">
              <div className="col-span-2">
                <label className="text-[11px] text-slate-400">نوع ساخت نام کاربری</label>
                <select
                  value={form.username_mode}
                  onChange={(e) => setForm({ ...form, username_mode: e.target.value as AccountPatternForm["username_mode"] })}
                  className="w-full mt-1 rounded-xl bg-slate-900 border border-slate-800 px-3 py-2 text-xs"
                >
                  <option value="sequential">شمارشی ترتیبی (مثلاً vpn1001, vpn1002)</option>
                  <option value="random_digits">عددی تصادفی (مثلاً vpn482913)</option>
                  <option value="random_alpha">حروف کوچک تصادفی (مثلاً vpnkmqxrp)</option>
                  <option value="random_alnum">ترکیب حروف و عدد (مثلاً vpna7k3m9)</option>
                  <option value="custom_mask">ماسک سفارشی (# عدد، a کوچک، A بزرگ، * ترکیبی)</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-slate-400">پیشوند (Prefix)</label>
                <input
                  value={form.username_prefix}
                  onChange={(e) => setForm({ ...form, username_prefix: e.target.value })}
                  placeholder="مثلاً vpn-"
                  className="w-full mt-1 rounded-xl bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
                />
              </div>
              <div>
                <label className="text-[11px] text-slate-400">پسوند (Suffix)</label>
                <input
                  value={form.username_suffix}
                  onChange={(e) => setForm({ ...form, username_suffix: e.target.value })}
                  placeholder="اختیاری مثلاً -ir"
                  className="w-full mt-1 rounded-xl bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
                />
              </div>
              {form.username_mode === "custom_mask" ? (
                <div className="col-span-2">
                  <label className="text-[11px] text-amber-300">ماسک نام کاربری (# = عدد، a = حروف کوچک، A = بزرگ، * = ترکیبی)</label>
                  <input
                    value={form.username_mask}
                    onChange={(e) => setForm({ ...form, username_mask: e.target.value })}
                    placeholder="vip-###-aa"
                    className="w-full mt-1 rounded-xl bg-slate-900 border border-amber-500/40 px-3 py-2 text-xs font-mono dir-ltr text-left"
                  />
                </div>
              ) : (
                <>
                  <div>
                    <label className="text-[11px] text-slate-400">
                      {form.username_mode === "sequential" ? "تعداد رقم (Zero-Pad)" : "طول کاراکتر تصادفی"}
                    </label>
                    <input
                      type="number"
                      min={1}
                      max={20}
                      value={form.username_length}
                      onChange={(e) => setForm({ ...form, username_length: parseInt(e.target.value, 10) || 4 })}
                      className="w-full mt-1 rounded-xl bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono"
                    />
                  </div>
                  {form.username_mode === "sequential" && (
                    <div>
                      <label className="text-[11px] text-slate-400">شروع شماره از (Start)</label>
                      <input
                        type="number"
                        min={1}
                        value={form.start_number}
                        onChange={(e) => setForm({ ...form, start_number: parseInt(e.target.value, 10) || 1 })}
                        className="w-full mt-1 rounded-xl bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono"
                      />
                    </div>
                  )}
                </>
              )}
            </div>
          </div>

          {/* Password Pattern */}
          <div className="p-4 rounded-2xl bg-slate-950/70 border border-slate-800 space-y-3">
            <h4 className="text-xs font-bold text-amber-300">۲. الگوی رمز عبور (Password Pattern)</h4>
            <div className="grid grid-cols-2 gap-2.5">
              <div className="col-span-2">
                <label className="text-[11px] text-slate-400">نوع ساخت رمز عبور</label>
                <select
                  value={form.password_mode}
                  onChange={(e) => setForm({ ...form, password_mode: e.target.value as AccountPatternForm["password_mode"] })}
                  className="w-full mt-1 rounded-xl bg-slate-900 border border-slate-800 px-3 py-2 text-xs"
                >
                  <option value="random_digits">فقط عدد تصادفی (محبوب IBSng، مثلاً 6 رقمی)</option>
                  <option value="random_alnum">حروف و عدد تصادفی</option>
                  <option value="random_alpha">فقط حروف کوچک تصادفی</option>
                  <option value="random_strong">رمز قوی (حروف بزرگ/کوچک + عدد + نماد)</option>
                  <option value="fixed">رمز ثابت دلخواه برای همه</option>
                  <option value="same_as_username">دقیقاً برابر نام کاربری</option>
                  <option value="custom_mask">ماسک سفارشی (# عدد، a کوچک، A بزرگ، * ترکیبی)</option>
                </select>
              </div>

              {form.password_mode === "fixed" ? (
                <div className="col-span-2">
                  <label className="text-[11px] text-amber-300">رمز ثابت</label>
                  <input
                    required
                    value={form.fixed_password}
                    onChange={(e) => setForm({ ...form, fixed_password: e.target.value })}
                    placeholder="مثلاً 123456"
                    className="w-full mt-1 rounded-xl bg-slate-900 border border-amber-500/40 px-3 py-2 text-xs font-mono dir-ltr text-left"
                  />
                </div>
              ) : form.password_mode === "custom_mask" ? (
                <div className="col-span-2">
                  <label className="text-[11px] text-amber-300">ماسک رمز عبور (مثلاً A#### یا ####-aa)</label>
                  <input
                    value={form.password_mask}
                    onChange={(e) => setForm({ ...form, password_mask: e.target.value })}
                    className="w-full mt-1 rounded-xl bg-slate-900 border border-amber-500/40 px-3 py-2 text-xs font-mono dir-ltr text-left"
                  />
                </div>
              ) : form.password_mode !== "same_as_username" ? (
                <>
                  <div>
                    <label className="text-[11px] text-slate-400">پیشوند رمز (اختیاری)</label>
                    <input
                      value={form.password_prefix}
                      onChange={(e) => setForm({ ...form, password_prefix: e.target.value })}
                      placeholder="اختیاری"
                      className="w-full mt-1 rounded-xl bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-slate-400">طول رمز عبور</label>
                    <input
                      type="number"
                      min={4}
                      max={32}
                      value={form.password_length}
                      onChange={(e) => setForm({ ...form, password_length: parseInt(e.target.value, 10) || 6 })}
                      className="w-full mt-1 rounded-xl bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono"
                    />
                  </div>
                </>
              ) : (
                <div className="col-span-2 text-xs text-slate-400 pt-2">
                  رمز عبور هر کاربر دقیقاً برابر نام کاربری خودش قرار می‌گیرد.
                </div>
              )}
            </div>
          </div>
        </div>

        {/* Optional Customer Details (when Count = 1) + Comment */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          {form.count === 1 && (
            <>
              <input
                placeholder="نام مشترک (اختیاری)"
                value={form.full_name}
                onChange={(e) => setForm({ ...form, full_name: e.target.value })}
                className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
              />
              <input
                placeholder="شماره موبایل (اختیاری)"
                value={form.phone}
                onChange={(e) => setForm({ ...form, phone: e.target.value })}
                className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
              />
            </>
          )}
          <input
            placeholder="توضیحات / کامنت دسته (ذخیره در Add User Saves)"
            value={form.comment}
            onChange={(e) => setForm({ ...form, comment: e.target.value })}
            className={`${form.count === 1 ? "" : "md:col-span-3"} rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs`}
          />
        </div>

        {/* Live Preview Box + Submit */}
        <div className="p-4 rounded-2xl bg-slate-950 border border-slate-800 flex flex-wrap items-center justify-between gap-4">
          <div className="space-y-1.5">
            <div className="flex items-center gap-2 text-xs font-bold text-emerald-400">
              <Sparkles className="w-4 h-4" />
              پیش‌نمایش زنده خروجی الگو:
              <button
                type="button"
                onClick={() => setSeed((s) => s + 1)}
                className="text-slate-400 hover:text-white inline-flex items-center gap-1 font-normal"
              >
                <RefreshCw className="w-3 h-3" /> تست مجدد
              </button>
            </div>
            <div className="flex flex-wrap gap-2 font-mono text-xs">
              {previews.map((p, idx) => (
                <span key={idx} className="px-2.5 py-1 rounded-lg bg-slate-900 border border-slate-800">
                  <span className="text-cyan-300">{p.username}</span>
                  <span className="text-slate-500 mx-1">/</span>
                  <span className="text-amber-300">{p.password}</span>
                </span>
              ))}
            </div>
          </div>

          <div className="flex items-center gap-3">
            {totalCost > 0 && (
              <div className="text-left font-mono">
                <div className="text-[10px] text-slate-400 font-sans">جمع مبلغ ({form.count} عدد)</div>
                <div className="text-sm font-bold text-emerald-300">{totalCost.toLocaleString()} تومان</div>
              </div>
            )}
            <button
              disabled={busy}
              type="submit"
              className="px-6 py-3 rounded-xl bg-gradient-to-l from-cyan-500 to-emerald-500 hover:opacity-95 text-slate-950 font-extrabold text-sm shadow-lg shadow-cyan-500/20 disabled:opacity-50"
            >
              {busy ? "در حال ساخت..." : form.count === 1 ? "ساخت ۱ اکانت با این الگو" : `ساخت ${form.count} اکانت با این الگو`}
            </button>
          </div>
        </div>
      </form>

      {/* Instant Results Output Table */}
      {createdList.length > 0 && (
        <div className="p-5 rounded-2xl bg-emerald-950/20 border border-emerald-500/30 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h4 className="font-bold text-emerald-300 text-sm">
              ✓ {createdList.length} اکانت با موفقیت ساخته و در Add User Saves ذخیره شد:
            </h4>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={copyFormatted}
                className="px-3 py-1.5 rounded-lg bg-cyan-500 text-slate-950 font-bold text-xs flex items-center gap-1"
              >
                {copiedAll ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
                {copiedAll ? "کپی شد!" : "کپی همه (آماده ارسال)"}
              </button>
              <button
                type="button"
                onClick={() => downloadFile("txt")}
                className="px-3 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-200 text-xs flex items-center gap-1"
              >
                <FileText className="w-3.5 h-3.5" /> دانلود TXT
              </button>
              <button
                type="button"
                onClick={() => downloadFile("csv")}
                className="px-3 py-1.5 rounded-lg bg-emerald-500/20 hover:bg-emerald-500/30 text-emerald-200 text-xs flex items-center gap-1"
              >
                <Download className="w-3.5 h-3.5" /> دانلود CSV
              </button>
            </div>
          </div>

          <div className="rounded-xl bg-slate-950 border border-slate-800 max-h-72 overflow-y-auto">
            <table className="w-full text-xs text-right font-mono">
              <thead className="text-slate-400 border-b border-slate-800 font-sans">
                <tr>
                  <th className="px-3 py-2">#</th>
                  <th className="px-3 py-2">نام کاربری</th>
                  <th className="px-3 py-2">رمز عبور</th>
                  <th className="px-3 py-2">لینک 3X-UI</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60">
                {createdList.map((c, idx) => (
                  <tr key={c.user_id || idx}>
                    <td className="px-3 py-2 text-slate-500">{idx + 1}</td>
                    <td className="px-3 py-2 text-cyan-300 font-bold">{c.username}</td>
                    <td className="px-3 py-2 text-amber-300 font-bold">{c.password_plain}</td>
                    <td className="px-3 py-2 text-emerald-300 max-w-xs truncate dir-ltr text-left">
                      {c.xui_share_link || "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}
