"use client";

import React, { useCallback, useEffect, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  CreditCard,
  Coins,
  FileCode2,
  Plus,
  Power,
  RefreshCw,
  Save,
  Smartphone,
  Trash2,
  Upload,
  UserPlus,
} from "lucide-react";
import { apiFetch, UserGroup } from "@/lib/api";

interface SibVPNSettings {
  enabled: boolean;
  public_api_url: string;
  allow_registration: boolean;
  trial_enabled: boolean;
  trial_group_id: string;
  card_number: string;
  card_holder: string;
  support_telegram: string;
  usd_rate_toman: number;
  nowpayments_enabled: boolean;
  nowpayments_api_key?: string;
  nowpayments_ipn_secret?: string;
  nowpayments_sandbox: boolean;
  nowpayments_base_url: string;
  crypto_proxy_url: string;
  coinpayments_enabled: boolean;
  coinpayments_public_key?: string;
  coinpayments_private_key?: string;
  coinpayments_merchant_id: string;
  coinpayments_ipn_secret?: string;
  coinpayments_currency: string;
}

interface SibVPNOrder {
  id: string;
  username: string;
  group_id: string;
  group_name: string;
  amount_toman: number;
  amount_usd: number;
  provider: string;
  external_id: string;
  status: string;
  created_at: string;
  paid_at?: string;
}

interface OvpnProfile {
  id: string;
  name: string;
  location: string;
  host: string;
  port: number;
  transport: string;
  config_text: string;
  is_active: boolean;
  created_at: string;
}

export function SibVPNTab({ token, groups }: { token: string; groups: UserGroup[] }) {
  const [cfg, setCfg] = useState<SibVPNSettings>({
    enabled: false,
    public_api_url: "",
    allow_registration: true,
    trial_enabled: false,
    trial_group_id: "",
    card_number: "",
    card_holder: "",
    support_telegram: "",
    usd_rate_toman: 65000,
    nowpayments_enabled: false,
    nowpayments_api_key: "",
    nowpayments_ipn_secret: "",
    nowpayments_sandbox: false,
    nowpayments_base_url: "",
    crypto_proxy_url: "",
    coinpayments_enabled: false,
    coinpayments_public_key: "",
    coinpayments_private_key: "",
    coinpayments_merchant_id: "",
    coinpayments_ipn_secret: "",
    coinpayments_currency: "USDT.TRC20",
  });
  const [secrets, setSecrets] = useState<Record<string, boolean>>({});
  const [orders, setOrders] = useState<SibVPNOrder[]>([]);
  const [ovpnList, setOvpnList] = useState<OvpnProfile[]>([]);
  const [ovpnName, setOvpnName] = useState("");
  const [ovpnLocation, setOvpnLocation] = useState("");
  const [ovpnText, setOvpnText] = useState("");
  const [ovpnBusy, setOvpnBusy] = useState(false);
  const [busy, setBusy] = useState(false);
  const [testingProvider, setTestingProvider] = useState<string | null>(null);
  const [showWorkerSnippet, setShowWorkerSnippet] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const load = useCallback(async () => {
    try {
      const [res, ord, ovpns] = await Promise.all([
        apiFetch<{ settings: SibVPNSettings; secrets_configured: Record<string, boolean> }>(
          "/api/v1/sibvpn/admin/settings",
          token
        ),
        apiFetch<SibVPNOrder[]>("/api/v1/sibvpn/admin/orders?limit=50", token).catch(() => []),
        apiFetch<OvpnProfile[]>("/api/v1/sibvpn/admin/ovpn", token).catch(() => []),
      ]);
      if (res.settings) {
        setCfg((prev) => ({
          ...prev,
          ...res.settings,
          nowpayments_api_key: "",
          nowpayments_ipn_secret: "",
          coinpayments_public_key: "",
          coinpayments_private_key: "",
          coinpayments_ipn_secret: "",
        }));
      }
      if (res.secrets_configured) setSecrets(res.secrets_configured);
      setOrders(ord || []);
      setOvpnList(ovpns || []);
    } catch {
      // ignore
    }
  }, [token]);

  async function handleOvpnFilePick(e: React.ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0];
    if (!f) return;
    const text = await f.text();
    setOvpnText(text);
    if (!ovpnName.trim()) {
      setOvpnName(f.name.replace(/\.ovpn$/i, ""));
    }
    e.target.value = "";
  }

  async function handleAddOvpn() {
    if (!ovpnText.trim()) {
      setMsg({ ok: false, text: "لطفاً فایل .ovpn را انتخاب یا متن کانفیگ را وارد کنید." });
      return;
    }
    setOvpnBusy(true);
    setMsg(null);
    try {
      await apiFetch("/api/v1/sibvpn/admin/ovpn", token, {
        method: "POST",
        body: JSON.stringify({
          name: ovpnName.trim(),
          location: ovpnLocation.trim(),
          config_text: ovpnText,
        }),
      });
      setOvpnName("");
      setOvpnLocation("");
      setOvpnText("");
      setMsg({ ok: true, text: "فایل سرور OpenVPN با موفقیت اضافه شد و در اپ SibVPN فعال است." });
      await load();
    } catch (err: unknown) {
      setMsg({ ok: false, text: err instanceof Error ? err.message : "خطا در افزودن فایل OpenVPN" });
    } finally {
      setOvpnBusy(false);
    }
  }

  async function handleToggleOvpn(p: OvpnProfile) {
    try {
      await apiFetch(`/api/v1/sibvpn/admin/ovpn/${p.id}/toggle`, token, {
        method: "PUT",
        body: JSON.stringify({ is_active: !p.is_active }),
      });
      await load();
    } catch {
      // ignore
    }
  }

  async function handleDeleteOvpn(id: string) {
    try {
      await apiFetch(`/api/v1/sibvpn/admin/ovpn/${id}`, token, { method: "DELETE" });
      await load();
    } catch {
      // ignore
    }
  }

  useEffect(() => {
    load();
  }, [load]);

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; message: string }>(
        "/api/v1/sibvpn/admin/settings",
        token,
        {
          method: "PUT",
          body: JSON.stringify(cfg),
        }
      );
      setMsg({ ok: true, text: res.message || "تنظیمات SibVPN با موفقیت ذخیره شد." });
      await load();
    } catch (err: unknown) {
      setMsg({ ok: false, text: err instanceof Error ? err.message : "خطا در ذخیره تنظیمات" });
    } finally {
      setBusy(false);
    }
  }

  async function handleOrderAction(orderId: string, action: "approve" | "reject", groupId?: string) {
    setMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; message: string }>(
        `/api/v1/sibvpn/admin/orders/${orderId}/${action}`,
        token,
        {
          method: "POST",
          body: JSON.stringify(groupId ? { group_id: groupId } : {}),
        }
      );
      setMsg({ ok: true, text: res.message || "عملیات انجام شد." });
      await load();
    } catch (err: unknown) {
      setMsg({ ok: false, text: err instanceof Error ? err.message : "خطا در انجام عملیات روی سفارش" });
    }
  }

  async function handleTestCrypto(provider: "nowpayments" | "coinpayments") {
    setTestingProvider(provider);
    setMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; message: string }>(
        "/api/v1/sibvpn/admin/test-crypto",
        token,
        {
          method: "POST",
          body: JSON.stringify({
            provider,
            nowpayments_base_url: cfg.nowpayments_base_url,
            nowpayments_api_key: cfg.nowpayments_api_key,
            nowpayments_sandbox: cfg.nowpayments_sandbox,
            crypto_proxy_url: cfg.crypto_proxy_url,
          }),
        }
      );
      setMsg({ ok: true, text: res.message || "اتصال درگاه موفق بود." });
    } catch (err: unknown) {
      setMsg({ ok: false, text: err instanceof Error ? err.message : "خطا در تست اتصال درگاه" });
    } finally {
      setTestingProvider(null);
    }
  }

  const cfWorkerCode = `export default {
  async fetch(request) {
    const url = new URL(request.url);
    const target = "https://api.nowpayments.io" + url.pathname + url.search;
    const headers = new Headers(request.headers);
    headers.set("Host", "api.nowpayments.io");
    return fetch(target, {
      method: request.method,
      headers,
      body: request.method === "GET" || request.method === "HEAD" ? undefined : request.body,
    });
  },
};`;

  const baseWebhook = (cfg.public_api_url || "https://ibsx.sibvpn.com").replace(/\/+$/, "");

  return (
    <form onSubmit={handleSave} className="space-y-5">
      {/* Header & Master Enable Toggle */}
      <div className="p-5 rounded-2xl bg-gradient-to-br from-slate-900 to-teal-950/30 border border-teal-500/30 flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-start gap-3">
          <div className="p-2.5 rounded-xl bg-teal-500/15 text-teal-400">
            <Smartphone className="w-6 h-6" />
          </div>
          <div>
            <h3 className="text-base font-bold text-white">مدیریت اپلیکیشن اندروید SibVPN (بدون نیاز به .env)</h3>
            <p className="text-xs text-slate-400 mt-1">
              روشن/خاموش کردن API اپ موبایل، ثبت‌نام، اکانت تست، درگاه‌های خودکار ارز دیجیتال (NOWPayments / CoinPayments) و کارت‌به‌کارت به‌صورت زنده از همین پنل.
            </p>
          </div>
        </div>
        <label className="flex items-center gap-2.5 px-4 py-2.5 rounded-xl bg-slate-950 border border-slate-800 cursor-pointer">
          <Power className={`w-4 h-4 ${cfg.enabled ? "text-emerald-400" : "text-slate-500"}`} />
          <input
            type="checkbox"
            checked={cfg.enabled}
            onChange={(e) => setCfg({ ...cfg, enabled: e.target.checked })}
            className="accent-teal-500"
          />
          <span className={`text-xs font-bold ${cfg.enabled ? "text-emerald-400" : "text-slate-400"}`}>
            {cfg.enabled ? "API اپلیکیشن SibVPN فعال است" : "API اپلیکیشن SibVPN غیرفعال است"}
          </span>
        </label>
      </div>

      {msg && (
        <div
          className={`p-3 rounded-xl text-xs flex items-center gap-2 border ${
            msg.ok
              ? "bg-emerald-500/10 border-emerald-500/30 text-emerald-300"
              : "bg-rose-500/10 border-rose-500/30 text-rose-300"
          }`}
        >
          {msg.ok ? <CheckCircle2 className="w-4 h-4 shrink-0" /> : <AlertTriangle className="w-4 h-4 shrink-0" />}
          {msg.text}
        </div>
      )}

      {/* 1. Registration & Optional Trial (OFF by default) */}
      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-4">
        <div className="flex items-center gap-2 text-sm font-bold text-white">
          <UserPlus className="w-4 h-4 text-cyan-400" />
          تنظیمات عمومی، ثبت‌نام و اکانت تست
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">آدرس عمومی سرور IBSx (برای Webhook درگاه پرداخت)</label>
            <input
              value={cfg.public_api_url}
              onChange={(e) => setCfg({ ...cfg, public_api_url: e.target.value })}
              placeholder="https://ibsx.sibvpn.com"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
            />
          </div>
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">نرخ تبدیل دلار به تومان (برای فاکتور ارز دیجیتال)</label>
            <input
              type="number"
              value={cfg.usd_rate_toman}
              onChange={(e) => setCfg({ ...cfg, usd_rate_toman: parseFloat(e.target.value) || 65000 })}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono"
            />
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4 pt-1">
          <label className="flex items-center gap-2 text-xs text-slate-200 cursor-pointer p-3 rounded-xl bg-slate-950 border border-slate-800">
            <input
              type="checkbox"
              checked={cfg.allow_registration}
              onChange={(e) => setCfg({ ...cfg, allow_registration: e.target.checked })}
              className="accent-cyan-500"
            />
            اجازه ثبت‌نام کاربر جدید در اپلیکیشن
          </label>

          <label className="flex items-center gap-2 text-xs text-slate-200 cursor-pointer p-3 rounded-xl bg-slate-950 border border-slate-800">
            <input
              type="checkbox"
              checked={cfg.trial_enabled}
              onChange={(e) => setCfg({ ...cfg, trial_enabled: e.target.checked })}
              className="accent-amber-500"
            />
            فعالسازی اکانت تست رایگان هنگام ثبت‌نام (پیش‌فرض خاموش)
          </label>

          <div>
            <select
              disabled={!cfg.trial_enabled}
              value={cfg.trial_group_id}
              onChange={(e) => setCfg({ ...cfg, trial_group_id: e.target.value })}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-xs disabled:opacity-40"
            >
              <option value="">-- انتخاب گروه اکانت تست --</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </select>
          </div>
        </div>
      </div>

      {/* 2. Card-to-Card & Telegram Support */}
      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-4">
        <div className="flex items-center gap-2 text-sm font-bold text-white">
          <CreditCard className="w-4 h-4 text-emerald-400" />
          پرداخت کارت‌به‌کارت و پشتیبانی تلگرام
        </div>
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">شماره کارت بانکی</label>
            <input
              value={cfg.card_number}
              onChange={(e) => setCfg({ ...cfg, card_number: e.target.value })}
              placeholder="6037-XXXX-XXXX-XXXX"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
            />
          </div>
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">نام صاحب کارت</label>
            <input
              value={cfg.card_holder}
              onChange={(e) => setCfg({ ...cfg, card_holder: e.target.value })}
              placeholder="نام و نام خانوادگی"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            />
          </div>
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">آیدی تلگرام پشتیبانی (برای ارسال فیش و چت)</label>
            <input
              value={cfg.support_telegram}
              onChange={(e) => setCfg({ ...cfg, support_telegram: e.target.value })}
              placeholder="@YourSupportID"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
            />
          </div>
        </div>
      </div>

      {/* 3. Automated Crypto Gateways (NOWPayments & CoinPayments) */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* NOWPayments */}
        <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-3">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2 text-sm font-bold text-white">
              <Coins className="w-4 h-4 text-amber-400" />
              درگاه خودکار NOWPayments
            </div>
            <label className="flex items-center gap-1.5 text-xs text-slate-300 cursor-pointer">
              <input
                type="checkbox"
                checked={cfg.nowpayments_enabled}
                onChange={(e) => setCfg({ ...cfg, nowpayments_enabled: e.target.checked })}
                className="accent-amber-500"
              />
              فعال
            </label>
          </div>
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">
              API Key {secrets.nowpayments_api_key && <span className="text-emerald-400">(تنظیم شده ✓)</span>}
            </label>
            <input
              type="password"
              value={cfg.nowpayments_api_key || ""}
              onChange={(e) => setCfg({ ...cfg, nowpayments_api_key: e.target.value })}
              placeholder={secrets.nowpayments_api_key ? "برای تغییر مقدار جدید وارد کنید" : "NOWPayments API Key"}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
            />
          </div>
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">
              IPN Secret Key {secrets.nowpayments_ipn_secret && <span className="text-emerald-400">(تنظیم شده ✓)</span>}
            </label>
            <input
              type="password"
              value={cfg.nowpayments_ipn_secret || ""}
              onChange={(e) => setCfg({ ...cfg, nowpayments_ipn_secret: e.target.value })}
              placeholder={secrets.nowpayments_ipn_secret ? "برای تغییر مقدار جدید وارد کنید" : "IPN Secret برای تایید خودکار"}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
            />
          </div>
          <label className="flex items-center gap-2 text-xs text-slate-400 cursor-pointer">
            <input
              type="checkbox"
              checked={cfg.nowpayments_sandbox}
              onChange={(e) => setCfg({ ...cfg, nowpayments_sandbox: e.target.checked })}
            />
            حالت تستی (Sandbox)
          </label>
          <div className="p-2.5 rounded-xl bg-slate-950 border border-slate-800 text-[10px] font-mono text-cyan-300 dir-ltr text-left break-all">
            IPN URL: {baseWebhook}/api/v1/sibvpn/webhook/nowpayments
          </div>
        </div>

        {/* CoinPayments */}
        <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-3">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2 text-sm font-bold text-white">
              <Coins className="w-4 h-4 text-sky-400" />
              درگاه خودکار CoinPayments
            </div>
            <label className="flex items-center gap-1.5 text-xs text-slate-300 cursor-pointer">
              <input
                type="checkbox"
                checked={cfg.coinpayments_enabled}
                onChange={(e) => setCfg({ ...cfg, coinpayments_enabled: e.target.checked })}
                className="accent-sky-500"
              />
              فعال
            </label>
          </div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div>
              <label className="text-[11px] text-slate-400 block mb-1">
                Public Key {secrets.coinpayments_public_key && <span className="text-emerald-400">(✓)</span>}
              </label>
              <input
                type="password"
                value={cfg.coinpayments_public_key || ""}
                onChange={(e) => setCfg({ ...cfg, coinpayments_public_key: e.target.value })}
                placeholder="Public Key"
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400 block mb-1">
                Private Key {secrets.coinpayments_private_key && <span className="text-emerald-400">(✓)</span>}
              </label>
              <input
                type="password"
                value={cfg.coinpayments_private_key || ""}
                onChange={(e) => setCfg({ ...cfg, coinpayments_private_key: e.target.value })}
                placeholder="Private Key"
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
              />
            </div>
          </div>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            <div>
              <label className="text-[11px] text-slate-400 block mb-1">Merchant ID</label>
              <input
                value={cfg.coinpayments_merchant_id}
                onChange={(e) => setCfg({ ...cfg, coinpayments_merchant_id: e.target.value })}
                placeholder="Merchant ID"
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400 block mb-1">
                IPN Secret {secrets.coinpayments_ipn_secret && <span className="text-emerald-400">(✓)</span>}
              </label>
              <input
                type="password"
                value={cfg.coinpayments_ipn_secret || ""}
                onChange={(e) => setCfg({ ...cfg, coinpayments_ipn_secret: e.target.value })}
                placeholder="IPN Secret"
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
              />
            </div>
            <div>
              <label className="text-[11px] text-slate-400 block mb-1">ارز پیش‌فرض</label>
              <input
                value={cfg.coinpayments_currency}
                onChange={(e) => setCfg({ ...cfg, coinpayments_currency: e.target.value })}
                placeholder="USDT.TRC20"
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
              />
            </div>
          </div>
          <div className="p-2.5 rounded-xl bg-slate-950 border border-slate-800 text-[10px] font-mono text-sky-300 dir-ltr text-left break-all">
            IPN URL: {baseWebhook}/api/v1/sibvpn/webhook/coinpayments
          </div>
        </div>
      </div>

      {/* 3.5 Iran / Restricted Server Proxy & Reverse-Proxy Bypass for Crypto Gateways */}
      <div className="p-5 rounded-2xl bg-slate-900/80 border border-amber-500/30 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="text-sm font-bold text-amber-300">
            عبور از تحریم/فیلترینگ سرور ایران (پروکسی خروجی یا Cloudflare Worker)
          </div>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={testingProvider !== null}
              onClick={() => handleTestCrypto("nowpayments")}
              className="px-3 py-1.5 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 border border-amber-500/40 text-amber-300 text-[11px] font-bold transition"
            >
              {testingProvider === "nowpayments" ? "در حال تست..." : "تست اتصال NOWPayments"}
            </button>
            <button
              type="button"
              disabled={testingProvider !== null}
              onClick={() => handleTestCrypto("coinpayments")}
              className="px-3 py-1.5 rounded-xl bg-sky-500/15 hover:bg-sky-500/25 border border-sky-500/40 text-sky-300 text-[11px] font-bold transition"
            >
              {testingProvider === "coinpayments" ? "در حال تست..." : "تست اتصال CoinPayments"}
            </button>
          </div>
        </div>

        <p className="text-[11px] text-slate-400">
          اگر سرور IBSx داخل ایران است، اتصال مستقیم به <code className="text-amber-300">api.nowpayments.io</code> با خطای <code className="text-rose-300">connection reset by peer</code> قطع می‌شود. یکی از دو روش زیر را وارد کنید (یا یک Cloudflare Worker رایگان بسازید یا آدرس پروکسی سرور خارج را وارد کنید):
        </p>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">
              آدرس جایگزین NOWPayments (Cloudflare Worker یا Reverse Proxy خارج)
            </label>
            <input
              value={cfg.nowpayments_base_url}
              onChange={(e) => setCfg({ ...cfg, nowpayments_base_url: e.target.value })}
              placeholder="https://nowpay-proxy.yourname.workers.dev"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
            />
          </div>
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">
              پروکسی خروجی درگاه ارز دیجیتال (SOCKS5 / HTTP سرور خارج)
            </label>
            <input
              value={cfg.crypto_proxy_url}
              onChange={(e) => setCfg({ ...cfg, crypto_proxy_url: e.target.value })}
              placeholder="socks5://user:pass@foreign-ip:1080  یا  http://foreign-ip:8080"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono dir-ltr text-left"
            />
          </div>
        </div>

        <div>
          <button
            type="button"
            onClick={() => setShowWorkerSnippet((v) => !v)}
            className="text-[11px] text-cyan-400 hover:text-cyan-300 underline"
          >
            {showWorkerSnippet ? "بستن کد Cloudflare Worker" : "مشاهده کد آماده Cloudflare Worker رایگان (بدون نیاز به سرور خارج)"}
          </button>
          {showWorkerSnippet && (
            <pre className="mt-2 p-3 rounded-xl bg-slate-950 border border-slate-800 text-[11px] font-mono text-emerald-300 dir-ltr text-left overflow-x-auto select-all">
              {cfWorkerCode}
            </pre>
          )}
        </div>
      </div>

      {/* Save Button */}
      <div className="flex justify-end">
        <button
          disabled={busy}
          type="submit"
          className="px-6 py-2.5 rounded-xl bg-teal-500 hover:bg-teal-400 text-slate-950 font-bold text-xs flex items-center gap-2 transition"
        >
          <Save className="w-4 h-4" />
          {busy ? "در حال ذخیره..." : "ذخیره و اعمال آنی تنظیمات SibVPN"}
        </button>
      </div>

      {/* OpenVPN (.ovpn) Server Profiles Manager */}
      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-sm font-bold text-white">
            <FileCode2 className="w-4 h-4 text-orange-400" />
            مدیریت فایل‌های سرور OpenVPN (.ovpn) — ({ovpnList.length} فایل)
          </div>
          <label className="px-3.5 py-2 rounded-xl bg-orange-500/15 hover:bg-orange-500/25 border border-orange-500/40 text-orange-300 text-xs font-bold flex items-center gap-1.5 cursor-pointer transition">
            <Upload className="w-3.5 h-3.5" />
            انتخاب فایل .ovpn از سیستم
            <input type="file" accept=".ovpn,.conf,.txt" onChange={handleOvpnFilePick} className="hidden" />
          </label>
        </div>

        <p className="text-[11px] text-slate-400">
          فایل‌های <code className="text-orange-300">.ovpn</code> (TCP یا UDP همراه با گواهی <code className="text-orange-300">&lt;ca&gt;</code>) را اینجا آپلود کنید تا به‌صورت خودکار با نام کاربری و رمز RADIUS هر کاربر در اپلیکیشن SibVPN نمایش داده شوند.
        </p>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">نام نمایشی سرور (اختیاری)</label>
            <input
              value={ovpnName}
              onChange={(e) => setOvpnName(e.target.value)}
              placeholder="مثلاً: Germany • OpenVPN TCP"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            />
          </div>
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">لوکیشن / کشور (اختیاری)</label>
            <input
              value={ovpnLocation}
              onChange={(e) => setOvpnLocation(e.target.value)}
              placeholder="مثلاً: Germany / Iran"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            />
          </div>
        </div>

        <div>
          <label className="text-[11px] text-slate-400 block mb-1">محتوای فایل .ovpn (با آپلود خودکار پر می‌شود یا می‌توانید دستی پیست کنید)</label>
          <textarea
            rows={5}
            value={ovpnText}
            onChange={(e) => setOvpnText(e.target.value)}
            placeholder={"client\ndev tun\nproto tcp-client\nremote mq.sibvpn.com 1194\n..."}
            className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-[11px] font-mono dir-ltr text-left text-slate-200"
          />
        </div>

        <div className="flex justify-end">
          <button
            type="button"
            disabled={ovpnBusy || !ovpnText.trim()}
            onClick={handleAddOvpn}
            className="px-4 py-2 rounded-xl bg-orange-500 hover:bg-orange-400 disabled:opacity-40 text-slate-950 font-bold text-xs flex items-center gap-1.5 transition"
          >
            <Plus className="w-4 h-4" />
            {ovpnBusy ? "در حال ثبت..." : "افزودن سرور OpenVPN"}
          </button>
        </div>

        {ovpnList.length > 0 && (
          <div className="overflow-x-auto pt-2 border-t border-slate-800">
            <table className="w-full text-xs text-right">
              <thead className="text-slate-400 border-b border-slate-800">
                <tr>
                  <th className="py-2 px-2">نام سرور</th>
                  <th className="py-2 px-2">آدرس و پورت</th>
                  <th className="py-2 px-2">پروتکل</th>
                  <th className="py-2 px-2">وضعیت</th>
                  <th className="py-2 px-2">عملیات</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60">
                {ovpnList.map((p) => (
                  <tr key={p.id}>
                    <td className="py-2 px-2 font-bold text-white">
                      {p.name}
                      {p.location && <span className="text-[10px] text-slate-400 mr-1.5">({p.location})</span>}
                    </td>
                    <td className="py-2 px-2 font-mono text-slate-300 dir-ltr text-left">
                      {p.host}:{p.port}
                    </td>
                    <td className="py-2 px-2">
                      <span className={`px-2 py-0.5 rounded-full text-[10px] font-mono font-bold ${p.transport === "tcp" ? "bg-sky-500/20 text-sky-300" : "bg-orange-500/20 text-orange-300"}`}>
                        {p.transport.toUpperCase()}
                      </span>
                    </td>
                    <td className="py-2 px-2">
                      <button
                        type="button"
                        onClick={() => handleToggleOvpn(p)}
                        className={`px-2.5 py-1 rounded-lg text-[10px] font-bold ${p.is_active ? "bg-emerald-500/20 text-emerald-300" : "bg-slate-800 text-slate-400"}`}
                      >
                        {p.is_active ? "فعال" : "غیرفعال"}
                      </button>
                    </td>
                    <td className="py-2 px-2">
                      <button
                        type="button"
                        onClick={() => handleDeleteOvpn(p.id)}
                        className="p-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/30 text-rose-400"
                        title="حذف"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Recent Automated Crypto Orders & Card-to-Card Receipts */}
      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-3">
        <div className="flex items-center justify-between">
          <h4 className="text-sm font-bold text-white">سفارش‌های ارز دیجیتال و فیش‌های کارت‌به‌کارت ({orders.length})</h4>
          <button
            type="button"
            onClick={load}
            className="text-xs text-cyan-400 hover:text-cyan-300 flex items-center gap-1"
          >
            <RefreshCw className="w-3.5 h-3.5" /> بروزرسانی
          </button>
        </div>
        {orders.length === 0 ? (
          <p className="text-xs text-slate-500">هنوز سفارشی ثبت نشده است.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-xs text-right">
              <thead className="text-slate-400 border-b border-slate-800">
                <tr>
                  <th className="py-2 px-2">کاربر</th>
                  <th className="py-2 px-2">پلن</th>
                  <th className="py-2 px-2">روش / پیگیری</th>
                  <th className="py-2 px-2">مبلغ</th>
                  <th className="py-2 px-2">وضعیت</th>
                  <th className="py-2 px-2">زمان</th>
                  <th className="py-2 px-2">عملیات</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60">
                {orders.map((o) => (
                  <tr key={o.id}>
                    <td className="py-2 px-2 font-mono text-white">{o.username}</td>
                    <td className="py-2 px-2 text-slate-300">{o.group_name}</td>
                    <td className="py-2 px-2">
                      <span className="font-mono text-amber-300">{o.provider}</span>
                      {o.external_id && (
                        <div className="text-[10px] font-mono text-slate-400">{o.external_id}</div>
                      )}
                    </td>
                    <td className="py-2 px-2 font-mono text-emerald-300">
                      {o.provider === "card_to_card"
                        ? `${Math.round(o.amount_toman).toLocaleString()} ت`
                        : `$${o.amount_usd.toFixed(2)}`}
                    </td>
                    <td className="py-2 px-2">
                      <span
                        className={`px-2 py-0.5 rounded-full text-[10px] font-bold ${
                          o.status === "paid"
                            ? "bg-emerald-500/20 text-emerald-300"
                            : o.status === "pending"
                            ? "bg-amber-500/20 text-amber-300"
                            : "bg-rose-500/20 text-rose-300"
                        }`}
                      >
                        {o.status}
                      </span>
                    </td>
                    <td className="py-2 px-2 font-mono text-slate-400">{o.created_at.slice(0, 16).replace("T", " ")}</td>
                    <td className="py-2 px-2">
                      {o.status === "pending" && (
                        <div className="flex items-center gap-1.5">
                          <button
                            type="button"
                            onClick={() => handleOrderAction(o.id, "approve", o.group_id || groups[0]?.id)}
                            className="px-2 py-1 rounded-lg bg-emerald-500/20 hover:bg-emerald-500/35 text-emerald-300 text-[10px] font-bold"
                          >
                            تایید و تحویل
                          </button>
                          <button
                            type="button"
                            onClick={() => handleOrderAction(o.id, "reject")}
                            className="px-2 py-1 rounded-lg bg-rose-500/20 hover:bg-rose-500/35 text-rose-300 text-[10px] font-bold"
                          >
                            رد
                          </button>
                        </div>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </form>
  );
}
