"use client";

import React, { useState } from "react";
import {
  Plus,
  Search,
  Trash2,
  Edit3,
  Zap,
  UserX,
  Lock,
  Unlock,
  RotateCcw,
  Download,
  UserCheck,
  FileSpreadsheet,
  Copy,
  Link2,
  Server,
  Wand2,
} from "lucide-react";
import {
  ActiveSession,
  AddUserSave,
  apiFetch,
  AuthLog,
  ConnectionLog,
  CreditLog,
  formatBytes,
  formatDuration,
  formatTrafficMode,
  User,
  UserGroup,
  XUIInbound,
  XUIPanel,
} from "@/lib/api";
import { AccountCreatorPanel, AccountPatternForm, generateOnePreview } from "@/components/AccountCreatorPanel";
import { UserImportPanel } from "@/components/UserImportPanel";

export type UserSubTab = "info" | "search" | "add" | "saves";

interface Props {
  token: string;
  subTab: UserSubTab;
  onSubTab: (t: UserSubTab) => void;
  users: User[];
  groups: UserGroup[];
  saves: AddUserSave[];
  xuiPanels?: XUIPanel[];
  resellerDiscount?: number;
  onRefresh: () => void;
}

export function UsersSection({
  token,
  subTab,
  onSubTab,
  users,
  groups,
  saves,
  xuiPanels = [],
  resellerDiscount = 0,
  onRefresh,
}: Props) {
  const [search, setSearch] = useState("");
  const [filterGroup, setFilterGroup] = useState("");
  const [filterStatus, setFilterStatus] = useState("");
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");

  // User Information lookup state
  const [lookupInput, setLookupInput] = useState("");
  const [userInfo, setUserInfo] = useState<{
    user: User;
    group: UserGroup | null;
    active_sessions: ActiveSession[];
    connection_logs: ConnectionLog[];
    credit_logs: CreditLog[];
    auth_logs: AuthLog[];
  } | null>(null);

  // Add User (Account Creator Pattern vs Manual Single vs TXT/CSV Import)
  const [addMode, setAddMode] = useState<"creator" | "manual" | "import">("creator");
  const [singleForm, setSingleForm] = useState({
    username: "",
    password_plain: "",
    full_name: "",
    phone: "",
    group_id: groups[0]?.id || "",
    traffic_mode: "inherit",
    monthly_gb: "0",
    total_gb: "0",
    rel_exp_months: "0",
    simultaneous_use: "",
    static_ip: "",
    mac_binding: "",
    comment: "",
  });
  const [selectedSave, setSelectedSave] = useState<AddUserSave | null>(null);
  const [provPanelID, setProvPanelID] = useState("");
  const [provInbounds, setProvInbounds] = useState<XUIInbound[]>([]);
  const [provInboundID, setProvInboundID] = useState("");
  const [copiedText, setCopiedText] = useState("");

  // User Edit & Bulk Delete state
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [editingUser, setEditingUser] = useState(false);
  const [editForm, setEditForm] = useState({
    password_plain: "",
    full_name: "",
    phone: "",
    group_id: "",
    status: "active",
    traffic_mode: "inherit",
    monthly_gb: "0",
    total_gb: "0",
    simultaneous_use: "",
    static_ip: "",
    mac_binding: "",
    comment: "",
  });

  function populateEditForm(u: User) {
    setEditForm({
      password_plain: u.password_plain || "",
      full_name: u.full_name || "",
      phone: u.phone || "",
      group_id: u.group_id || "",
      status: u.status || "active",
      traffic_mode: u.traffic_mode || "inherit",
      monthly_gb: String(Math.round(((u.monthly_traffic_limit_bytes || 0) / 1024 ** 3) * 100) / 100),
      total_gb: String(Math.round(((u.traffic_limit_bytes || 0) / 1024 ** 3) * 100) / 100),
      simultaneous_use: u.simultaneous_use ? String(u.simultaneous_use) : "",
      static_ip: u.static_ip || "",
      mac_binding: u.mac_binding || "",
      comment: u.comment || "",
    });
    setEditingUser(true);
  }

  async function handleSaveEditUser(e: React.FormEvent) {
    e.preventDefault();
    if (!userInfo) return;
    setErr("");
    setMsg("");
    try {
      const sim = parseInt(editForm.simultaneous_use, 10) || 0;
      await apiFetch(`/api/v1/users/${userInfo.user.id}`, token, {
        method: "PUT",
        body: JSON.stringify({
          password_plain: editForm.password_plain,
          full_name: editForm.full_name,
          phone: editForm.phone,
          group_id: editForm.group_id || null,
          status: editForm.status,
          traffic_mode: editForm.traffic_mode,
          monthly_traffic_limit_bytes: Math.round((parseFloat(editForm.monthly_gb) || 0) * 1024 ** 3),
          traffic_limit_bytes: Math.round((parseFloat(editForm.total_gb) || 0) * 1024 ** 3),
          simultaneous_use: sim > 0 ? sim : null,
          static_ip: editForm.static_ip,
          mac_binding: editForm.mac_binding,
          comment: editForm.comment,
        }),
      });
      setEditingUser(false);
      setMsg(`تغییرات کاربر «${userInfo.user.username}» با موفقیت ذخیره شد.`);
      await inspectUser(userInfo.user.username);
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ویرایش کاربر");
    }
  }

  async function handleDeleteOneUser(id: string, username: string) {
    if (!confirm(`آیا از حذف کامل کاربر «${username}» مطمئن هستید؟\n(نشست آنلاین قطع و در صورت اتصال به 3X-UI از پنل نیز حذف می‌شود)`)) return;
    setErr("");
    setMsg("");
    try {
      await apiFetch(`/api/v1/users/${id}`, token, { method: "DELETE" });
      setMsg(`کاربر «${username}» با موفقیت حذف شد.`);
      setSelectedIds((prev) => prev.filter((x) => x !== id));
      if (userInfo?.user.id === id) {
        setUserInfo(null);
        setEditingUser(false);
      }
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در حذف کاربر");
    }
  }

  async function handleBulkDelete() {
    if (selectedIds.length === 0) return;
    if (!confirm(`آیا از حذف کامل ${selectedIds.length} کاربر انتخاب‌شده مطمئن هستید؟`)) return;
    setErr("");
    setMsg("");
    try {
      const res = await apiFetch<{ deleted: number }>("/api/v1/users/bulk-delete", token, {
        method: "POST",
        body: JSON.stringify({ ids: selectedIds }),
      });
      setMsg(`${res.deleted} کاربر با موفقیت حذف شدند.`);
      setSelectedIds([]);
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در حذف دسته‌جمعی کاربران");
    }
  }

  async function loadPanelInbounds(panelID: string) {
    setProvPanelID(panelID);
    setProvInboundID("");
    setProvInbounds([]);
    if (!panelID) return;
    try {
      const list = await apiFetch<XUIInbound[]>(`/api/v1/xui-panels/${panelID}/inbounds`, token);
      setProvInbounds(list || []);
      if (list && list.length > 0) setProvInboundID(String(list[0].id));
    } catch {
      setProvInbounds([]);
    }
  }

  function copyLink(text: string, label: string) {
    navigator.clipboard.writeText(text);
    setCopiedText(label);
    setTimeout(() => setCopiedText(""), 2000);
  }

  const groupMap = new Map(groups.map((g) => [g.id, g]));

  async function inspectUser(username: string, openEdit = false) {
    if (!username.trim()) return;
    setErr("");
    try {
      const data = await apiFetch<NonNullable<typeof userInfo>>(
        `/api/v1/users/lookup/${encodeURIComponent(username.trim())}`,
        token
      );
      setUserInfo(data);
      setLookupInput(data.user.username);
      if (openEdit) {
        populateEditForm(data.user);
      } else {
        setEditingUser(false);
      }
      onSubTab("info");
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "کاربر یافت نشد");
    }
  }

  async function handleCreateSingle(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      const relM = parseInt(singleForm.rel_exp_months, 10) || 0;
      const sim = parseInt(singleForm.simultaneous_use, 10) || 0;
      await apiFetch("/api/v1/users", token, {
        method: "POST",
        body: JSON.stringify({
          username: singleForm.username,
          password_plain: singleForm.password_plain,
          full_name: singleForm.full_name,
          phone: singleForm.phone,
          group_id: singleForm.group_id || null,
          traffic_mode: singleForm.traffic_mode,
          monthly_traffic_limit_bytes: Math.round((parseFloat(singleForm.monthly_gb) || 0) * 1024 ** 3),
          traffic_limit_bytes: Math.round((parseFloat(singleForm.total_gb) || 0) * 1024 ** 3),
          rel_exp_value: relM > 0 ? relM : null,
          rel_exp_unit: relM > 0 ? "months" : "",
          simultaneous_use: sim > 0 ? sim : null,
          static_ip: singleForm.static_ip,
          mac_binding: singleForm.mac_binding,
          comment: singleForm.comment,
          status: "active",
        }),
      });
      setMsg(`کاربر ${singleForm.username} با موفقیت در دیتابیس ثبت شد.`);
      setSingleForm({ ...singleForm, username: "", password_plain: "", full_name: "", phone: "" });
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ساخت کاربر");
    }
  }

  function fillManualFromSavedPattern() {
    let pat: AccountPatternForm = {
      count: 1,
      username_mode: "random_digits",
      username_prefix: "vpn",
      username_suffix: "",
      username_mask: "vip-###-aa",
      username_length: 6,
      start_number: 1001,
      password_mode: "random_digits",
      password_prefix: "",
      password_mask: "######",
      password_length: 6,
      fixed_password: "",
      group_id: singleForm.group_id,
      full_name: "",
      phone: "",
      comment: "",
    };
    try {
      const raw = localStorage.getItem("ibs_account_creator_pattern_v1");
      if (raw) pat = { ...pat, ...JSON.parse(raw) };
    } catch {
      // ignore
    }
    const one = generateOnePreview(pat, Math.floor(Math.random() * 900));
    setSingleForm((f) => ({ ...f, username: one.username, password_plain: one.password }));
  }

  async function openSaveBatch(id: string) {
    const sv = await apiFetch<AddUserSave>(`/api/v1/user-saves/${id}`, token);
    setSelectedSave(sv);
  }

  function downloadCSV(sv: AddUserSave) {
    const rows = ["username,password", ...(sv.details || []).map((d) => `${d.username},${d.password_plain}`)];
    const blob = new Blob([rows.join("\n")], { type: "text/csv;charset=utf-8" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `ibs-users-${sv.group_name || "batch"}-${sv.user_count}.csv`;
    a.click();
  }

  const filtered = users.filter((u) => {
    if (filterGroup && u.group_id !== filterGroup) return false;
    if (filterStatus && u.status !== filterStatus) return false;
    if (!search.trim()) return true;
    const q = search.toLowerCase();
    return (
      u.username.toLowerCase().includes(q) ||
      u.full_name.toLowerCase().includes(q) ||
      u.phone.includes(q) ||
      u.comment.toLowerCase().includes(q)
    );
  });

  return (
    <div className="space-y-4">
      {/* Sub-navigation matching IBSng User menu */}
      <div className="flex flex-wrap gap-2 border-b border-slate-800 pb-3">
        {(
          [
            ["info", "User Information (پروفایل کاربر)", <UserCheck key="i" className="w-4 h-4" />],
            ["search", `Search User (${users.length})`, <Search key="s" className="w-4 h-4" />],
            ["add", "Add New User (تکی / دسته‌ای)", <Plus key="a" className="w-4 h-4" />],
            ["saves", `Add User Saves (${saves.length})`, <FileSpreadsheet key="sv" className="w-4 h-4" />],
          ] as [UserSubTab, string, React.ReactNode][]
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

      {msg && <div className="p-3 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-sm">{msg}</div>}
      {err && <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-sm">{err}</div>}

      {/* 1. USER INFORMATION (Exact IBSng profile view) */}
      {subTab === "info" && (
        <div className="space-y-4">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              inspectUser(lookupInput);
            }}
            className="flex gap-2 max-w-lg"
          >
            <input
              value={lookupInput}
              onChange={(e) => setLookupInput(e.target.value)}
              placeholder="نام کاربری (Username) را وارد کنید..."
              className="flex-1 rounded-xl bg-slate-900 border border-slate-800 px-4 py-2.5 text-sm font-mono focus:outline-none focus:border-cyan-500"
            />
            <button type="submit" className="px-5 py-2.5 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm">
              نمایش اطلاعات
            </button>
          </form>

          {userInfo ? (
            <div className="space-y-4">
              <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-800 pb-4">
                  <div>
                    <div className="flex items-center gap-2">
                      <h3 className="text-xl font-extrabold font-mono text-white">{userInfo.user.username}</h3>
                      <StatusBadge status={userInfo.user.status} />
                      {userInfo.group && (
                        <span className="px-2.5 py-0.5 rounded-full bg-violet-500/15 text-violet-300 border border-violet-500/30 text-xs font-mono">
                          Group: {userInfo.group.name}
                        </span>
                      )}
                    </div>
                    <div className="text-xs text-slate-400 mt-1">
                      رمز عبور: <code className="text-amber-300 bg-slate-950 px-2 py-0.5 rounded">{userInfo.user.password_plain}</code>
                      {" • "}نام: {userInfo.user.full_name || "—"} • موبایل: {userInfo.user.phone || "—"}
                    </div>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <button
                      onClick={() => (editingUser ? setEditingUser(false) : populateEditForm(userInfo.user))}
                      className="px-3 py-2 rounded-xl bg-violet-500/15 hover:bg-violet-500/25 text-violet-300 text-xs font-semibold flex items-center gap-1"
                    >
                      <Edit3 className="w-3.5 h-3.5" /> {editingUser ? "بستن ویرایش" : "ویرایش کاربر"}
                    </button>
                    <button
                      onClick={async () => {
                        const months = prompt("تمدید چند ماه؟ (مثلاً 1 یا 3 یا 6 یا 12):", "1");
                        if (!months) return;
                        await apiFetch(`/api/v1/users/${userInfo.user.id}/recharge`, token, {
                          method: "POST",
                          body: JSON.stringify({ add_months: parseInt(months, 10) || 1, reset_monthly_usage: true, comment: `تمدید ${months} ماهه` }),
                        });
                        inspectUser(userInfo.user.username);
                        onRefresh();
                      }}
                      className="px-3 py-2 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-300 text-xs font-semibold flex items-center gap-1"
                    >
                      <Zap className="w-3.5 h-3.5" /> تمدید ماهانه (1/3/6/12m)
                    </button>
                    <button
                      onClick={async () => {
                        await apiFetch(`/api/v1/users/${userInfo.user.id}/reset-monthly`, token, { method: "POST" });
                        inspectUser(userInfo.user.username);
                        onRefresh();
                      }}
                      className="px-3 py-2 rounded-xl bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-300 text-xs font-semibold flex items-center gap-1"
                    >
                      <RotateCcw className="w-3.5 h-3.5" /> ریست حجم ماهانه
                    </button>
                    <button
                      onClick={async () => {
                        const isLocked = userInfo.user.status === "locked";
                        const reason = isLocked ? "" : prompt("دلیل قفل کاربر (Lock Reason):", "بدهی / مسدودی ادمین") || "Locked";
                        await apiFetch(`/api/v1/users/${userInfo.user.id}/lock`, token, {
                          method: "POST",
                          body: JSON.stringify({ lock: !isLocked, reason }),
                        });
                        inspectUser(userInfo.user.username);
                        onRefresh();
                      }}
                      className="px-3 py-2 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 text-amber-300 text-xs font-semibold flex items-center gap-1"
                    >
                      {userInfo.user.status === "locked" ? <Unlock className="w-3.5 h-3.5" /> : <Lock className="w-3.5 h-3.5" />}
                      {userInfo.user.status === "locked" ? "باز کردن قفل" : "قفل کاربر (Lock)"}
                    </button>
                    <button
                      onClick={async () => {
                        await apiFetch(`/api/v1/users/${userInfo.user.id}/kick`, token, { method: "POST" });
                        inspectUser(userInfo.user.username);
                      }}
                      className="px-3 py-2 rounded-xl bg-orange-500/15 hover:bg-orange-500/25 text-orange-300 text-xs font-semibold flex items-center gap-1"
                    >
                      <UserX className="w-3.5 h-3.5" /> قطع نشست
                    </button>
                    <button
                      onClick={() => handleDeleteOneUser(userInfo.user.id, userInfo.user.username)}
                      className="px-3 py-2 rounded-xl bg-rose-500/20 hover:bg-rose-500/35 text-rose-200 border border-rose-500/40 text-xs font-bold flex items-center gap-1"
                    >
                      <Trash2 className="w-3.5 h-3.5" /> حذف کاربر
                    </button>
                  </div>
                </div>

                {editingUser && (
                  <form onSubmit={handleSaveEditUser} className="p-4 rounded-xl bg-slate-950/90 border border-violet-500/40 grid grid-cols-1 md:grid-cols-4 gap-3">
                    <div className="md:col-span-4 text-xs font-bold text-violet-300">
                      ✏️ ویرایش مشخصات و سرویس کاربر «{userInfo.user.username}»
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">رمز عبور</label>
                      <input value={editForm.password_plain} onChange={(e) => setEditForm({ ...editForm, password_plain: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono" />
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">گروه (1/3/6/12 ماهه)</label>
                      <select value={editForm.group_id} onChange={(e) => setEditForm({ ...editForm, group_id: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs">
                        <option value="">بدون گروه</option>
                        {groups.map((g) => (
                          <option key={g.id} value={g.id}>{g.name}</option>
                        ))}
                      </select>
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">وضعیت اکانت</label>
                      <select value={editForm.status} onChange={(e) => setEditForm({ ...editForm, status: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs">
                        <option value="active">فعال (Active)</option>
                        <option value="disabled">غیرفعال (Disabled)</option>
                        <option value="locked">قفل‌شده (Locked)</option>
                        <option value="expired">منقضی (Expired)</option>
                      </select>
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">حالت ترافیک</label>
                      <select value={editForm.traffic_mode} onChange={(e) => setEditForm({ ...editForm, traffic_mode: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs">
                        <option value="inherit">ارث‌بری از گروه</option>
                        <option value="unlimited">نامحدود</option>
                        <option value="monthly">ترافیک ماهانه</option>
                        <option value="total">ترافیک کل</option>
                      </select>
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">سقف ماهانه GB (0=گروه)</label>
                      <input type="number" step="0.5" value={editForm.monthly_gb} onChange={(e) => setEditForm({ ...editForm, monthly_gb: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono" />
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">سقف کل GB (0=گروه)</label>
                      <input type="number" step="0.5" value={editForm.total_gb} onChange={(e) => setEditForm({ ...editForm, total_gb: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono" />
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">کاربر همزمان (خالی=گروه)</label>
                      <input type="number" min={0} value={editForm.simultaneous_use} onChange={(e) => setEditForm({ ...editForm, simultaneous_use: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono" />
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">Static IP</label>
                      <input value={editForm.static_ip} onChange={(e) => setEditForm({ ...editForm, static_ip: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left" />
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">نام و نام خانوادگی</label>
                      <input value={editForm.full_name} onChange={(e) => setEditForm({ ...editForm, full_name: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs" />
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">موبایل</label>
                      <input value={editForm.phone} onChange={(e) => setEditForm({ ...editForm, phone: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono" />
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">قفل MAC / Caller-ID</label>
                      <input value={editForm.mac_binding} onChange={(e) => setEditForm({ ...editForm, mac_binding: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs font-mono" />
                    </div>
                    <div>
                      <label className="text-[11px] text-slate-400">توضیحات</label>
                      <input value={editForm.comment} onChange={(e) => setEditForm({ ...editForm, comment: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-xs" />
                    </div>
                    <div className="md:col-span-4 flex justify-end gap-2 pt-1">
                      <button type="button" onClick={() => setEditingUser(false)} className="px-4 py-1.5 rounded-lg bg-slate-800 text-xs">انصراف</button>
                      <button type="submit" className="px-5 py-1.5 rounded-lg bg-violet-500 hover:bg-violet-400 text-white font-bold text-xs">ذخیره تغییرات کاربر</button>
                    </div>
                  </form>
                )}

                <div className="grid grid-cols-2 md:grid-cols-4 gap-3 text-xs">
                  <InfoBox label="حالت ترافیک" value={formatTrafficMode(userInfo.user.traffic_mode === "inherit" && userInfo.group ? userInfo.group.traffic_mode : userInfo.user.traffic_mode)} />
                  <InfoBox
                    label="مصرف ماهانه / سقف ماهانه"
                    value={`${formatBytes(userInfo.user.monthly_traffic_used_bytes)} / ${
                      (userInfo.user.monthly_traffic_limit_bytes || userInfo.group?.monthly_traffic_bytes || 0) > 0
                        ? formatBytes(userInfo.user.monthly_traffic_limit_bytes || userInfo.group?.monthly_traffic_bytes || 0)
                        : "نامحدود"
                    }`}
                  />
                  <InfoBox
                    label="مصرف کل / سقف کل"
                    value={`${formatBytes(userInfo.user.traffic_used_bytes)} / ${
                      (userInfo.user.traffic_limit_bytes || userInfo.group?.total_traffic_bytes || 0) > 0
                        ? formatBytes(userInfo.user.traffic_limit_bytes || userInfo.group?.total_traffic_bytes || 0)
                        : "نامحدود"
                    }`}
                  />
                  <InfoBox
                    label="انقضا / اولین اتصال"
                    value={
                      userInfo.user.expires_at
                        ? new Date(userInfo.user.expires_at).toLocaleDateString("fa-IR")
                        : userInfo.group
                        ? `${userInfo.group.duration_value} ${userInfo.group.duration_unit} از اولین اتصال`
                        : "نامحدود"
                    }
                  />
                  <InfoBox label="ریست بعدی حجم ماهانه" value={userInfo.user.monthly_reset_at ? new Date(userInfo.user.monthly_reset_at).toLocaleDateString("fa-IR") : "با اولین اتصال"} />
                  <InfoBox label="اولین اتصال (First Login)" value={userInfo.user.first_login_at ? new Date(userInfo.user.first_login_at).toLocaleString("fa-IR") : "هنوز متصل نشده"} />
                  <InfoBox label="IP ثابت / قفل MAC" value={`${userInfo.user.static_ip || "Pool"} / ${userInfo.user.mac_binding || "آزاد"}`} />
                  <InfoBox label="توضیحات / دلیل قفل" value={userInfo.user.lock_reason || userInfo.user.comment || "—"} />
                </div>

                {/* Sanaei 3X-UI Link & One-Click Provisioning Card */}
                <div className="p-4 rounded-xl bg-slate-950/90 border border-cyan-500/30 space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h4 className="text-xs font-bold text-cyan-300 flex items-center gap-1.5">
                      <Server className="w-4 h-4" />
                      اتصال سنایی 3X-UI (VLESS / VMess / Trojan)
                    </h4>
                    {copiedText && <span className="text-[11px] text-emerald-400">✓ {copiedText} کپی شد</span>}
                  </div>

                  {userInfo.user.xui_share_link ? (
                    <div className="space-y-2">
                      <div className="flex items-center gap-2">
                        <input
                          readOnly
                          value={userInfo.user.xui_share_link}
                          className="flex-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-2 text-[11px] font-mono text-emerald-300 dir-ltr text-left"
                        />
                        <button
                          type="button"
                          onClick={() => copyLink(userInfo.user.xui_share_link || "", "لینک اتصال")}
                          className="px-3 py-2 rounded-lg bg-cyan-500 text-slate-950 font-bold text-xs flex items-center gap-1 shrink-0"
                        >
                          <Copy className="w-3.5 h-3.5" /> کپی لینک
                        </button>
                      </div>
                      {userInfo.user.xui_sub_url && (
                        <div className="flex items-center gap-2">
                          <input
                            readOnly
                            value={userInfo.user.xui_sub_url}
                            className="flex-1 rounded-lg bg-slate-900 border border-slate-800 px-3 py-1.5 text-[11px] font-mono text-violet-300 dir-ltr text-left"
                          />
                          <button
                            type="button"
                            onClick={() => copyLink(userInfo.user.xui_sub_url || "", "لینک ساب")}
                            className="px-3 py-1.5 rounded-lg bg-violet-500/20 text-violet-200 border border-violet-500/30 text-xs flex items-center gap-1 shrink-0"
                          >
                            <Link2 className="w-3.5 h-3.5" /> کپی Sub
                          </button>
                        </div>
                      )}
                    </div>
                  ) : (
                    <div className="text-xs text-slate-400">
                      این کاربر هنوز روی پنل سنایی 3X-UI ساخته نشده است.
                    </div>
                  )}

                  {xuiPanels.length > 0 && (
                    <div className="flex flex-wrap items-center gap-2 pt-1">
                      <select
                        value={provPanelID}
                        onChange={(e) => loadPanelInbounds(e.target.value)}
                        className="rounded-lg bg-slate-900 border border-slate-800 px-2.5 py-1.5 text-xs"
                      >
                        <option value="">انتخاب سرور 3X-UI...</option>
                        {xuiPanels.map((p) => (
                          <option key={p.id} value={p.id}>{p.name}</option>
                        ))}
                      </select>
                      <select
                        value={provInboundID}
                        onChange={(e) => setProvInboundID(e.target.value)}
                        className="rounded-lg bg-slate-900 border border-slate-800 px-2.5 py-1.5 text-xs"
                      >
                        <option value="">انتخاب Inbound...</option>
                        {provInbounds.map((inb) => (
                          <option key={inb.id} value={inb.id}>#{inb.id} {inb.remark} ({inb.protocol}:{inb.port})</option>
                        ))}
                      </select>
                      <button
                        type="button"
                        onClick={async () => {
                          setErr("");
                          try {
                            await apiFetch(`/api/v1/users/${userInfo.user.id}/provision-xui`, token, {
                              method: "POST",
                              body: JSON.stringify({
                                xui_panel_id: provPanelID,
                                xui_inbound_id: parseInt(provInboundID, 10) || 0,
                              }),
                            });
                            setMsg("اکانت کاربر روی پنل سنایی 3X-UI ساخته/بروزرسانی شد.");
                            inspectUser(userInfo.user.username);
                            onRefresh();
                          } catch (e: unknown) {
                            setErr(e instanceof Error ? e.message : "خطا در اتصال به 3X-UI");
                          }
                        }}
                        className="px-3 py-1.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-xs"
                      >
                        ساخت / بروزرسانی روی 3X-UI
                      </button>
                    </div>
                  )}
                </div>
              </div>

              {/* User's Recent Connection Logs */}
              <div className="p-4 rounded-2xl bg-slate-900/70 border border-slate-800 space-y-2">
                <h4 className="font-bold text-sm text-white">تاریخچه اتصال‌های اخیر ({userInfo.connection_logs?.length || 0})</h4>
                <div className="overflow-x-auto">
                  <table className="w-full text-xs text-right font-mono">
                    <thead className="text-slate-400 border-b border-slate-800">
                      <tr>
                        <th className="py-2">RAS</th>
                        <th className="py-2">IP</th>
                        <th className="py-2">مدت</th>
                        <th className="py-2">دانلود / آپلود</th>
                        <th className="py-2">علت قطع</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-800/60">
                      {(userInfo.connection_logs || []).map((c) => (
                        <tr key={c.id}>
                          <td className="py-2">{c.ras_name}</td>
                          <td className="py-2">{c.framed_ip_address || "—"}</td>
                          <td className="py-2">{formatDuration(c.session_time_sec)}</td>
                          <td className="py-2 text-emerald-300">↓ {formatBytes(c.output_octets)} / ↑ {formatBytes(c.input_octets)}</td>
                          <td className="py-2 text-amber-300">{c.terminate_cause}</td>
                        </tr>
                      ))}
                      {(userInfo.connection_logs || []).length === 0 && (
                        <tr><td colSpan={5} className="py-4 text-center text-slate-500 font-sans">هنوز اتصالی ثبت نشده است.</td></tr>
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
          ) : (
            <div className="p-10 rounded-2xl bg-slate-900/50 border border-slate-800 text-center text-slate-400 text-sm">
              نام کاربری را جستجو کنید یا از تب <strong>Search User</strong> روی هر کاربر کلیک کنید تا اطلاعات کامل IBSng او نمایش داده شود.
            </div>
          )}
        </div>
      )}

      {/* 2. SEARCH USER */}
      {subTab === "search" && (
        <div className="space-y-4">
          <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
            <input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="جستجو (نام کاربری، نام، موبایل، کامنت)..."
              className="md:col-span-2 rounded-xl bg-slate-900 border border-slate-800 px-4 py-2.5 text-sm"
            />
            <select
              value={filterGroup}
              onChange={(e) => setFilterGroup(e.target.value)}
              className="rounded-xl bg-slate-900 border border-slate-800 px-3 py-2.5 text-sm"
            >
              <option value="">همه گروه‌ها (1/3/6/12 ماهه)</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>{g.name}</option>
              ))}
            </select>
            <select
              value={filterStatus}
              onChange={(e) => setFilterStatus(e.target.value)}
              className="rounded-xl bg-slate-900 border border-slate-800 px-3 py-2.5 text-sm"
            >
              <option value="">همه وضعیت‌ها</option>
              <option value="active">فعال (Active)</option>
              <option value="expired">منقضی (Expired)</option>
              <option value="locked">قفل‌شده (Locked)</option>
              <option value="disabled">غیرفعال (Disabled)</option>
            </select>
          </div>

          {selectedIds.length > 0 && (
            <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs text-rose-200 font-semibold">
                {selectedIds.length} کاربر انتخاب شده است
              </span>
              <div className="flex items-center gap-2">
                <button
                  onClick={() => setSelectedIds([])}
                  className="px-3 py-1.5 rounded-lg bg-slate-800 text-slate-300 text-xs"
                >
                  لغو انتخاب
                </button>
                <button
                  onClick={handleBulkDelete}
                  className="px-4 py-1.5 rounded-lg bg-rose-500 hover:bg-rose-400 text-white font-bold text-xs flex items-center gap-1.5"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                  حذف انتخاب‌شده‌ها ({selectedIds.length})
                </button>
              </div>
            </div>
          )}

          <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
            <table className="w-full text-xs text-right">
              <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800">
                <tr>
                  <th className="px-3 py-3 w-8">
                    <input
                      type="checkbox"
                      checked={filtered.length > 0 && filtered.every((u) => selectedIds.includes(u.id))}
                      onChange={(e) => {
                        if (e.target.checked) {
                          setSelectedIds(filtered.map((u) => u.id));
                        } else {
                          setSelectedIds([]);
                        }
                      }}
                    />
                  </th>
                  <th className="px-4 py-3">نام کاربری</th>
                  <th className="px-4 py-3">گروه (مدت / نوع)</th>
                  <th className="px-4 py-3">وضعیت</th>
                  <th className="px-4 py-3">ترافیک ماهانه</th>
                  <th className="px-4 py-3">ترافیک کل</th>
                  <th className="px-4 py-3">انقضا</th>
                  <th className="px-4 py-3 text-left">عملیات</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/70">
                {filtered.map((u) => {
                  const grp = u.group_id ? groupMap.get(u.group_id) : undefined;
                  const effMode = u.traffic_mode === "inherit" && grp ? grp.traffic_mode : u.traffic_mode;
                  const mLimit = u.monthly_traffic_limit_bytes || grp?.monthly_traffic_bytes || 0;
                  const tLimit = u.traffic_limit_bytes || grp?.total_traffic_bytes || 0;
                  const isSel = selectedIds.includes(u.id);
                  return (
                    <tr key={u.id} className={`hover:bg-slate-800/30 ${isSel ? "bg-rose-500/5" : ""}`}>
                      <td className="px-3 py-3">
                        <input
                          type="checkbox"
                          checked={isSel}
                          onChange={(e) => {
                            if (e.target.checked) {
                              setSelectedIds((prev) => [...prev, u.id]);
                            } else {
                              setSelectedIds((prev) => prev.filter((x) => x !== u.id));
                            }
                          }}
                        />
                      </td>
                      <td className="px-4 py-3">
                        <button
                          onClick={() => inspectUser(u.username)}
                          className="font-mono font-bold text-cyan-300 hover:underline"
                        >
                          {u.username}
                        </button>
                        <div className="text-[11px] text-slate-500">{u.full_name || u.comment || "—"}</div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-mono text-white">{grp?.name || "—"}</div>
                        <div className="text-[10px] text-violet-300">{formatTrafficMode(effMode)}</div>
                      </td>
                      <td className="px-4 py-3"><StatusBadge status={u.status} /></td>
                      <td className="px-4 py-3 font-mono">
                        {effMode === "unlimited" ? (
                          <span className="text-emerald-400">∞ نامحدود</span>
                        ) : mLimit > 0 ? (
                          <span>{formatBytes(u.monthly_traffic_used_bytes)} / {formatBytes(mLimit)}</span>
                        ) : (
                          "—"
                        )}
                      </td>
                      <td className="px-4 py-3 font-mono">
                        {effMode === "unlimited" ? (
                          <span className="text-slate-400">{formatBytes(u.traffic_used_bytes)}</span>
                        ) : tLimit > 0 ? (
                          <span>{formatBytes(u.traffic_used_bytes)} / {formatBytes(tLimit)}</span>
                        ) : (
                          formatBytes(u.traffic_used_bytes)
                        )}
                      </td>
                      <td className="px-4 py-3 font-mono text-slate-300">
                        {u.expires_at
                          ? new Date(u.expires_at).toLocaleDateString("fa-IR")
                          : grp
                          ? `${grp.duration_value} ${grp.duration_unit} (اولین اتصال)`
                          : "—"}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex justify-end gap-1.5">
                          <button
                            onClick={() => inspectUser(u.username)}
                            className="px-2.5 py-1 rounded-lg bg-cyan-500/10 text-cyan-300 hover:bg-cyan-500/20"
                          >
                            جزئیات
                          </button>
                          <button
                            onClick={() => inspectUser(u.username, true)}
                            className="px-2.5 py-1 rounded-lg bg-violet-500/10 text-violet-300 hover:bg-violet-500/20 flex items-center gap-1"
                          >
                            <Edit3 className="w-3 h-3" /> ویرایش
                          </button>
                          <button
                            onClick={() => handleDeleteOneUser(u.id, u.username)}
                            className="px-2.5 py-1 rounded-lg bg-rose-500/15 text-rose-300 hover:bg-rose-500/25 flex items-center gap-1"
                          >
                            <Trash2 className="w-3 h-3" /> حذف
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
                {filtered.length === 0 && (
                  <tr><td colSpan={8} className="px-4 py-10 text-center text-slate-500">کاربری یافت نشد.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* 3. ADD NEW USER (IBSng Account Creator for 1 or N accounts + Manual Custom Form) */}
      {subTab === "add" && (
        <div className="space-y-4">
          <div className="flex flex-wrap gap-2">
            <button
              onClick={() => setAddMode("creator")}
              className={`px-4 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 ${addMode === "creator" ? "bg-cyan-500 text-slate-950" : "bg-slate-900 border border-slate-800 text-slate-300"}`}
            >
              <Wand2 className="w-4 h-4" />
              IBSng Account Creator (الگوی ساخت تکی و تعدادی)
            </button>
            <button
              onClick={() => setAddMode("manual")}
              className={`px-4 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 ${addMode === "manual" ? "bg-violet-500 text-white" : "bg-slate-900 border border-slate-800 text-slate-300"}`}
            >
              <Plus className="w-4 h-4" />
              ساخت دستی تکی با تنظیمات پیشرفته (Static IP / MAC / حجم سفارشی)
            </button>
            <button
              onClick={() => setAddMode("import")}
              className={`px-4 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 ${addMode === "import" ? "bg-emerald-500 text-slate-950" : "bg-slate-900 border border-slate-800 text-slate-300"}`}
            >
              <FileSpreadsheet className="w-4 h-4" />
              ورود گروهی از فایل TXT / CSV (مشابه IBSng)
            </button>
          </div>

          {addMode === "creator" ? (
            <AccountCreatorPanel
              token={token}
              groups={groups}
              resellerDiscount={resellerDiscount}
              onCreated={onRefresh}
            />
          ) : addMode === "import" ? (
            <UserImportPanel
              token={token}
              groups={groups}
              onImported={onRefresh}
            />
          ) : (
            <form onSubmit={handleCreateSingle} className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 grid grid-cols-1 md:grid-cols-3 gap-3">
              <div className="md:col-span-3 flex items-center justify-between">
                <span className="text-xs font-bold text-slate-300">ساخت تکی دستی (یا تولید یوزر/رمز با الگوی ذخیره‌شده)</span>
                <button
                  type="button"
                  onClick={fillManualFromSavedPattern}
                  className="px-3 py-1.5 rounded-lg bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-300 text-xs font-semibold flex items-center gap-1"
                >
                  <Wand2 className="w-3.5 h-3.5" /> تولید خودکار یوزر و رمز با الگو
                </button>
              </div>
              <input required placeholder="نام کاربری (Username)" value={singleForm.username} onChange={(e) => setSingleForm({ ...singleForm, username: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm font-mono" />
              <input required placeholder="رمز عبور" value={singleForm.password_plain} onChange={(e) => setSingleForm({ ...singleForm, password_plain: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm font-mono" />
              <select value={singleForm.group_id} onChange={(e) => setSingleForm({ ...singleForm, group_id: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm">
                <option value="">انتخاب گروه (1/3/6/12 ماهه یا حجمی)...</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>{g.name} ({g.duration_value} {g.duration_unit} - {formatTrafficMode(g.traffic_mode)})</option>
                ))}
              </select>
              <select value={singleForm.traffic_mode} onChange={(e) => setSingleForm({ ...singleForm, traffic_mode: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm">
                <option value="inherit">ترافیک: ارث‌بری از گروه (پیشنهادی)</option>
                <option value="unlimited">ترافیک: نامحدود (Unlimited)</option>
                <option value="monthly">ترافیک: ماهانه (ریست خودکار)</option>
                <option value="total">ترافیک: حجم کل</option>
              </select>
              <input type="number" placeholder="سقف ماهانه سفارشی GB (0=از گروه)" value={singleForm.monthly_gb} onChange={(e) => setSingleForm({ ...singleForm, monthly_gb: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm" />
              <input type="number" placeholder="سقف کل سفارشی GB (0=از گروه)" value={singleForm.total_gb} onChange={(e) => setSingleForm({ ...singleForm, total_gb: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm" />
              <input placeholder="نام و نام خانوادگی" value={singleForm.full_name} onChange={(e) => setSingleForm({ ...singleForm, full_name: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm" />
              <input placeholder="شماره موبایل" value={singleForm.phone} onChange={(e) => setSingleForm({ ...singleForm, phone: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm" />
              <input placeholder="Static IP (اختیاری)" value={singleForm.static_ip} onChange={(e) => setSingleForm({ ...singleForm, static_ip: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm font-mono" />
              <input placeholder="قفل MAC / Caller-ID (اختیاری)" value={singleForm.mac_binding} onChange={(e) => setSingleForm({ ...singleForm, mac_binding: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm font-mono" />
              <input placeholder="توضیحات (Comment)" value={singleForm.comment} onChange={(e) => setSingleForm({ ...singleForm, comment: e.target.value })} className="md:col-span-2 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm" />
              <div className="md:col-span-3 flex flex-wrap items-center justify-between gap-2">
                {resellerDiscount >= 0 && singleForm.group_id && groupMap.get(singleForm.group_id)?.price ? (
                  <div className="text-xs font-mono text-emerald-300">
                    هزینه قابل کسر از اعتبار شما: {Math.round((groupMap.get(singleForm.group_id)?.price || 0) * (1 - resellerDiscount / 100)).toLocaleString()} تومان
                  </div>
                ) : <div />}
                <button type="submit" className="px-6 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-bold text-sm">
                  ثبت کاربر در دیتابیس
                </button>
              </div>
            </form>
          )}
        </div>
      )}

      {/* 4. ADD USER SAVES */}
      {subTab === "saves" && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-hidden">
            <table className="w-full text-xs text-right">
              <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800">
                <tr>
                  <th className="px-4 py-3">تاریخ</th>
                  <th className="px-4 py-3">گروه</th>
                  <th className="px-4 py-3">تعداد</th>
                  <th className="px-4 py-3">توضیحات</th>
                  <th className="px-4 py-3">مشاهده</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/70">
                {saves.map((sv) => (
                  <tr key={sv.id} className="hover:bg-slate-800/30">
                    <td className="px-4 py-2.5 font-mono text-slate-400">{new Date(sv.created_at).toLocaleDateString("fa-IR")}</td>
                    <td className="px-4 py-2.5 font-mono text-cyan-300">{sv.group_name || "—"}</td>
                    <td className="px-4 py-2.5 font-bold text-white">{sv.user_count}</td>
                    <td className="px-4 py-2.5 text-slate-400">{sv.comment}</td>
                    <td className="px-4 py-2.5">
                      <button onClick={() => openSaveBatch(sv.id)} className="px-2.5 py-1 rounded bg-cyan-500/15 text-cyan-300">
                        لیست
                      </button>
                    </td>
                  </tr>
                ))}
                {saves.length === 0 && (
                  <tr><td colSpan={5} className="py-10 text-center text-slate-500">هنوز دسته کاربری ساخته نشده است.</td></tr>
                )}
              </tbody>
            </table>
          </div>

          <div className="p-4 rounded-2xl bg-slate-900/75 border border-slate-800 space-y-3">
            <div className="flex items-center justify-between">
              <h4 className="font-bold text-sm text-white">
                {selectedSave ? `اکانت‌های دسته (${selectedSave.user_count} عدد)` : "یک دسته را انتخاب کنید"}
              </h4>
              {selectedSave && (
                <button
                  onClick={() => downloadCSV(selectedSave)}
                  className="px-3 py-1.5 rounded-lg bg-emerald-500/15 text-emerald-300 text-xs flex items-center gap-1"
                >
                  <Download className="w-3.5 h-3.5" /> خروجی CSV
                </button>
              )}
            </div>
            {selectedSave?.details && (
              <div className="max-h-72 overflow-y-auto font-mono text-xs divide-y divide-slate-800/60">
                {selectedSave.details.map((d) => (
                  <div key={d.id} className="py-1.5 flex items-center justify-between gap-2 px-2">
                    <button onClick={() => inspectUser(d.username)} className="text-cyan-300 hover:underline">
                      {d.username}
                    </button>
                    <div className="flex items-center gap-2">
                      <span className="text-amber-300">{d.password_plain}</span>
                      {d.user_id && (
                        <button
                          onClick={() => handleDeleteOneUser(d.user_id!, d.username)}
                          title="حذف کاربر"
                          className="p-1 rounded bg-rose-500/15 hover:bg-rose-500/30 text-rose-300"
                        >
                          <Trash2 className="w-3 h-3" />
                        </button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

function StatusBadge({ status }: { status: string }) {
  const cls =
    status === "active"
      ? "bg-emerald-500/15 text-emerald-300 border-emerald-500/30"
      : status === "expired"
      ? "bg-amber-500/15 text-amber-300 border-amber-500/30"
      : "bg-rose-500/15 text-rose-300 border-rose-500/30";
  const label =
    status === "active" ? "فعال" : status === "expired" ? "منقضی" : status === "locked" ? "قفل" : "غیرفعال";
  return <span className={`px-2 py-0.5 rounded-full text-[11px] border ${cls}`}>{label}</span>;
}

function InfoBox({ label, value }: { label: string; value: string }) {
  return (
    <div className="p-3 rounded-xl bg-slate-950/70 border border-slate-800/80">
      <div className="text-[11px] text-slate-500">{label}</div>
      <div className="text-slate-100 font-semibold mt-1 font-mono">{value}</div>
    </div>
  );
}
