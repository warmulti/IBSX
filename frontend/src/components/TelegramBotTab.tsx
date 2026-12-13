"use client";

import React, { useCallback, useEffect, useState } from "react";
import {
  AlertTriangle,
  Bot,
  CheckCircle2,
  Power,
  Radio,
  Save,
  Shield,
} from "lucide-react";
import { apiFetch } from "@/lib/api";

interface BotSettings {
  enabled: boolean;
  bot_token: string;
  api_base_url: string;
  proxy_url: string;
  admin_chat_ids: number[];
  welcome_message: string;
  support_contact: string;
  payment_card_info: string;
  username_prefix: string;
  username_mode: string;
  username_length: number;
  password_mode: string;
  password_length: number;
  bot_username: string;
  last_status: string;
}

interface BotRuntime {
  running: boolean;
  bot_username: string;
  last_error: string;
}

export function TelegramBotTab({ token }: { token: string }) {
  const [cfg, setCfg] = useState<BotSettings>({
    enabled: false,
    bot_token: "",
    api_base_url: "https://api.telegram.org",
    proxy_url: "",
    admin_chat_ids: [],
    welcome_message: "به ربات مدیریت و فروش سرویس IBS-Next خوش آمدید.",
    support_contact: "",
    payment_card_info: "",
    username_prefix: "vpn",
    username_mode: "random_digits",
    username_length: 6,
    password_mode: "random_digits",
    password_length: 6,
    bot_username: "",
    last_status: "stopped",
  });
  const [adminIdsText, setAdminIdsText] = useState("");
  const [runtime, setRuntime] = useState<BotRuntime | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<{ settings: BotSettings; runtime: BotRuntime }>(
        "/api/v1/bot/settings",
        token
      );
      if (res.settings) {
        setCfg(res.settings);
        setAdminIdsText((res.settings.admin_chat_ids || []).join(", "));
      }
      if (res.runtime) setRuntime(res.runtime);
    } catch {
      // ignore
    }
  }, [token]);

  useEffect(() => {
    load();
  }, [load]);

  function parseAdminIDs(): number[] {
    return adminIdsText
      .split(/[,\s]+/)
      .map((s) => parseInt(s.trim(), 10))
      .filter((n) => !Number.isNaN(n) && n !== 0);
  }

  async function handleTest() {
    setBusy(true);
    setMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; message: string; bot_username?: string }>(
        "/api/v1/bot/test",
        token,
        {
          method: "POST",
          body: JSON.stringify({ ...cfg, admin_chat_ids: parseAdminIDs() }),
        }
      );
      setMsg({ ok: res.ok, text: res.message });
    } catch (e: unknown) {
      setMsg({ ok: false, text: e instanceof Error ? e.message : "خطا در تست اتصال" });
    } finally {
      setBusy(false);
    }
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setMsg(null);
    try {
      const payload = { ...cfg, admin_chat_ids: parseAdminIDs() };
      const res = await apiFetch<{ settings: BotSettings; runtime: BotRuntime; error?: string }>(
        "/api/v1/bot/settings",
        token,
        {
          method: "PUT",
          body: JSON.stringify(payload),
        }
      );
      if (res.settings) setCfg(res.settings);
      if (res.runtime) setRuntime(res.runtime);
      if (res.error) {
        setMsg({ ok: false, text: `تنظیمات ذخیره شد اما اتصال ربات خطا داد: ${res.error}` });
      } else {
        setMsg({
          ok: true,
          text: res.runtime?.running
            ? `ربات تلگرام @${res.runtime.bot_username} با موفقیت روشن و به دیتابیس متصل شد!`
            : "تنظیمات ربات تلگرام ذخیره شد (ربات خاموش است).",
        });
      }
    } catch (e: unknown) {
      setMsg({ ok: false, text: e instanceof Error ? e.message : "خطا در ذخیره تنظیمات" });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-5">
      {/* Live Bot Status Banner */}
      <div className="p-5 rounded-2xl bg-gradient-to-l from-slate-900 to-sky-950/30 border border-sky-500/30 flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <div className="p-3 rounded-2xl bg-sky-500/15 text-sky-400">
            <Bot className="w-7 h-7" />
          </div>
          <div>
            <h3 className="text-base font-bold text-white flex items-center gap-2">
              ربات تلگرام بومی IBS-Next (متصل مستقیم به PostgreSQL + 3X-UI + RADIUS)
            </h3>
            <p className="text-xs text-slate-400 mt-0.5">
              پشتیبانی همزمان از <strong>پنل ادمین</strong>، <strong>پنل نمایندگان (کسر اعتبار و تخفیف)</strong> و <strong>استعلام وضعیت و لینک 3X-UI مشترکین</strong>
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          {runtime?.running ? (
            <span className="px-3.5 py-1.5 rounded-full bg-emerald-500/15 border border-emerald-500/30 text-emerald-300 text-xs font-mono font-bold flex items-center gap-1.5">
              <Radio className="w-3.5 h-3.5 animate-pulse" />
              ONLINE @{runtime.bot_username || cfg.bot_username}
            </span>
          ) : (
            <span className="px-3.5 py-1.5 rounded-full bg-slate-800 border border-slate-700 text-slate-400 text-xs font-mono flex items-center gap-1.5">
              <Power className="w-3.5 h-3.5" />
              OFFLINE ({cfg.last_status || "stopped"})
            </span>
          )}
        </div>
      </div>

      {msg && (
        <div
          className={`p-3.5 rounded-xl text-xs flex items-center gap-2 ${
            msg.ok
              ? "bg-emerald-500/10 border border-emerald-500/30 text-emerald-300"
              : "bg-rose-500/10 border border-rose-500/30 text-rose-300"
          }`}
        >
          {msg.ok ? <CheckCircle2 className="w-4 h-4 shrink-0" /> : <AlertTriangle className="w-4 h-4 shrink-0" />}
          {msg.text}
        </div>
      )}

      <form onSubmit={handleSave} className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-5">
        <div className="flex items-center justify-between border-b border-slate-800 pb-3">
          <span className="text-sm font-bold text-white flex items-center gap-2">
            <Shield className="w-4 h-4 text-cyan-400" /> تنظیمات اتصال و دسترسی ربات
          </span>
          <label className="flex items-center gap-2 text-sm font-bold text-emerald-300 cursor-pointer">
            <input
              type="checkbox"
              checked={cfg.enabled}
              onChange={(e) => setCfg({ ...cfg, enabled: e.target.checked })}
              className="w-4 h-4 accent-emerald-500"
            />
            روشن / فعال‌سازی ربات تلگرام
          </label>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label className="text-xs text-slate-400 block mb-1">توکن ربات تلگرام (از @BotFather)</label>
            <input
              value={cfg.bot_token}
              onChange={(e) => setCfg({ ...cfg, bot_token: e.target.value })}
              placeholder="1234567890:AAHxxxxxxxxxxxxxxxxxxxxxxxx"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-xs font-mono dir-ltr text-left"
            />
          </div>
          <div>
            <label className="text-xs text-slate-400 block mb-1">
              آیدی عددی ادمین‌ها (با کاما جدا کنید — با دستور <code>/id</code> در ربات بگیرید)
            </label>
            <input
              value={adminIdsText}
              onChange={(e) => setAdminIdsText(e.target.value)}
              placeholder="123456789, 987654321"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-xs font-mono dir-ltr text-left"
            />
          </div>
          <div>
            <label className="text-xs text-cyan-300 block mb-1">
              آدرس Telegram API (برای سرور ایران: آدرس Cloudflare Worker یا پیش‌فرض)
            </label>
            <input
              value={cfg.api_base_url}
              onChange={(e) => setCfg({ ...cfg, api_base_url: e.target.value })}
              placeholder="https://api.telegram.org"
              className="w-full rounded-xl bg-slate-950 border border-cyan-500/30 px-3 py-2.5 text-xs font-mono dir-ltr text-left"
            />
          </div>
          <div>
            <label className="text-xs text-slate-400 block mb-1">پروکسی اختیاری (socks5:// یا http://)</label>
            <input
              value={cfg.proxy_url}
              onChange={(e) => setCfg({ ...cfg, proxy_url: e.target.value })}
              placeholder="اختیاری مثلاً socks5://127.0.0.1:1080"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-xs font-mono dir-ltr text-left"
            />
          </div>
        </div>

        {/* Account Creator Pattern defaults for Telegram Bot */}
        <div className="p-4 rounded-xl bg-slate-950/70 border border-slate-800 space-y-3">
          <div className="text-xs font-bold text-amber-300">الگوی ساخت اکانت در ربات تلگرام</div>
          <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
            <div>
              <label className="text-[11px] text-slate-400">پیشوند یوزر</label>
              <input value={cfg.username_prefix} onChange={(e) => setCfg({ ...cfg, username_prefix: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-2.5 py-2 text-xs font-mono" />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">نوع یوزرنیم</label>
              <select value={cfg.username_mode} onChange={(e) => setCfg({ ...cfg, username_mode: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-2 py-2 text-xs">
                <option value="random_digits">عددی تصادفی</option>
                <option value="random_alnum">حروف + عدد</option>
                <option value="random_alpha">فقط حروف</option>
              </select>
            </div>
            <div>
              <label className="text-[11px] text-slate-400">طول یوزر</label>
              <input type="number" min={4} max={16} value={cfg.username_length} onChange={(e) => setCfg({ ...cfg, username_length: parseInt(e.target.value, 10) || 6 })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-2.5 py-2 text-xs font-mono" />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">نوع رمز</label>
              <select value={cfg.password_mode} onChange={(e) => setCfg({ ...cfg, password_mode: e.target.value })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-2 py-2 text-xs">
                <option value="random_digits">عددی تصادفی</option>
                <option value="random_alnum">حروف + عدد</option>
                <option value="same_as_username">برابر یوزرنیم</option>
              </select>
            </div>
            <div>
              <label className="text-[11px] text-slate-400">طول رمز</label>
              <input type="number" min={4} max={16} value={cfg.password_length} onChange={(e) => setCfg({ ...cfg, password_length: parseInt(e.target.value, 10) || 6 })} className="w-full mt-1 rounded-lg bg-slate-900 border border-slate-800 px-2.5 py-2 text-xs font-mono" />
            </div>
          </div>
        </div>

        {/* Customer messages */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          <div>
            <label className="text-xs text-slate-400 block mb-1">پیام خوش‌آمدگویی مشتریان</label>
            <input value={cfg.welcome_message} onChange={(e) => setCfg({ ...cfg, welcome_message: e.target.value })} className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs" />
          </div>
          <div>
            <label className="text-xs text-slate-400 block mb-1">آیدی پشتیبانی (مثلاً @SupportID)</label>
            <input value={cfg.support_contact} onChange={(e) => setCfg({ ...cfg, support_contact: e.target.value })} className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono" />
          </div>
          <div>
            <label className="text-xs text-slate-400 block mb-1">شماره کارت / اطلاعات پرداخت</label>
            <input value={cfg.payment_card_info} onChange={(e) => setCfg({ ...cfg, payment_card_info: e.target.value })} placeholder="6037-xxxx-xxxx-xxxx به نام ..." className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs" />
          </div>
        </div>

        <div className="flex flex-wrap justify-end gap-3 pt-2">
          <button
            type="button"
            disabled={busy}
            onClick={handleTest}
            className="px-4 py-2.5 rounded-xl bg-slate-800 hover:bg-slate-700 text-cyan-300 font-semibold text-sm flex items-center gap-1.5"
          >
            <Radio className="w-4 h-4" /> تست اتصال به تلگرام
          </button>
          <button
            type="submit"
            disabled={busy}
            className="px-6 py-2.5 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 font-extrabold text-sm flex items-center gap-1.5"
          >
            <Save className="w-4 h-4" /> ذخیره و اعمال روی ربات
          </button>
        </div>
      </form>

      {/* Help Box for Iranian VPS (Cloudflare Worker Reverse Proxy) */}
      <div className="p-4 rounded-2xl bg-slate-900/60 border border-slate-800 space-y-2">
        <div className="text-xs font-bold text-cyan-300">
          💡 راهنمای اتصال ربات روی سرور ایران (در صورت فیلتر بودن api.telegram.org):
        </div>
        <p className="text-xs text-slate-400">
          اگر سرور شما در ایران است، کافی است یک <strong>Cloudflare Worker</strong> رایگان بسازید، این ۵ خط کد را داخلش قرار دهید و آدرس Worker را در فیلد <strong>آدرس Telegram API</strong> بالا بگذارید (یا یک پروکسی SOCKS5 وارد کنید):
        </p>
        <pre className="p-3 rounded-xl bg-slate-950 border border-slate-800 text-[11px] font-mono text-emerald-300 overflow-x-auto dir-ltr text-left">
{`export default {
  async fetch(request) {
    const url = new URL(request.url);
    url.hostname = "api.telegram.org";
    return fetch(new Request(url, request));
  }
};`}
        </pre>
      </div>
    </div>
  );
}
