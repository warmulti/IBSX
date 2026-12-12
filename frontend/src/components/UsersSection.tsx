"use client";

import React, { useState } from "react";
import {
  Plus,
  Search,
  Trash2,
  Zap,
  UserX,
  Lock,
  Unlock,
  RotateCcw,
  Download,
  UserCheck,
  Users,
  FileSpreadsheet,
  Copy,
  Link2,
  Server,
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

  // Add User (Single & Batch)
  const [addMode, setAddMode] = useState<"single" | "batch">("single");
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
  const [batchForm, setBatchForm] = useState({
    count: "10",
    prefix: "vpn",
    start_number: "1001",
    password_len: "8",
    fixed_password: "",
    group_id: groups[0]?.id || "",
    comment: "ساخت دسته‌ای",
  });
  const [selectedSave, setSelectedSave] = useState<AddUserSave | null>(null);
  const [provPanelID, setProvPanelID] = useState("");
  const [provInbounds, setProvInbounds] = useState<XUIInbound[]>([]);
  const [provInboundID, setProvInboundID] = useState("");
  const [copiedText, setCopiedText] = useState("");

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

  async function inspectUser(username: string) {
    if (!username.trim()) return;
    setErr("");
    try {
      const data = await apiFetch<NonNullable<typeof userInfo>>(
        `/api/v1/users/lookup/${encodeURIComponent(username.trim())}`,
        token
      );
      setUserInfo(data);
      setLookupInput(data.user.username);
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

  async function handleCreateBatch(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      const save = await apiFetch<AddUserSave>("/api/v1/users/batch", token, {
        method: "POST",
        body: JSON.stringify({
          count: parseInt(batchForm.count, 10) || 10,
          prefix: batchForm.prefix,
          start_number: parseInt(batchForm.start_number, 10) || 1,
          password_len: parseInt(batchForm.password_len, 10) || 8,
          fixed_password: batchForm.fixed_password,
          group_id: batchForm.group_id,
          comment: batchForm.comment,
        }),
      });
      setSelectedSave(save);
      setMsg(`${save.user_count} کاربر جدید ساخته و در Add User Saves ذخیره شدند.`);
      onRefresh();
      onSubTab("saves");
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ساخت دسته‌ای");
    }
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
                      className="px-3 py-2 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 text-xs font-semibold flex items-center gap-1"
                    >
                      <UserX className="w-3.5 h-3.5" /> قطع نشست
                    </button>
                  </div>
                </div>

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

          <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
            <table className="w-full text-xs text-right">
              <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800">
                <tr>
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
                  return (
                    <tr key={u.id} className="hover:bg-slate-800/30">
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
                            onClick={async () => {
                              if (!confirm(`کاربر ${u.username} حذف شود؟`)) return;
                              await apiFetch(`/api/v1/users/${u.id}`, token, { method: "DELETE" });
                              onRefresh();
                            }}
                            className="p-1.5 rounded-lg bg-rose-500/10 text-rose-300 hover:bg-rose-500/20"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
                {filtered.length === 0 && (
                  <tr><td colSpan={7} className="px-4 py-10 text-center text-slate-500">کاربری یافت نشد.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* 3. ADD NEW USER (Single or Batch Add User Saves) */}
      {subTab === "add" && (
        <div className="space-y-4">
          <div className="flex gap-2">
            <button
              onClick={() => setAddMode("single")}
              className={`px-4 py-2 rounded-xl text-xs font-bold ${addMode === "single" ? "bg-cyan-500 text-slate-950" : "bg-slate-900 border border-slate-800 text-slate-300"}`}
            >
              ساخت تکی کاربر
            </button>
            <button
              onClick={() => setAddMode("batch")}
              className={`px-4 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 ${addMode === "batch" ? "bg-violet-500 text-white" : "bg-slate-900 border border-slate-800 text-slate-300"}`}
            >
              <Users className="w-4 h-4" />
              ساخت دسته‌ای (Add User Saves)
            </button>
          </div>

          {addMode === "single" ? (
            <form onSubmit={handleCreateSingle} className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 grid grid-cols-1 md:grid-cols-3 gap-3">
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
          ) : (
            <form onSubmit={handleCreateBatch} className="p-5 rounded-2xl bg-slate-900/80 border border-violet-500/30 grid grid-cols-1 md:grid-cols-3 gap-3">
              <div className="md:col-span-3 text-sm font-bold text-violet-300">
                ساخت دسته‌ای اکانت (دقیقاً مشابه Add User Saves در IBSng با خروجی CSV)
              </div>
              <select required value={batchForm.group_id} onChange={(e) => setBatchForm({ ...batchForm, group_id: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm">
                <option value="">انتخاب گروه (1/3/6/12 ماهه)...</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>{g.name}</option>
                ))}
              </select>
              <input required type="number" min={1} max={500} placeholder="تعداد کاربر (مثلاً 20)" value={batchForm.count} onChange={(e) => setBatchForm({ ...batchForm, count: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm" />
              <input required placeholder="پیشوند نام کاربری (مثلاً vpn)" value={batchForm.prefix} onChange={(e) => setBatchForm({ ...batchForm, prefix: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm font-mono" />
              <input type="number" placeholder="شروع شماره‌گذاری (مثلاً 1001)" value={batchForm.start_number} onChange={(e) => setBatchForm({ ...batchForm, start_number: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm font-mono" />
              <input type="number" placeholder="طول رمز تصادفی (پیش‌فرض 8)" value={batchForm.password_len} onChange={(e) => setBatchForm({ ...batchForm, password_len: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm" />
              <input placeholder="رمز ثابت (خالی = رمز تصادفی)" value={batchForm.fixed_password} onChange={(e) => setBatchForm({ ...batchForm, fixed_password: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm font-mono" />
              <input placeholder="توضیحات دسته (Comment)" value={batchForm.comment} onChange={(e) => setBatchForm({ ...batchForm, comment: e.target.value })} className="md:col-span-2 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-sm" />
              <button type="submit" className="rounded-xl bg-violet-500 hover:bg-violet-400 text-white font-bold text-sm py-2.5">
                تولید و ذخیره دسته کاربران
              </button>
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
                  <div key={d.id} className="py-1.5 flex justify-between px-2">
                    <span className="text-cyan-300">{d.username}</span>
                    <span className="text-amber-300">{d.password_plain}</span>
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
