"use client";

import React, { useState } from "react";
import { CalendarClock, Infinity as InfinityIcon, Layers, Plus, Trash2, Edit3, Gauge, Server } from "lucide-react";
import { apiFetch, formatBytes, formatTrafficMode, IPPool, UserGroup, XUIInbound, XUIPanel } from "@/lib/api";

interface Props {
  token: string;
  groups: UserGroup[];
  ipPools: IPPool[];
  xuiPanels?: XUIPanel[];
  onRefresh: () => void;
}

const PRESETS = [
  { label: "۱ ماهه نامحدود", name: "1-Month-Unlimited", dur: 1, unit: "months", mode: "unlimited", mGB: 0, tGB: 0, down: 20480, up: 10240, sim: 2, price: 120000 },
  { label: "۳ ماهه نامحدود", name: "3-Month-Unlimited", dur: 3, unit: "months", mode: "unlimited", mGB: 0, tGB: 0, down: 20480, up: 10240, sim: 2, price: 320000 },
  { label: "۶ ماهه نامحدود", name: "6-Month-Unlimited", dur: 6, unit: "months", mode: "unlimited", mGB: 0, tGB: 0, down: 30720, up: 15360, sim: 2, price: 590000 },
  { label: "۱۲ ماهه نامحدود", name: "12-Month-Unlimited", dur: 12, unit: "months", mode: "unlimited", mGB: 0, tGB: 0, down: 51200, up: 25600, sim: 3, price: 990000 },
  { label: "۳ ماهه ۵۰G ماهانه", name: "3-Month-50GB-Monthly", dur: 3, unit: "months", mode: "monthly", mGB: 50, tGB: 0, down: 20480, up: 10240, sim: 2, price: 260000 },
  { label: "۶ ماهه ۱۰۰G ماهانه", name: "6-Month-100GB-Monthly", dur: 6, unit: "months", mode: "monthly", mGB: 100, tGB: 0, down: 30720, up: 15360, sim: 2, price: 490000 },
  { label: "۱۲ ماهه ۱۰۰G ماهانه", name: "12-Month-100GB-Monthly", dur: 12, unit: "months", mode: "monthly", mGB: 100, tGB: 0, down: 51200, up: 25600, sim: 3, price: 890000 },
  { label: "۱ ماهه ۵۰G کل", name: "1-Month-50GB-Total", dur: 1, unit: "months", mode: "total", mGB: 0, tGB: 50, down: 20480, up: 10240, sim: 2, price: 95000 },
];

export function GroupsSection({ token, groups, ipPools, xuiPanels = [], onRefresh }: Props) {
  const [showForm, setShowForm] = useState(false);
  const [editID, setEditID] = useState<string | null>(null);
  const [filterMode, setFilterMode] = useState<string>("");
  const [err, setErr] = useState("");
  const [inbounds, setInbounds] = useState<XUIInbound[]>([]);

  const [form, setForm] = useState({
    name: "",
    duration_value: "1",
    duration_unit: "months",
    expire_mode: "first_login",
    traffic_mode: "unlimited",
    monthly_gb: "50",
    total_gb: "0",
    download_kbps: "20480",
    upload_kbps: "10240",
    simultaneous_use: "2",
    ip_pool_id: "",
    xui_panel_id: "",
    xui_inbound_id: "0",
    price: "120000",
    description: "",
  });

  async function selectXUIPanel(pid: string) {
    setForm((f) => ({ ...f, xui_panel_id: pid, xui_inbound_id: "0" }));
    setInbounds([]);
    if (!pid) return;
    try {
      const list = await apiFetch<XUIInbound[]>(`/api/v1/xui-panels/${pid}/inbounds`, token);
      setInbounds(list || []);
      if (list && list.length > 0) {
        setForm((f) => ({ ...f, xui_inbound_id: String(list[0].id) }));
      }
    } catch {
      setInbounds([]);
    }
  }

  function applyPreset(p: (typeof PRESETS)[number]) {
    setEditID(null);
    setForm({
      name: p.name,
      duration_value: String(p.dur),
      duration_unit: p.unit,
      expire_mode: "first_login",
      traffic_mode: p.mode,
      monthly_gb: String(p.mGB),
      total_gb: String(p.tGB),
      download_kbps: String(p.down),
      upload_kbps: String(p.up),
      simultaneous_use: String(p.sim),
      ip_pool_id: ipPools[0]?.id || "",
      xui_panel_id: "",
      xui_inbound_id: "0",
      price: String(p.price),
      description: `قالب آماده ${p.label}`,
    });
    setShowForm(true);
  }

  function startEdit(g: UserGroup) {
    setEditID(g.id);
    setForm({
      name: g.name,
      duration_value: String(g.duration_value || 1),
      duration_unit: g.duration_unit || "months",
      expire_mode: g.expire_mode || "first_login",
      traffic_mode: g.traffic_mode || "unlimited",
      monthly_gb: String(Math.round((g.monthly_traffic_bytes || 0) / 1024 ** 3)),
      total_gb: String(Math.round((g.total_traffic_bytes || 0) / 1024 ** 3)),
      download_kbps: String(g.download_kbps || 0),
      upload_kbps: String(g.upload_kbps || 0),
      simultaneous_use: String(g.simultaneous_use ?? 1),
      ip_pool_id: g.ip_pool_id || "",
      xui_panel_id: g.xui_panel_id || "",
      xui_inbound_id: String(g.xui_inbound_id || 0),
      price: String(g.price || 0),
      description: g.description || "",
    });
    if (g.xui_panel_id) {
      apiFetch<XUIInbound[]>(`/api/v1/xui-panels/${g.xui_panel_id}/inbounds`, token)
        .then((l) => setInbounds(l || []))
        .catch(() => setInbounds([]));
    }
    setShowForm(true);
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    const payload = {
      name: form.name,
      duration_value: parseInt(form.duration_value, 10) || 1,
      duration_unit: form.duration_unit,
      expire_mode: form.expire_mode,
      traffic_mode: form.traffic_mode,
      monthly_traffic_bytes: Math.round((parseFloat(form.monthly_gb) || 0) * 1024 ** 3),
      total_traffic_bytes: Math.round((parseFloat(form.total_gb) || 0) * 1024 ** 3),
      download_kbps: parseInt(form.download_kbps, 10) || 0,
      upload_kbps: parseInt(form.upload_kbps, 10) || 0,
      simultaneous_use: parseInt(form.simultaneous_use, 10) || 1,
      ip_pool_id: form.ip_pool_id || null,
      xui_panel_id: form.xui_panel_id || null,
      xui_inbound_id: parseInt(form.xui_inbound_id, 10) || 0,
      price: parseFloat(form.price) || 0,
      interim_interval_sec: 60,
      allowed_protocols: ["l2tp", "pptp", "sstp", "openvpn", "ocserv", "wireguard", "pppoe"],
      description: form.description,
    };
    try {
      if (editID) {
        await apiFetch(`/api/v1/groups/${editID}`, token, { method: "PUT", body: JSON.stringify(payload) });
      } else {
        await apiFetch("/api/v1/groups", token, { method: "POST", body: JSON.stringify(payload) });
      }
      setShowForm(false);
      setEditID(null);
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ذخیره گروه");
    }
  }

  const visible = groups.filter((g) => !filterMode || g.traffic_mode === filterMode);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-bold text-white flex items-center gap-2">
            <Layers className="w-5 h-5 text-cyan-400" />
            گروه‌بندی کامل IBSng (1، 3، 6، 12 ماهه • نامحدود • ترافیک ماهانه • حجم کل)
          </h2>
          <p className="text-xs text-slate-400 mt-0.5">
            هر کاربر با عضویت در یک گروه، مدت اعتبار، نوع ترافیک (نامحدود یا ریست خودکار ماهانه)، سرعت و Multi-Login را به صورت خودکار به ارث می‌برد.
          </p>
        </div>
        <button
          onClick={() => {
            setEditID(null);
            setShowForm(!showForm);
          }}
          className="px-4 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-bold text-sm flex items-center gap-1.5"
        >
          <Plus className="w-4 h-4" />
          افزودن گروه جدید
        </button>
      </div>

      {/* 1-click IBSng Presets */}
      <div className="p-4 rounded-2xl bg-slate-900/60 border border-slate-800 space-y-2">
        <div className="text-xs font-semibold text-slate-400">قالب‌های سریع ساخت گروه (کلیک برای پر کردن خودکار فرم):</div>
        <div className="flex flex-wrap gap-2">
          {PRESETS.map((p) => (
            <button
              key={p.name}
              onClick={() => applyPreset(p)}
              className="px-3 py-1.5 rounded-lg bg-slate-950 hover:bg-cyan-500/15 border border-slate-800 hover:border-cyan-500/40 text-xs text-slate-200 transition"
            >
              + {p.label}
            </button>
          ))}
        </div>
      </div>

      {err && <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-sm">{err}</div>}

      {showForm && (
        <form onSubmit={handleSave} className="p-5 rounded-2xl bg-slate-900/90 border border-cyan-500/30 grid grid-cols-1 md:grid-cols-4 gap-3">
          <h3 className="md:col-span-4 font-bold text-cyan-300 text-sm">
            {editID ? "ویرایش تنظیمات گروه" : "تعریف گروه جدید (IBSng Group Attributes)"}
          </h3>
          <div>
            <label className="text-[11px] text-slate-400">نام گروه</label>
            <input required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="مثلاً 6-Month-100GB-Monthly" className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          </div>
          <div>
            <label className="text-[11px] text-slate-400">مدت اعتبار (1 / 3 / 6 / 12)</label>
            <div className="flex gap-1.5 mt-1">
              <input type="number" min={1} value={form.duration_value} onChange={(e) => setForm({ ...form, duration_value: e.target.value })} className="w-20 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
              <select value={form.duration_unit} onChange={(e) => setForm({ ...form, duration_unit: e.target.value })} className="flex-1 rounded-xl bg-slate-950 border border-slate-800 px-2 py-2 text-sm">
                <option value="months">ماه (Months)</option>
                <option value="days">روز (Days)</option>
                <option value="hours">ساعت (Hours)</option>
                <option value="years">سال (Years)</option>
                <option value="unlimited">نامحدود زمانی</option>
              </select>
            </div>
          </div>
          <div>
            <label className="text-[11px] text-slate-400">حالت محاسبه ترافیک</label>
            <select value={form.traffic_mode} onChange={(e) => setForm({ ...form, traffic_mode: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm">
              <option value="unlimited">نامحدود (Unlimited Traffic)</option>
              <option value="monthly">ترافیک ماهانه (ریست خودکار هر ماه)</option>
              <option value="total">ترافیک کل (حجم ثابت)</option>
              <option value="monthly_and_total">ترکیبی (سقف ماهانه + سقف کل)</option>
            </select>
          </div>
          <div>
            <label className="text-[11px] text-slate-400">شروع انقضا</label>
            <select value={form.expire_mode} onChange={(e) => setForm({ ...form, expire_mode: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm">
              <option value="first_login">از اولین اتصال (First Login)</option>
              <option value="never">بدون انقضای زمانی</option>
            </select>
          </div>

          {(form.traffic_mode === "monthly" || form.traffic_mode === "monthly_and_total") && (
            <div>
              <label className="text-[11px] text-emerald-400">سقف ترافیک ماهانه (GB)</label>
              <input type="number" value={form.monthly_gb} onChange={(e) => setForm({ ...form, monthly_gb: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-emerald-500/40 px-3 py-2 text-sm font-mono" />
            </div>
          )}
          {(form.traffic_mode === "total" || form.traffic_mode === "monthly_and_total") && (
            <div>
              <label className="text-[11px] text-cyan-400">سقف ترافیک کل (GB)</label>
              <input type="number" value={form.total_gb} onChange={(e) => setForm({ ...form, total_gb: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-cyan-500/40 px-3 py-2 text-sm font-mono" />
            </div>
          )}

          <div>
            <label className="text-[11px] text-slate-400">سرعت دانلود (Kbps - صفر=آزاد)</label>
            <input type="number" value={form.download_kbps} onChange={(e) => setForm({ ...form, download_kbps: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          </div>
          <div>
            <label className="text-[11px] text-slate-400">سرعت آپلود (Kbps)</label>
            <input type="number" value={form.upload_kbps} onChange={(e) => setForm({ ...form, upload_kbps: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          </div>
          <div>
            <label className="text-[11px] text-slate-400">کاربر همزمان (Multi-Login)</label>
            <input type="number" min={1} value={form.simultaneous_use} onChange={(e) => setForm({ ...form, simultaneous_use: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          </div>
          <div>
            <label className="text-[11px] text-slate-400">IP Pool</label>
            <select value={form.ip_pool_id} onChange={(e) => setForm({ ...form, ip_pool_id: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm">
              <option value="">پیش‌فرض RAS</option>
              {ipPools.map((p) => (
                <option key={p.id} value={p.id}>{p.name}</option>
              ))}
            </select>
          </div>
          <div>
            <label className="text-[11px] text-slate-400">قیمت (تومان)</label>
            <input type="number" value={form.price} onChange={(e) => setForm({ ...form, price: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono" />
          </div>
          <div>
            <label className="text-[11px] text-cyan-400 flex items-center gap-1"><Server className="w-3 h-3" /> پنل سنایی 3X-UI (اختیاری)</label>
            <select value={form.xui_panel_id} onChange={(e) => selectXUIPanel(e.target.value)} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm">
              <option value="">فقط RADIUS / بدون 3X-UI</option>
              {xuiPanels.map((p) => (
                <option key={p.id} value={p.id}>{p.name}</option>
              ))}
            </select>
          </div>
          {form.xui_panel_id && (
            <div>
              <label className="text-[11px] text-cyan-400">Inbound پنل 3X-UI</label>
              <select value={form.xui_inbound_id} onChange={(e) => setForm({ ...form, xui_inbound_id: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-cyan-500/40 px-3 py-2 text-sm">
                <option value="0">انتخاب Inbound...</option>
                {inbounds.map((inb) => (
                  <option key={inb.id} value={inb.id}>#{inb.id} {inb.remark} ({inb.protocol}:{inb.port})</option>
                ))}
              </select>
            </div>
          )}
          <div className="md:col-span-2">
            <label className="text-[11px] text-slate-400">توضیحات</label>
            <input value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm" />
          </div>

          <div className="md:col-span-4 flex justify-end gap-2 pt-2">
            <button type="button" onClick={() => setShowForm(false)} className="px-4 py-2 rounded-xl bg-slate-800 text-sm">انصراف</button>
            <button type="submit" className="px-6 py-2 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm">ذخیره گروه</button>
          </div>
        </form>
      )}

      {/* Filter pills */}
      <div className="flex flex-wrap gap-2">
        {[
          ["", `همه گروه‌ها (${groups.length})`],
          ["unlimited", "گروه‌های نامحدود (Unlimited)"],
          ["monthly", "گروه‌های ترافیک ماهانه (Monthly)"],
          ["total", "گروه‌های حجم کل (Total)"],
        ].map(([k, lbl]) => (
          <button
            key={k}
            onClick={() => setFilterMode(k)}
            className={`px-3 py-1.5 rounded-xl text-xs font-medium ${
              filterMode === k ? "bg-cyan-500/20 text-cyan-300 border border-cyan-500/40" : "bg-slate-900 text-slate-400 border border-slate-800"
            }`}
          >
            {lbl}
          </button>
        ))}
      </div>

      {/* Group Cards Grid */}
      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {visible.map((g) => (
          <div key={g.id} className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 flex flex-col justify-between gap-3 hover:border-slate-700 transition">
            <div className="flex items-start justify-between gap-2">
              <div>
                <h3 className="font-bold font-mono text-white text-base">{g.name}</h3>
                <p className="text-xs text-slate-400 mt-0.5">{g.description || formatTrafficMode(g.traffic_mode)}</p>
              </div>
              <div className="flex gap-1">
                <button onClick={() => startEdit(g)} className="p-1.5 rounded-lg bg-slate-800 hover:bg-cyan-500/20 text-cyan-300">
                  <Edit3 className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={async () => {
                    if (!confirm(`گروه ${g.name} حذف شود؟`)) return;
                    await apiFetch(`/api/v1/groups/${g.id}`, token, { method: "DELETE" });
                    onRefresh();
                  }}
                  className="p-1.5 rounded-lg bg-rose-500/10 hover:bg-rose-500/20 text-rose-300"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-2 text-xs font-mono">
              <div className="p-2.5 rounded-xl bg-slate-950 border border-slate-800/80">
                <div className="text-[10px] text-slate-500 flex items-center gap-1"><CalendarClock className="w-3 h-3" /> مدت</div>
                <div className="text-cyan-300 font-bold mt-0.5">
                  {g.duration_unit === "unlimited" ? "نامحدود" : `${g.duration_value} ${g.duration_unit}`}
                </div>
              </div>
              <div className="p-2.5 rounded-xl bg-slate-950 border border-slate-800/80">
                <div className="text-[10px] text-slate-500 flex items-center gap-1"><InfinityIcon className="w-3 h-3" /> ترافیک</div>
                <div className="text-emerald-300 font-bold mt-0.5">
                  {g.traffic_mode === "unlimited"
                    ? "نامحدود"
                    : g.traffic_mode === "monthly"
                    ? `${formatBytes(g.monthly_traffic_bytes)}/m`
                    : formatBytes(g.total_traffic_bytes)}
                </div>
              </div>
              <div className="p-2.5 rounded-xl bg-slate-950 border border-slate-800/80">
                <div className="text-[10px] text-slate-500 flex items-center gap-1"><Gauge className="w-3 h-3" /> سرعت</div>
                <div className="text-amber-300 font-bold mt-0.5">
                  {g.download_kbps > 0 ? `${Math.round(g.download_kbps / 1024)}M` : "آزاد"} • {g.simultaneous_use ?? 1}x
                </div>
              </div>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
