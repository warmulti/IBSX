"use client";

import React, { useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Download,
  Eye,
  FileSpreadsheet,
  FileText,
  Upload,
} from "lucide-react";
import { apiFetch, UserGroup } from "@/lib/api";

interface ImportPreviewItem {
  line: number;
  username: string;
  password: string;
  group_name?: string;
  full_name?: string;
  phone?: string;
  action: "create" | "update" | "skip" | "error";
  reason?: string;
}

interface CreatedItem {
  user_id: string;
  username: string;
  password_plain: string;
  xui_share_link?: string;
}

interface ImportReport {
  dry_run: boolean;
  total_rows: number;
  created: number;
  updated: number;
  skipped: number;
  error_count: number;
  errors?: string[];
  preview?: ImportPreviewItem[];
  created_list?: CreatedItem[];
  save_id?: string;
}

interface Props {
  token: string;
  groups: UserGroup[];
  onImported: () => void;
}

export function UserImportPanel({ token, groups, onImported }: Props) {
  const [content, setContent] = useState("");
  const [fileName, setFileName] = useState("");
  const [groupId, setGroupId] = useState(groups[0]?.id || "");
  const [delimiter, setDelimiter] = useState("auto");
  const [conflictMode, setConflictMode] = useState<"skip" | "overwrite">("skip");
  const [defaultPassMode, setDefaultPassMode] = useState<"random_digits" | "same_as_username" | "fixed">("random_digits");
  const [fixedPassword, setFixedPassword] = useState("");
  const [comment, setComment] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [report, setReport] = useState<ImportReport | null>(null);

  async function handleFileChange(e: React.ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0];
    if (!f) return;
    const text = await f.text();
    setContent(text);
    setFileName(f.name);
    setReport(null);
    setErr("");
    e.target.value = "";
  }

  function downloadSample(type: "csv" | "txt") {
    const body =
      type === "csv"
        ? "username,password,group,full_name,phone,traffic_gb,comment\nuser101,pass1234,1-Month-Unlimited,علی رضایی,09120001111,0,ایمپورت نمونه\nuser102,pass5678,1-Month-50GB,سارا محمدی,09120002222,50,اکانت ۵۰ گیگ\n"
        : "# فرمت ساده IBSng (پشتیبانی از کاما، دونقطه، فاصله یا تب)\nuser201:123456\nuser202:654321\nuser203,987654\n";
    const blob = new Blob(["\uFEFF" + body], { type: "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = type === "csv" ? "ibs_users_sample.csv" : "ibs_users_sample.txt";
    a.click();
    URL.revokeObjectURL(url);
  }

  function downloadCreatedCSV(items: CreatedItem[]) {
    const lines = ["username,password,xui_share_link"];
    for (const it of items) {
      lines.push(`${it.username},${it.password_plain},"${(it.xui_share_link || "").replace(/"/g, '""')}"`);
    }
    const blob = new Blob(["\uFEFF" + lines.join("\n")], { type: "text/csv;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `imported_users_${new Date().toISOString().slice(0, 10)}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  async function runImport(dryRun: boolean) {
    if (!content.trim()) {
      setErr("لطفاً ابتدا یک فایل .txt یا .csv انتخاب کنید یا لیست کاربران را در کادر زیر وارد نمایید.");
      return;
    }
    setBusy(true);
    setErr("");
    try {
      const res = await apiFetch<ImportReport>("/api/v1/users/import", token, {
        method: "POST",
        body: JSON.stringify({
          content,
          delimiter,
          group_id: groupId,
          conflict_mode: conflictMode,
          default_password_mode: defaultPassMode,
          fixed_password: fixedPassword,
          comment,
          dry_run: dryRun,
        }),
      });
      setReport(res);
      if (!dryRun && (res.created > 0 || res.updated > 0)) {
        onImported();
      }
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "خطا در ایمپورت کاربران");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-bold text-white flex items-center gap-2">
              <FileSpreadsheet className="w-4 h-4 text-emerald-400" />
              ورود گروهی کاربران از فایل TXT یا CSV (مشابه IBSng)
            </h3>
            <p className="text-[11px] text-slate-400 mt-1">
              پشتیبانی از فرمت‌های <code className="text-cyan-300">username,password</code>، <code className="text-cyan-300">username:password</code>، <code className="text-cyan-300">username password</code> و فایل CSV کامل با هدر (<code className="text-amber-300">username,password,group,full_name,phone,traffic_gb,expires_at</code>) تا ۵۰۰۰ کاربر در هر فایل.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => downloadSample("csv")}
              className="px-3 py-1.5 rounded-xl bg-slate-800 hover:bg-slate-700 text-slate-200 text-xs flex items-center gap-1.5"
            >
              <Download className="w-3.5 h-3.5 text-emerald-400" />
              نمونه CSV
            </button>
            <button
              type="button"
              onClick={() => downloadSample("txt")}
              className="px-3 py-1.5 rounded-xl bg-slate-800 hover:bg-slate-700 text-slate-200 text-xs flex items-center gap-1.5"
            >
              <FileText className="w-3.5 h-3.5 text-cyan-400" />
              نمونه TXT
            </button>
          </div>
        </div>

        {/* File upload box */}
        <label className="flex flex-col items-center justify-center p-5 rounded-2xl border-2 border-dashed border-slate-700 hover:border-emerald-500/60 bg-slate-950/60 cursor-pointer transition">
          <Upload className="w-6 h-6 text-emerald-400 mb-1.5" />
          <span className="text-xs font-semibold text-white">
            {fileName ? `فایل انتخاب‌شده: ${fileName}` : "کلیک کنید و فایل .txt یا .csv کاربران را انتخاب کنید"}
          </span>
          <span className="text-[10px] text-slate-400 mt-0.5">یا مستقیماً متن را در کادر پایین پیست کنید</span>
          <input type="file" accept=".txt,.csv,text/plain,text/csv" onChange={handleFileChange} className="hidden" />
        </label>

        {/* Direct paste / edit box */}
        <div>
          <label className="text-[11px] text-slate-400 block mb-1">لیست کاربران (هر خط یک کاربر)</label>
          <textarea
            rows={6}
            value={content}
            onChange={(e) => setContent(e.target.value)}
            placeholder={"user101:pass1234\nuser102:pass5678\n# یا فایل CSV:\nusername,password,group,full_name,phone\nali1,123456,1-Month-Unlimited,علی رضایی,09120001111"}
            className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2.5 text-xs font-mono dir-ltr text-left text-slate-200"
          />
        </div>

        {/* Options */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          <div>
            <label className="text-[11px] text-slate-400 block mb-1">گروه پیش‌فرض (اگر ستون group در فایل نباشد)</label>
            <select
              value={groupId}
              onChange={(e) => setGroupId(e.target.value)}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            >
              <option value="">-- بدون گروه پیش‌فرض --</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="text-[11px] text-slate-400 block mb-1">جداکننده ستون‌ها (Delimiter)</label>
            <select
              value={delimiter}
              onChange={(e) => setDelimiter(e.target.value)}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            >
              <option value="auto">تشخیص خودکار (Auto)</option>
              <option value="comma">کاما ( , )</option>
              <option value="semicolon">سمی‌کالن ( ; )</option>
              <option value="colon">دونقطه ( : )</option>
              <option value="tab">تب ( Tab )</option>
              <option value="space">فاصله ( Space )</option>
            </select>
          </div>

          <div>
            <label className="text-[11px] text-slate-400 block mb-1">در صورت تکراری بودن نام کاربری</label>
            <select
              value={conflictMode}
              onChange={(e) => setConflictMode(e.target.value as "skip" | "overwrite")}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            >
              <option value="skip">رد کردن کاربران تکراری (Skip)</option>
              <option value="overwrite">بروزرسانی اطلاعات کاربر موجود (Overwrite)</option>
            </select>
          </div>

          <div>
            <label className="text-[11px] text-slate-400 block mb-1">اگر رمز عبور در فایل خالی بود</label>
            <select
              value={defaultPassMode}
              onChange={(e) => setDefaultPassMode(e.target.value as "random_digits" | "same_as_username" | "fixed")}
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            >
              <option value="random_digits">تولید خودکار ۶ رقم تصادفی</option>
              <option value="same_as_username">هم‌نام با نام کاربری</option>
              <option value="fixed">رمز عبور ثابت دلخواه</option>
            </select>
          </div>

          {defaultPassMode === "fixed" && (
            <div>
              <label className="text-[11px] text-slate-400 block mb-1">رمز عبور ثابت</label>
              <input
                value={fixedPassword}
                onChange={(e) => setFixedPassword(e.target.value)}
                placeholder="مثلاً 123456"
                className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs font-mono"
              />
            </div>
          )}

          <div>
            <label className="text-[11px] text-slate-400 block mb-1">توضیحات / Comment (اختیاری)</label>
            <input
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              placeholder="مثلاً ایمپورت سری اول"
              className="w-full rounded-xl bg-slate-950 border border-slate-800 px-3 py-2 text-xs"
            />
          </div>
        </div>

        {err && (
          <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs flex items-center gap-2">
            <AlertTriangle className="w-4 h-4 shrink-0" />
            {err}
          </div>
        )}

        <div className="flex flex-wrap gap-3 pt-1">
          <button
            type="button"
            disabled={busy}
            onClick={() => runImport(true)}
            className="px-4 py-2.5 rounded-xl bg-slate-800 hover:bg-slate-700 text-cyan-300 font-bold text-xs flex items-center gap-1.5"
          >
            <Eye className="w-4 h-4" />
            {busy ? "در حال بررسی..." : "پیش‌نمایش و تست (Dry Run)"}
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => runImport(false)}
            className="px-5 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-slate-950 font-bold text-xs flex items-center gap-1.5"
          >
            <Upload className="w-4 h-4" />
            {busy ? "در حال ایمپورت..." : "شروع ایمپورت و ثبت نهایی کاربران"}
          </button>
        </div>
      </div>

      {/* Report & Preview Table */}
      {report && (
        <div className="p-5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-sm font-bold text-white">
              <CheckCircle2 className="w-4 h-4 text-emerald-400" />
              {report.dry_run ? "نتیجه پیش‌نمایش (هنوز در دیتابیس ثبت نشده)" : "ایمپورت با موفقیت انجام شد"}
            </div>
            {!report.dry_run && report.created_list && report.created_list.length > 0 && (
              <button
                type="button"
                onClick={() => downloadCreatedCSV(report.created_list!)}
                className="px-3 py-1.5 rounded-xl bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/40 text-emerald-300 text-xs font-bold flex items-center gap-1.5"
              >
                <Download className="w-3.5 h-3.5" />
                دانلود خروجی CSV کاربران ساخته‌شده ({report.created_list.length})
              </button>
            )}
          </div>

          <div className="grid grid-cols-2 md:grid-cols-4 gap-3 text-center">
            <div className="p-3 rounded-xl bg-slate-950 border border-slate-800">
              <div className="text-[11px] text-slate-400">کل ردیف‌ها</div>
              <div className="text-lg font-extrabold font-mono text-white">{report.total_rows}</div>
            </div>
            <div className="p-3 rounded-xl bg-emerald-500/10 border border-emerald-500/30">
              <div className="text-[11px] text-emerald-300">{report.dry_run ? "قابل ساخت" : "ساخته‌شده"}</div>
              <div className="text-lg font-extrabold font-mono text-emerald-400">{report.created}</div>
            </div>
            <div className="p-3 rounded-xl bg-cyan-500/10 border border-cyan-500/30">
              <div className="text-[11px] text-cyan-300">{report.dry_run ? "قابل بروزرسانی" : "بروزرسانی‌شده"}</div>
              <div className="text-lg font-extrabold font-mono text-cyan-400">{report.updated}</div>
            </div>
            <div className="p-3 rounded-xl bg-amber-500/10 border border-amber-500/30">
              <div className="text-[11px] text-amber-300">ردشده (تکراری)</div>
              <div className="text-lg font-extrabold font-mono text-amber-400">{report.skipped}</div>
            </div>
          </div>

          {report.errors && report.errors.length > 0 && (
            <div className="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-xs text-rose-300 space-y-1">
              {report.errors.slice(0, 10).map((e, i) => (
                <div key={i}>• {e}</div>
              ))}
            </div>
          )}

          {report.preview && report.preview.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-right">
                <thead className="text-slate-400 border-b border-slate-800">
                  <tr>
                    <th className="py-2 px-2">خط</th>
                    <th className="py-2 px-2">نام کاربری</th>
                    <th className="py-2 px-2">رمز عبور</th>
                    <th className="py-2 px-2">گروه</th>
                    <th className="py-2 px-2">نام</th>
                    <th className="py-2 px-2">عملیات</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/60">
                  {report.preview.map((row, idx) => (
                    <tr key={idx}>
                      <td className="py-2 px-2 font-mono text-slate-500">{row.line}</td>
                      <td className="py-2 px-2 font-mono text-white">{row.username}</td>
                      <td className="py-2 px-2 font-mono text-cyan-300">{row.password}</td>
                      <td className="py-2 px-2 text-slate-300">{row.group_name || "—"}</td>
                      <td className="py-2 px-2 text-slate-300">{row.full_name || "—"}</td>
                      <td className="py-2 px-2">
                        <span
                          className={`px-2 py-0.5 rounded-full text-[10px] font-bold ${
                            row.action === "create"
                              ? "bg-emerald-500/20 text-emerald-300"
                              : row.action === "update"
                              ? "bg-cyan-500/20 text-cyan-300"
                              : "bg-amber-500/20 text-amber-300"
                          }`}
                        >
                          {row.action === "create" ? "ساخت جدید" : row.action === "update" ? "بروزرسانی" : row.reason || "رد شد"}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
