"use client";

import React, { useCallback, useEffect, useState } from "react";
import {
  Activity,
  BadgePercent,
  Copy,
  FileSpreadsheet,
  LogOut,
  Plus,
  RefreshCw,
  Shield,
  Users,
  Wallet,
} from "lucide-react";
import {
  ActiveSession,
  AddUserSave,
  AdminUser,
  apiFetch,
  DepositLog,
  formatBytes,
  formatTrafficMode,
  User,
  UserGroup,
  XUIPanel,
} from "@/lib/api";
import { UsersSection, UserSubTab } from "@/components/UsersSection";

interface Props {
  token: string;
  me: AdminUser;
  onLogout: () => void;
}

export function ResellerPortal({ token, me, onLogout }: Props) {
  const [tab, setTab] = useState<"wallet" | "users" | "online">("wallet");
  const [userSub, setUserSub] = useState<UserSubTab>("search");

  const [summary, setSummary] = useState<{
    admin: AdminUser;
    total_users: number;
    active_users: number;
    expired_users: number;
    locked_users: number;
    online_users: number;
    deposit_logs: DepositLog[];
  } | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [groups, setGroups] = useState<UserGroup[]>([]);
  const [saves, setSaves] = useState<AddUserSave[]>([]);
  const [sessions, setSessions] = useState<ActiveSession[]>([]);
  const [xuiPanels, setXuiPanels] = useState<XUIPanel[]>([]);
  const [copiedId, setCopiedId] = useState("");

  const loadAll = useCallback(async () => {
    try {
      const [sm, us, gr, sv, ss, xp] = await Promise.all([
        apiFetch<NonNullable<typeof summary>>("/api/v1/reseller/summary", token),
        apiFetch<User[]>("/api/v1/users", token),
        apiFetch<UserGroup[]>("/api/v1/groups", token),
        apiFetch<AddUserSave[]>("/api/v1/user-saves?limit=50", token),
        apiFetch<ActiveSession[]>("/api/v1/sessions", token),
        apiFetch<XUIPanel[]>("/api/v1/xui-panels", token),
      ]);
      setSummary(sm);
      setUsers(us || []);
      setGroups(gr || []);
      setSaves(sv || []);
      setSessions(ss || []);
      setXuiPanels(xp || []);
    } catch {
      // ignore
    }
  }, [token]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  const adm = summary?.admin || me;
  const discount = adm.discount_percent || 0;

  return (
    <div className="min-h-screen flex flex-col">
      <header className="sticky top-0 z-30 bg-slate-950/95 backdrop-blur-md border-b border-slate-800">
        <div className="max-w-7xl mx-auto px-4 py-3 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="w-9 h-9 rounded-xl bg-gradient-to-br from-emerald-500 to-cyan-600 flex items-center justify-center text-white">
              <Shield className="w-5 h-5" />
            </div>
            <div>
              <div className="font-extrabold text-white text-sm">پنل نمایندگی اختصاصی <span className="text-emerald-400">IBS-Next</span></div>
              <div className="text-[11px] text-slate-400">
                نماینده: <span className="font-mono text-cyan-300">{adm.username}</span> • تخفیف: <span className="text-amber-300">{discount}%</span>
              </div>
            </div>
          </div>

          <nav className="flex items-center gap-1.5">
            <button
              onClick={() => setTab("wallet")}
              className={`px-3.5 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 ${
                tab === "wallet" ? "bg-emerald-500 text-slate-950" : "bg-slate-900 text-slate-300"
              }`}
            >
              <Wallet className="w-4 h-4" /> کیف پول و تعرفه‌ها
            </button>
            <button
              onClick={() => {
                setTab("users");
                setUserSub("search");
              }}
              className={`px-3.5 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 ${
                tab === "users" ? "bg-emerald-500 text-slate-950" : "bg-slate-900 text-slate-300"
              }`}
            >
              <Users className="w-4 h-4" /> کاربران من ({users.length})
            </button>
            <button
              onClick={() => {
                setTab("users");
                setUserSub("add");
              }}
              className="px-3.5 py-2 rounded-xl text-xs font-bold bg-cyan-500/20 text-cyan-300 border border-cyan-500/30 flex items-center gap-1"
            >
              <Plus className="w-4 h-4" /> ساخت اکانت جدید
            </button>
            <button
              onClick={() => setTab("online")}
              className={`px-3.5 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 ${
                tab === "online" ? "bg-emerald-500 text-slate-950" : "bg-slate-900 text-slate-300"
              }`}
            >
              <Activity className="w-4 h-4" /> آنلاین‌ها ({sessions.length})
            </button>
          </nav>

          <div className="flex items-center gap-2">
            <button onClick={loadAll} className="p-2 rounded-lg bg-slate-900 text-slate-300 hover:text-white"><RefreshCw className="w-4 h-4" /></button>
            <button onClick={onLogout} className="p-2 rounded-lg bg-slate-900 hover:bg-rose-500/20 text-slate-400 hover:text-rose-300"><LogOut className="w-4 h-4" /></button>
          </div>
        </div>
      </header>

      <main className="flex-1 max-w-7xl w-full mx-auto p-4 lg:p-6 space-y-6">
        {/* Wallet KPIs */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <div className="p-5 rounded-2xl bg-gradient-to-br from-emerald-950/60 to-slate-900 border border-emerald-500/30">
            <div className="text-xs text-emerald-300 flex items-center gap-1"><Wallet className="w-4 h-4" /> موجودی اعتبار شما</div>
            <div className="text-2xl font-extrabold font-mono text-white mt-1">
              {Math.round(adm.deposit_balance).toLocaleString()} <span className="text-xs font-sans text-emerald-400">تومان</span>
            </div>
            <div className="text-[11px] text-slate-400 mt-1">سقف بدهی مجاز: {Math.round(adm.deposit_limit).toLocaleString()} تومان</div>
          </div>

          <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800">
            <div className="text-xs text-slate-400 flex items-center gap-1"><BadgePercent className="w-4 h-4 text-amber-400" /> تخفیف نمایندگی</div>
            <div className="text-2xl font-extrabold font-mono text-amber-300 mt-1">{discount}%</div>
            <div className="text-[11px] text-slate-500 mt-1">اعمال خودکار روی همه پکیج‌ها</div>
          </div>

          <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800">
            <div className="text-xs text-slate-400">کل کاربران شما</div>
            <div className="text-2xl font-extrabold font-mono text-cyan-300 mt-1">{summary?.total_users ?? users.length}</div>
            <div className="text-[11px] text-slate-500 mt-1">
              {summary?.active_users ?? 0} فعال • {summary?.expired_users ?? 0} منقضی {adm.max_users > 0 ? `• سقف ${adm.max_users}` : ""}
            </div>
          </div>

          <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800">
            <div className="text-xs text-slate-400">کاربران آنلاین شما</div>
            <div className="text-2xl font-extrabold font-mono text-emerald-400 mt-1">{sessions.length}</div>
            <div className="text-[11px] text-slate-500 mt-1">تعداد دسته‌های ساخته‌شده: {saves.length}</div>
          </div>
        </div>

        {tab === "wallet" && (
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
            {/* Group Price List with Reseller Discount */}
            <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-3">
              <h3 className="font-bold text-white text-sm">لیست قیمت پکیج‌ها و گروه‌ها (با تخفیف {discount}% شما)</h3>
              <div className="space-y-2 max-h-96 overflow-y-auto">
                {groups.map((g) => {
                  const net = Math.round(g.price * (1 - discount / 100));
                  return (
                    <div key={g.id} className="p-3 rounded-xl bg-slate-950 border border-slate-800 flex items-center justify-between gap-2">
                      <div>
                        <div className="font-mono font-bold text-white text-xs">{g.name}</div>
                        <div className="text-[11px] text-slate-400">
                          {g.duration_value} {g.duration_unit} • {formatTrafficMode(g.traffic_mode)}
                          {g.xui_panel_id ? " • متصل به 3X-UI ✓" : ""}
                        </div>
                      </div>
                      <div className="text-left font-mono">
                        {discount > 0 && g.price > 0 && (
                          <div className="text-[10px] text-slate-500 line-through">{g.price.toLocaleString()}</div>
                        )}
                        <div className="text-sm font-bold text-emerald-300">{net.toLocaleString()} ت</div>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>

            {/* Reseller Deposit Ledger */}
            <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-3">
              <h3 className="font-bold text-white text-sm flex items-center gap-2">
                <FileSpreadsheet className="w-4 h-4 text-cyan-400" />
                گردش حساب و تراکنش‌های اعتبار شما
              </h3>
              <div className="overflow-x-auto max-h-96 overflow-y-auto">
                <table className="w-full text-xs text-right font-mono">
                  <thead className="text-slate-400 border-b border-slate-800 font-sans">
                    <tr>
                      <th className="py-2">تاریخ</th>
                      <th className="py-2">مبلغ</th>
                      <th className="py-2">مانده</th>
                      <th className="py-2">شرح</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-800/60">
                    {(summary?.deposit_logs || []).map((l) => (
                      <tr key={l.id}>
                        <td className="py-2 text-slate-400">{new Date(l.created_at).toLocaleDateString("fa-IR")}</td>
                        <td className={`py-2 font-bold ${l.delta_deposit >= 0 ? "text-emerald-400" : "text-rose-400"}`}>
                          {l.delta_deposit >= 0 ? "+" : ""}
                          {Math.round(l.delta_deposit).toLocaleString()}
                        </td>
                        <td className="py-2 text-white">{Math.round(l.balance_after).toLocaleString()}</td>
                        <td className="py-2 font-sans text-slate-300">{l.comment || l.action}</td>
                      </tr>
                    ))}
                    {(summary?.deposit_logs || []).length === 0 && (
                      <tr><td colSpan={4} className="py-8 text-center text-slate-500 font-sans">هنوز تراکنشی ثبت نشده است.</td></tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        )}

        {tab === "users" && (
          <UsersSection
            token={token}
            subTab={userSub}
            onSubTab={setUserSub}
            users={users}
            groups={groups}
            saves={saves}
            xuiPanels={xuiPanels}
            resellerDiscount={discount}
            onRefresh={loadAll}
          />
        )}

        {tab === "online" && (
          <div className="rounded-2xl bg-slate-900/75 border border-slate-800 overflow-x-auto">
            <table className="w-full text-xs text-right font-mono">
              <thead className="bg-slate-950/60 text-slate-400 border-b border-slate-800 font-sans">
                <tr>
                  <th className="px-4 py-3">کاربر</th>
                  <th className="px-4 py-3">RAS / پروتکل</th>
                  <th className="px-4 py-3">IP</th>
                  <th className="px-4 py-3">دانلود / آپلود</th>
                  <th className="px-4 py-3">عملیات</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/70">
                {sessions.map((s) => (
                  <tr key={s.id}>
                    <td className="px-4 py-2.5 text-white font-bold">{s.username}</td>
                    <td className="px-4 py-2.5">{s.ras_name} ({s.protocol})</td>
                    <td className="px-4 py-2.5">{s.framed_ip_address || "—"}</td>
                    <td className="px-4 py-2.5 text-emerald-300">↓ {formatBytes(s.output_octets)} / ↑ {formatBytes(s.input_octets)}</td>
                    <td className="px-4 py-2.5">
                      <button
                        onClick={() => {
                          navigator.clipboard.writeText(s.username);
                          setCopiedId(s.id);
                        }}
                        className="px-2 py-1 rounded bg-slate-800 text-cyan-300 font-sans inline-flex items-center gap-1"
                      >
                        <Copy className="w-3 h-3" /> {copiedId === s.id ? "کپی شد" : "کپی"}
                      </button>
                    </td>
                  </tr>
                ))}
                {sessions.length === 0 && (
                  <tr><td colSpan={5} className="py-10 text-center text-slate-500 font-sans">هیچ کاربر آنلاینی ندارید.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        )}
      </main>
    </div>
  );
}
