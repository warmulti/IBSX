"use client";

import React, { useState } from "react";
import { Gauge, Layers, Plus, Trash2, Moon, ShieldAlert } from "lucide-react";
import { apiFetch, ChargePlan, formatBytes, UserGroup } from "@/lib/api";

interface Props {
  token: string;
  plans: ChargePlan[];
  groups: UserGroup[];
  onRefresh: () => void;
}

export function PlansGroupsTab({ token, plans, groups, onRefresh }: Props) {
  const [showPlanForm, setShowPlanForm] = useState(false);
  const [showGroupForm, setShowGroupForm] = useState(false);

  const [pForm, setPForm] = useState({
    name: "",
    plan_type: "hybrid",
    traffic_gb: "50",
    validity_days: "30",
    download_kbps: "20480",
    upload_kbps: "10240",
    simultaneous_use: "2",
    night_free_enabled: false,
    night_start_hour: "2",
    night_end_hour: "7",
    night_multiplier: "0.5",
    fup_enabled: false,
    fup_gb: "100",
    fup_down_kbps: "4096",
    fup_up_kbps: "2048",
    description: "",
  });

  const [gForm, setGForm] = useState({
    name: "",
    charge_plan_id: plans[0]?.id || "",
    description: "",
  });

  async function handleCreatePlan(e: React.FormEvent) {
    e.preventDefault();
    await apiFetch("/api/v1/plans", token, {
      method: "POST",
      body: JSON.stringify({
        name: pForm.name,
        plan_type: pForm.plan_type,
        traffic_limit_bytes: Math.round((parseFloat(pForm.traffic_gb) || 0) * 1024 * 1024 * 1024),
        validity_days: parseInt(pForm.validity_days, 10) || 30,
        expire_mode: "first_login",
        download_kbps: parseInt(pForm.download_kbps, 10) || 0,
        upload_kbps: parseInt(pForm.upload_kbps, 10) || 0,
        simultaneous_use: parseInt(pForm.simultaneous_use, 10) || 1,
        interim_interval_sec: 60,
        rules: {
          download_multiplier: 1,
          upload_multiplier: 1,
          night_free_enabled: pForm.night_free_enabled,
          night_start_hour: parseInt(pForm.night_start_hour, 10) || 2,
          night_end_hour: parseInt(pForm.night_end_hour, 10) || 7,
          night_multiplier: parseFloat(pForm.night_multiplier) || 0,
          fup_enabled: pForm.fup_enabled,
          fup_threshold_bytes: Math.round((parseFloat(pForm.fup_gb) || 0) * 1024 * 1024 * 1024),
          fup_download_kbps: parseInt(pForm.fup_down_kbps, 10) || 0,
          fup_upload_kbps: parseInt(pForm.fup_up_kbps, 10) || 0,
        },
        description: pForm.description,
      }),
    });
    setShowPlanForm(false);
    setPForm({ ...pForm, name: "", description: "" });
    onRefresh();
  }

  async function handleCreateGroup(e: React.FormEvent) {
    e.preventDefault();
    await apiFetch("/api/v1/groups", token, {
      method: "POST",
      body: JSON.stringify({
        name: gForm.name,
        charge_plan_id: gForm.charge_plan_id || null,
        allowed_protocols: ["l2tp", "pptp", "sstp", "openvpn", "ocserv", "wireguard"],
        description: gForm.description,
      }),
    });
    setShowGroupForm(false);
    setGForm({ name: "", charge_plan_id: plans[0]?.id || "", description: "" });
    onRefresh();
  }

  return (
    <div className="space-y-8">
      {/* Charge Plans */}
      <div className="space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-bold text-white flex items-center gap-2">
            <Gauge className="w-5 h-5 text-cyan-400" />
            تعرفه‌ها و قوانین شارژینگ (IBSng Charge Rules)
          </h2>
          <button
            onClick={() => setShowPlanForm(!showPlanForm)}
            className="px-4 py-2 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold text-sm flex items-center gap-1.5"
          >
            <Plus className="w-4 h-4" />
            تعرفه جدید
          </button>
        </div>

        {showPlanForm && (
          <form onSubmit={handleCreatePlan} className="p-5 rounded-2xl bg-slate-900/90 border border-slate-800 grid grid-cols-1 md:grid-cols-4 gap-3">
            <input required placeholder="نام تعرفه" value={pForm.name} onChange={(e) => setPForm({ ...pForm, name: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
            <input type="number" placeholder="حجم (GB - صفر=نامحدود)" value={pForm.traffic_gb} onChange={(e) => setPForm({ ...pForm, traffic_gb: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
            <input type="number" placeholder="سرعت دانلود (Kbps)" value={pForm.download_kbps} onChange={(e) => setPForm({ ...pForm, download_kbps: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
            <input type="number" placeholder="سرعت آپلود (Kbps)" value={pForm.upload_kbps} onChange={(e) => setPForm({ ...pForm, upload_kbps: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
            <input type="number" placeholder="اعتبار (روز)" value={pForm.validity_days} onChange={(e) => setPForm({ ...pForm, validity_days: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
            <input type="number" placeholder="کاربر همزمان" value={pForm.simultaneous_use} onChange={(e) => setPForm({ ...pForm, simultaneous_use: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
            <label className="flex items-center gap-2 text-xs text-slate-300">
              <input type="checkbox" checked={pForm.night_free_enabled} onChange={(e) => setPForm({ ...pForm, night_free_enabled: e.target.checked })} />
              ترافیک شبانه (02-07 نیم‌بها)
            </label>
            <label className="flex items-center gap-2 text-xs text-slate-300">
              <input type="checkbox" checked={pForm.fup_enabled} onChange={(e) => setPForm({ ...pForm, fup_enabled: e.target.checked })} />
              فعال‌سازی FUP با CoA
            </label>
            <div className="md:col-span-4 flex justify-end gap-2">
              <button type="button" onClick={() => setShowPlanForm(false)} className="px-4 py-2 rounded-xl bg-slate-800 text-sm">انصراف</button>
              <button type="submit" className="px-5 py-2 rounded-xl bg-cyan-500 text-slate-950 font-semibold text-sm">ذخیره تعرفه</button>
            </div>
          </form>
        )}

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {plans.map((p) => (
            <div key={p.id} className="p-5 rounded-2xl bg-slate-900/75 border border-slate-800 space-y-3">
              <div className="flex items-start justify-between">
                <div>
                  <h3 className="font-bold text-white">{p.name}</h3>
                  <p className="text-xs text-slate-400 mt-0.5">{p.description || p.plan_type}</p>
                </div>
                <button
                  onClick={async () => {
                    await apiFetch(`/api/v1/plans/${p.id}`, token, { method: "DELETE" });
                    onRefresh();
                  }}
                  className="p-1.5 rounded-lg bg-rose-500/10 hover:bg-rose-500/20 text-rose-300"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>
              <div className="grid grid-cols-3 gap-2 text-xs font-mono">
                <div className="p-2.5 rounded-xl bg-slate-950/70 border border-slate-800/80">
                  <div className="text-slate-500">حجم</div>
                  <div className="text-cyan-300 font-bold mt-0.5">
                    {p.traffic_limit_bytes > 0 ? formatBytes(p.traffic_limit_bytes) : "نامحدود"}
                  </div>
                </div>
                <div className="p-2.5 rounded-xl bg-slate-950/70 border border-slate-800/80">
                  <div className="text-slate-500">سرعت Down/Up</div>
                  <div className="text-emerald-300 font-bold mt-0.5">
                    {Math.round(p.download_kbps / 1024)}M / {Math.round(p.upload_kbps / 1024)}M
                  </div>
                </div>
                <div className="p-2.5 rounded-xl bg-slate-950/70 border border-slate-800/80">
                  <div className="text-slate-500">اعتبار / همزمان</div>
                  <div className="text-slate-200 font-bold mt-0.5">
                    {p.validity_days}d • {p.simultaneous_use}x
                  </div>
                </div>
              </div>
              <div className="flex flex-wrap gap-2 text-[11px]">
                {p.rules?.night_free_enabled && (
                  <span className="px-2 py-0.5 rounded-md bg-indigo-500/15 text-indigo-300 border border-indigo-500/30 flex items-center gap-1">
                    <Moon className="w-3 h-3" />
                    شبانه {p.rules.night_start_hour}:00 تا {p.rules.night_end_hour}:00 (ضریب {p.rules.night_multiplier})
                  </span>
                )}
                {p.rules?.fup_enabled && (
                  <span className="px-2 py-0.5 rounded-md bg-amber-500/15 text-amber-300 border border-amber-500/30 flex items-center gap-1">
                    <ShieldAlert className="w-3 h-3" />
                    FUP بعد از {formatBytes(p.rules.fup_threshold_bytes || 0)}
                  </span>
                )}
              </div>
            </div>
          ))}
        </div>
      </div>

      {/* User Groups */}
      <div className="space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-bold text-white flex items-center gap-2">
            <Layers className="w-5 h-5 text-violet-400" />
            گروه‌های کاربری (IBSng Groups)
          </h2>
          <button
            onClick={() => setShowGroupForm(!showGroupForm)}
            className="px-4 py-2 rounded-xl bg-violet-500 hover:bg-violet-400 text-white font-semibold text-sm flex items-center gap-1.5"
          >
            <Plus className="w-4 h-4" />
            گروه جدید
          </button>
        </div>

        {showGroupForm && (
          <form onSubmit={handleCreateGroup} className="p-4 rounded-2xl bg-slate-900/90 border border-slate-800 grid grid-cols-1 md:grid-cols-4 gap-3">
            <input required placeholder="نام گروه" value={gForm.name} onChange={(e) => setGForm({ ...gForm, name: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
            <select value={gForm.charge_plan_id} onChange={(e) => setGForm({ ...gForm, charge_plan_id: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm">
              <option value="">تعرفه پیش‌فرض</option>
              {plans.map((p) => (
                <option key={p.id} value={p.id}>{p.name}</option>
              ))}
            </select>
            <input placeholder="توضیحات" value={gForm.description} onChange={(e) => setGForm({ ...gForm, description: e.target.value })} className="rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
            <button type="submit" className="rounded-xl bg-violet-500 text-white font-semibold text-sm">ذخیره گروه</button>
          </form>
        )}

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          {groups.map((g) => (
            <div key={g.id} className="p-4 rounded-2xl bg-slate-900/75 border border-slate-800 space-y-2">
              <div className="flex items-center justify-between">
                <span className="font-bold text-white">{g.name}</span>
                <button
                  onClick={async () => {
                    await apiFetch(`/api/v1/groups/${g.id}`, token, { method: "DELETE" });
                    onRefresh();
                  }}
                  className="p-1 rounded-lg bg-rose-500/10 text-rose-300"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>
              <p className="text-xs text-slate-400">{g.description || "گروه استاندارد"}</p>
              <div className="flex flex-wrap gap-1 pt-1">
                {(g.allowed_protocols || []).map((proto) => (
                  <span key={proto} className="px-2 py-0.5 rounded bg-slate-950 border border-slate-800 text-[10px] font-mono text-cyan-300 uppercase">
                    {proto}
                  </span>
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
