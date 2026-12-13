"use client";

import React, { useState } from "react";
import { Plus, Radio, Router, ShieldCheck, Trash2, BookOpen, Edit3 } from "lucide-react";
import { apiFetch, RASDevice, VSADef } from "@/lib/api";

interface Props {
  token: string;
  rasList: RASDevice[];
  vendors: string[];
  dictionaries: { builtin: VSADef[]; custom: VSADef[] };
  onRefresh: () => void;
}

const EMPTY_FORM = {
  name: "",
  ip_address: "",
  nas_identifier: "",
  vendor: "mikrotik",
  radius_secret: "",
  coa_port: "3799",
  coa_enabled: true,
  api_host: "",
  api_port: "8728",
  api_use_tls: false,
  api_username: "",
  api_password: "",
  description: "",
  is_active: true,
};

export function RASTab({ token, rasList, vendors, dictionaries, onRefresh }: Props) {
  const [showForm, setShowForm] = useState(false);
  const [editID, setEditID] = useState<string | null>(null);
  const [showAddVSA, setShowAddVSA] = useState(false);
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [testMsg, setTestMsg] = useState<{ id: string; ok: boolean; text: string } | null>(null);

  const [form, setForm] = useState(EMPTY_FORM);

  const [vsaForm, setVsaForm] = useState({
    vendor_name: "",
    vendor_id: "",
    attr_name: "",
    attr_id: "",
    data_type: "string",
    description: "",
  });

  function startAdd() {
    setEditID(null);
    setForm(EMPTY_FORM);
    setErr("");
    setShowForm(true);
  }

  function startEdit(r: RASDevice) {
    setEditID(r.id);
    setForm({
      name: r.name || "",
      ip_address: r.ip_address || "",
      nas_identifier: r.nas_identifier || "",
      vendor: r.vendor || "mikrotik",
      radius_secret: "",
      coa_port: String(r.coa_port || 3799),
      coa_enabled: r.coa_enabled ?? true,
      api_host: r.api_host || "",
      api_port: String(r.api_port || 8728),
      api_use_tls: r.api_use_tls ?? false,
      api_username: r.api_username || "",
      api_password: "",
      description: r.description || "",
      is_active: r.is_active ?? true,
    });
    setErr("");
    setMsg("");
    setShowForm(true);
  }

  async function handleSaveRAS(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      const payload = {
        ...form,
        coa_port: parseInt(form.coa_port, 10) || 3799,
        api_port: parseInt(form.api_port, 10) || 8728,
      };
      if (editID) {
        await apiFetch(`/api/v1/ras/${editID}`, token, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
        setMsg(`تنظیمات RAS «${form.name}» با موفقیت ویرایش و ذخیره شد.`);
      } else {
        await apiFetch("/api/v1/ras", token, {
          method: "POST",
          body: JSON.stringify(payload),
        });
        setMsg(`RAS جدید «${form.name}» با موفقیت ثبت شد.`);
      }
      setShowForm(false);
      setEditID(null);
      setForm(EMPTY_FORM);
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ذخیره RAS");
    }
  }

  async function handleTest(r: RASDevice) {
    setTestMsg({ id: r.id, ok: true, text: "در حال تست ارتباط..." });
    try {
      const res = await apiFetch<{ ok: boolean; message: string }>(
        `/api/v1/ras/${r.id}/test`,
        token,
        { method: "POST" }
      );
      setTestMsg({ id: r.id, ok: res.ok, text: res.message });
    } catch (err: unknown) {
      setTestMsg({
        id: r.id,
        ok: false,
        text: err instanceof Error ? err.message : "خطا در تست",
      });
    }
  }

  async function handleAddVSA(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    try {
      await apiFetch("/api/v1/dictionaries", token, {
        method: "POST",
        body: JSON.stringify({
          vendor_name: vsaForm.vendor_name,
          vendor_id: parseInt(vsaForm.vendor_id, 10),
          attr_name: vsaForm.attr_name,
          attr_id: parseInt(vsaForm.attr_id, 10),
          data_type: vsaForm.data_type,
          description: vsaForm.description,
        }),
      });
      setShowAddVSA(false);
      setVsaForm({ vendor_name: "", vendor_id: "", attr_name: "", attr_id: "", data_type: "string", description: "" });
      onRefresh();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ثبت VSA");
    }
  }

  return (
    <div className="space-y-6">
      {/* RAS Section */}
      <div className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-lg font-bold text-white flex items-center gap-2">
              <Router className="w-5 h-5 text-cyan-400" />
              مدیریت تمام RAS / NASها (Universal RAS)
            </h2>
            <p className="text-xs text-slate-400 mt-0.5">
              پشتیبانی بومی از MikroTik (RADIUS + CoA + RouterOS API)، Cisco، Huawei، Juniper، accel-ppp، OpenVPN، Ocserv، WireGuard و هر NAS استاندارد
            </p>
          </div>
          <button
            onClick={() => (showForm && !editID ? setShowForm(false) : startAdd())}
            className="px-4 py-2.5 rounded-xl bg-cyan-500 hover:bg-cyan-400 text-slate-950 font-semibold text-sm flex items-center gap-1.5"
          >
            <Plus className="w-4 h-4" />
            افزودن RAS جدید
          </button>
        </div>

        {msg && <div className="p-3 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs">{msg}</div>}
        {err && <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs">{err}</div>}

        {showForm && (
          <form
            onSubmit={handleSaveRAS}
            className="p-5 rounded-2xl bg-slate-900/90 border border-cyan-500/40 grid grid-cols-1 md:grid-cols-3 gap-3"
          >
            <div className="md:col-span-3 flex items-center justify-between border-b border-slate-800 pb-2">
              <h3 className="font-bold text-cyan-300 text-sm">
                {editID ? `✏️ ویرایش تنظیمات RAS (${form.name})` : "➕ افزودن RAS / NAS جدید"}
              </h3>
              <label className="flex items-center gap-2 text-xs text-slate-300 cursor-pointer">
                <input
                  type="checkbox"
                  checked={form.is_active}
                  onChange={(e) => setForm({ ...form, is_active: e.target.checked })}
                />
                فعال (Active)
              </label>
            </div>

            <div>
              <label className="text-[11px] text-slate-400">نام روتر</label>
              <input
                required
                placeholder="مثلاً Hub-Sib"
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">IP آدرس RAS</label>
              <input
                required
                placeholder="IP آدرس RAS (یا 0.0.0.0 برای همه)"
                value={form.ip_address}
                onChange={(e) => setForm({ ...form, ip_address: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono dir-ltr text-left"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">درایور وندور</label>
              <select
                value={form.vendor}
                onChange={(e) => setForm({ ...form, vendor: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
              >
                {(vendors.length ? vendors : ["mikrotik", "cisco", "huawei", "juniper", "accel_ppp", "openvpn", "ocserv", "wireguard", "generic"]).map(
                  (v) => (
                    <option key={v} value={v}>
                      درایور: {v.toUpperCase()}
                    </option>
                  )
                )}
              </select>
            </div>

            <div>
              <label className="text-[11px] text-slate-400">
                RADIUS Shared Secret {editID && <span className="text-amber-300">(خالی = بدون تغییر)</span>}
              </label>
              <input
                required={!editID}
                placeholder={editID ? "برای تغییر Secret مقدار جدید وارد کنید" : "RADIUS Shared Secret"}
                value={form.radius_secret}
                onChange={(e) => setForm({ ...form, radius_secret: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono dir-ltr text-left"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">NAS-Identifier (مثلاً Identity میکروتیک)</label>
              <input
                placeholder="مثلاً Hub-Sib"
                value={form.nas_identifier}
                onChange={(e) => setForm({ ...form, nas_identifier: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">پورت CoA / PoD و فعال‌سازی</label>
              <div className="flex items-center gap-2 mt-1">
                <input
                  type="number"
                  placeholder="3799"
                  value={form.coa_port}
                  onChange={(e) => setForm({ ...form, coa_port: e.target.value })}
                  className="w-28 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono"
                />
                <label className="flex items-center gap-1.5 text-xs text-slate-300 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={form.coa_enabled}
                    onChange={(e) => setForm({ ...form, coa_enabled: e.target.checked })}
                  />
                  CoA / Kick فعال
                </label>
              </div>
            </div>

            <div>
              <label className="text-[11px] text-slate-400">RouterOS API Host (اختیاری - خالی = IP روتر)</label>
              <input
                placeholder="خالی = همان IP آدرس RAS"
                value={form.api_host}
                onChange={(e) => setForm({ ...form, api_host: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono dir-ltr text-left"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">RouterOS API User</label>
              <input
                placeholder="نام کاربری API میکروتیک"
                value={form.api_username}
                onChange={(e) => setForm({ ...form, api_username: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">
                RouterOS API Password {editID && <span className="text-amber-300">(خالی = بدون تغییر)</span>}
              </label>
              <input
                type="password"
                placeholder={editID ? "خالی بگذارید تا حفظ شود" : "رمز API"}
                value={form.api_password}
                onChange={(e) => setForm({ ...form, api_password: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
              />
            </div>

            <div>
              <label className="text-[11px] text-slate-400">پورت API و TLS</label>
              <div className="flex items-center gap-2 mt-1">
                <input
                  type="number"
                  placeholder="8728"
                  value={form.api_port}
                  onChange={(e) => setForm({ ...form, api_port: e.target.value })}
                  className="w-28 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm font-mono"
                />
                <label className="flex items-center gap-1.5 text-xs text-slate-300 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={form.api_use_tls}
                    onChange={(e) => setForm({ ...form, api_use_tls: e.target.checked })}
                  />
                  API-SSL (TLS)
                </label>
              </div>
            </div>
            <div className="md:col-span-2">
              <label className="text-[11px] text-slate-400">توضیحات</label>
              <input
                placeholder="توضیحات اختیاری..."
                value={form.description}
                onChange={(e) => setForm({ ...form, description: e.target.value })}
                className="w-full mt-1 rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-sm"
              />
            </div>

            <div className="md:col-span-3 flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => {
                  setShowForm(false);
                  setEditID(null);
                }}
                className="px-4 py-2 rounded-xl bg-slate-800 text-sm"
              >
                انصراف
              </button>
              <button type="submit" className="px-5 py-2 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm">
                {editID ? "ذخیره تغییرات RAS" : "ثبت RAS"}
              </button>
            </div>
          </form>
        )}

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {rasList.map((r) => (
            <div
              key={r.id}
              className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 flex flex-col justify-between gap-3"
            >
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-bold text-white">{r.name}</span>
                    <span className="px-2 py-0.5 rounded-md bg-cyan-500/15 text-cyan-300 text-xs font-mono uppercase border border-cyan-500/30">
                      {r.vendor}
                    </span>
                    {!r.is_active && (
                      <span className="px-2 py-0.5 rounded-md bg-rose-500/15 text-rose-300 text-[10px]">غیرفعال</span>
                    )}
                  </div>
                  <div className="text-xs font-mono text-slate-400 mt-1">
                    IP: {r.ip_address} {r.nas_identifier ? `• NAS-ID: ${r.nas_identifier}` : ""} • CoA:{r.coa_port} {r.coa_enabled ? "✓" : "✗"} • API:{r.api_port}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <button
                    onClick={() => handleTest(r)}
                    className="px-2.5 py-1.5 rounded-lg bg-emerald-500/10 hover:bg-emerald-500/20 text-emerald-300 text-xs flex items-center gap-1"
                  >
                    <Radio className="w-3.5 h-3.5" />
                    تست
                  </button>
                  <button
                    onClick={() => startEdit(r)}
                    title="ویرایش RAS"
                    className="px-2.5 py-1.5 rounded-lg bg-cyan-500/10 hover:bg-cyan-500/20 text-cyan-300 text-xs flex items-center gap-1"
                  >
                    <Edit3 className="w-3.5 h-3.5" />
                    ویرایش
                  </button>
                  <button
                    onClick={async () => {
                      if (!confirm(`RAS ${r.name} حذف شود؟`)) return;
                      await apiFetch(`/api/v1/ras/${r.id}`, token, { method: "DELETE" });
                      onRefresh();
                    }}
                    title="حذف RAS"
                    className="p-1.5 rounded-lg bg-rose-500/10 hover:bg-rose-500/20 text-rose-300"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>
              {r.description && <p className="text-xs text-slate-400">{r.description}</p>}
              {testMsg && testMsg.id === r.id && (
                <div
                  className={`p-2.5 rounded-xl text-xs ${
                    testMsg.ok
                      ? "bg-emerald-500/10 text-emerald-300 border border-emerald-500/20"
                      : "bg-rose-500/10 text-rose-300 border border-rose-500/20"
                  }`}
                >
                  {testMsg.text}
                </div>
              )}
            </div>
          ))}
        </div>
      </div>

      {/* Dynamic VSA Dictionary Manager */}
      <div className="p-5 rounded-2xl bg-slate-900/70 border border-slate-800 space-y-4">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="font-bold text-white flex items-center gap-2">
              <BookOpen className="w-4 h-4 text-violet-400" />
              موتور دیکشنری VSA (پشتیبانی داینامیک از تمام وندورها)
            </h3>
            <p className="text-xs text-slate-400">
              {dictionaries.builtin.length} ویژگی پیش‌فرض (MikroTik، Microsoft MPPE، Cisco، Huawei، Juniper، WISPr، ChilliSpot، accel-ppp) + ویژگی‌های سفارشی شما
            </p>
          </div>
          <button
            onClick={() => setShowAddVSA(!showAddVSA)}
            className="px-3.5 py-2 rounded-xl bg-violet-500/20 hover:bg-violet-500/30 text-violet-200 border border-violet-500/30 text-xs font-semibold flex items-center gap-1"
          >
            <Plus className="w-3.5 h-3.5" />
            تعریف VSA سفارشی
          </button>
        </div>

        {showAddVSA && (
          <form onSubmit={handleAddVSA} className="grid grid-cols-1 md:grid-cols-6 gap-2 pt-2">
            <input
              required
              placeholder="نام وندور (Fortinet)"
              value={vsaForm.vendor_name}
              onChange={(e) => setVsaForm({ ...vsaForm, vendor_name: e.target.value })}
              className="rounded-lg bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            />
            <input
              required
              type="number"
              placeholder="Vendor ID (12356)"
              value={vsaForm.vendor_id}
              onChange={(e) => setVsaForm({ ...vsaForm, vendor_id: e.target.value })}
              className="rounded-lg bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono"
            />
            <input
              required
              placeholder="Attr Name"
              value={vsaForm.attr_name}
              onChange={(e) => setVsaForm({ ...vsaForm, attr_name: e.target.value })}
              className="rounded-lg bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono"
            />
            <input
              required
              type="number"
              placeholder="Attr ID"
              value={vsaForm.attr_id}
              onChange={(e) => setVsaForm({ ...vsaForm, attr_id: e.target.value })}
              className="rounded-lg bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono"
            />
            <select
              value={vsaForm.data_type}
              onChange={(e) => setVsaForm({ ...vsaForm, data_type: e.target.value })}
              className="rounded-lg bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            >
              <option value="string">string</option>
              <option value="integer">integer</option>
              <option value="ipaddr">ipaddr</option>
              <option value="octets">octets</option>
            </select>
            <button type="submit" className="rounded-lg bg-violet-500 text-white font-semibold text-xs">
              ثبت VSA
            </button>
          </form>
        )}

        <div className="flex flex-wrap gap-2 max-h-40 overflow-y-auto pt-1">
          {dictionaries.builtin.slice(0, 24).map((v) => (
            <span
              key={`${v.vendor_id}-${v.attr_id}`}
              className="px-2.5 py-1 rounded-lg bg-slate-950 border border-slate-800 text-[11px] font-mono text-slate-300 flex items-center gap-1"
            >
              <ShieldCheck className="w-3 h-3 text-cyan-400" />
              {v.attr_name} <span className="text-slate-500">({v.vendor_id}:{v.attr_id})</span>
            </span>
          ))}
        </div>
      </div>
    </div>
  );
}
