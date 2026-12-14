export function getApiBase(): string {
  const configured = (process.env.NEXT_PUBLIC_API_URL || "").trim();
  if (typeof window !== "undefined") {
    const isRemoteBrowser =
      window.location.hostname !== "localhost" &&
      window.location.hostname !== "127.0.0.1";
    if (
      configured &&
      !(isRemoteBrowser && (configured.includes("localhost") || configured.includes("127.0.0.1")))
    ) {
      return configured.replace(/\/$/, "");
    }
    if (window.location.protocol === "https:") {
      return "";
    }
    return `${window.location.protocol}//${window.location.hostname}:8080`;
  }
  return (configured || "http://localhost:8080").replace(/\/$/, "");
}

export const API_BASE = getApiBase();

export interface AdminUser {
  id: string;
  username: string;
  full_name: string;
  role: string;
  deposit_balance: number;
  deposit_limit: number;
  discount_percent: number;
  max_users: number;
  allowed_group_ids?: string[];
  comment: string;
  is_active: boolean;
  created_at: string;
}

export interface XUIPanel {
  id: string;
  name: string;
  base_url: string;
  username: string;
  password?: string;
  api_key?: string;
  public_host: string;
  sub_base_url: string;
  insecure_tls: boolean;
  is_active: boolean;
  sync_interval_sec: number;
  last_sync_at?: string | null;
  last_status: string;
  description: string;
}

export interface XUIInbound {
  id: number;
  remark: string;
  protocol: string;
  port: number;
  enable: boolean;
  client_count: number;
}

export interface DashboardStats {
  total_users: number;
  active_users: number;
  expired_users: number;
  locked_users: number;
  online_sessions: number;
  total_ras: number;
  active_ras: number;
  total_groups: number;
  total_plans: number;
  total_admins: number;
  recent_auth_accepts: number;
  recent_auth_rejects: number;
  live_upload_bytes: number;
  live_download_bytes: number;
  users_by_group?: Record<string, number>;
  online_by_ras?: Record<string, number>;
  online_by_protocol?: Record<string, number>;
}

export interface User {
  id: string;
  legacy_ibsng_id?: number | null;
  username: string;
  password_plain?: string;
  full_name: string;
  email: string;
  phone: string;
  group_id?: string | null;
  charge_plan_id?: string | null;
  status: string;
  lock_reason?: string;
  credit_balance: number;
  traffic_mode: string; // inherit, unlimited, total, monthly, monthly_and_total
  traffic_limit_bytes: number;
  traffic_used_bytes: number;
  monthly_traffic_limit_bytes: number;
  monthly_traffic_used_bytes: number;
  monthly_reset_at?: string | null;
  time_limit_seconds: number;
  time_used_seconds: number;
  rel_exp_value?: number | null;
  rel_exp_unit?: string;
  first_login_at?: string | null;
  expires_at?: string | null;
  simultaneous_use?: number | null;
  download_kbps?: number | null;
  upload_kbps?: number | null;
  static_ip?: string;
  mac_binding?: string;
  xui_panel_id?: string | null;
  xui_inbound_id?: number;
  xui_client_uuid?: string;
  xui_sub_id?: string;
  xui_email?: string;
  xui_share_link?: string;
  xui_sub_url?: string;
  comment: string;
  created_at: string;
}

export interface AddUserSaveDetail {
  id: string;
  user_id?: string;
  username: string;
  password_plain: string;
}

export interface AddUserSave {
  id: string;
  admin_username: string;
  group_name: string;
  user_count: number;
  comment: string;
  created_at: string;
  details?: AddUserSaveDetail[];
}

export interface ChargePlan {
  id: string;
  name: string;
  plan_type: string;
  price: number;
  traffic_limit_bytes: number;
  time_limit_seconds: number;
  validity_days: number;
  expire_mode: string;
  download_kbps: number;
  upload_kbps: number;
  burst_download_kbps: number;
  burst_upload_kbps: number;
  simultaneous_use: number;
  interim_interval_sec: number;
  rules: {
    download_multiplier?: number;
    upload_multiplier?: number;
    night_free_enabled?: boolean;
    night_start_hour?: number;
    night_end_hour?: number;
    night_multiplier?: number;
    fup_enabled?: boolean;
    fup_threshold_bytes?: number;
    fup_download_kbps?: number;
    fup_upload_kbps?: number;
  };
  description: string;
  is_active: boolean;
}

export interface UserGroup {
  id: string;
  name: string;
  charge_plan_id?: string | null;
  ip_pool_id?: string | null;
  duration_value: number;
  duration_unit: string; // hours, days, months, years, unlimited
  expire_mode: string; // first_login, fixed_date, never
  traffic_mode: string; // unlimited, total, monthly, monthly_and_total
  monthly_traffic_bytes: number;
  total_traffic_bytes: number;
  time_limit_seconds: number;
  download_kbps: number;
  upload_kbps: number;
  burst_download_kbps: number;
  burst_upload_kbps: number;
  simultaneous_use?: number | null;
  price: number;
  interim_interval_sec: number;
  rules?: ChargePlan["rules"];
  allowed_ras_ids: string[];
  allowed_protocols: string[];
  xui_panel_id?: string | null;
  xui_inbound_id?: number;
  description: string;
}

export interface IPPool {
  id: string;
  name: string;
  start_ip: string;
  end_ip: string;
  gateway?: string;
  dns_primary?: string;
  dns_secondary?: string;
  ras_pool_name: string;
  description: string;
}

export interface RASDevice {
  id: string;
  name: string;
  ip_address: string;
  nas_identifier: string;
  vendor: string;
  radius_secret: string;
  coa_port: number;
  coa_enabled: boolean;
  api_host: string;
  api_port: number;
  api_use_tls: boolean;
  api_username: string;
  api_password?: string;
  description: string;
  is_active: boolean;
  last_seen_at?: string | null;
}

export interface ActiveSession {
  id: string;
  acct_session_id: string;
  username: string;
  ras_id: string;
  ras_name: string;
  nas_ip_address: string;
  framed_ip_address: string;
  calling_station_id: string;
  protocol: string;
  started_at: string;
  last_update_at: string;
  session_time_sec: number;
  input_octets: number;
  output_octets: number;
  current_rate_limit: string;
  fup_applied?: boolean;
}

export interface AuthLog {
  id: string;
  username: string;
  ras_name: string;
  nas_ip_address: string;
  calling_station_id: string;
  auth_method: string;
  result: string;
  reject_reason: string;
  created_at: string;
}

export interface ConnectionLog {
  id: string;
  username: string;
  ras_name: string;
  framed_ip_address: string;
  protocol: string;
  started_at: string;
  stopped_at: string;
  session_time_sec: number;
  input_octets: number;
  output_octets: number;
  terminate_cause: string;
}

export interface UsageSummary {
  username: string;
  sessions_count: number;
  total_time_sec: number;
  total_input_bytes: number;
  total_output_bytes: number;
  total_bytes: number;
}

export interface CreditLog {
  id: string;
  username: string;
  admin_username: string;
  action: string;
  delta_credit: number;
  delta_bytes: number;
  delta_seconds: number;
  comment: string;
  created_at: string;
}

export interface DepositLog {
  id: string;
  admin_username: string;
  actor_username: string;
  action: string;
  delta_deposit: number;
  balance_after: number;
  comment: string;
  created_at: string;
}

export interface AuditLog {
  id: string;
  admin_username: string;
  action: string;
  entity_type: string;
  entity_id: string;
  details: Record<string, string>;
  ip_address: string;
  created_at: string;
}

export interface VSADef {
  id?: string;
  vendor_name: string;
  vendor_id: number;
  attr_name: string;
  attr_id: number;
  data_type: string;
  description?: string;
}

export interface IBSngRestoreReport {
  dry_run: boolean;
  format_detected: string;
  admins_found: number;
  admins_imported: number;
  ras_found: number;
  ras_imported: number;
  ip_pools_found: number;
  ip_pools_imported: number;
  charges_found: number;
  charges_imported: number;
  groups_found: number;
  groups_imported: number;
  users_found: number;
  users_imported: number;
  users_updated: number;
  users_skipped: number;
  saves_found: number;
  saves_imported: number;
  cdrs_found: number;
  cdrs_imported: number;
  sample_groups?: string[];
  sample_users?: string[];
  warnings?: string[];
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(val >= 100 ? 0 : 2)} ${units[idx]}`;
}

export function formatDuration(sec: number): string {
  if (!sec || sec <= 0) return "0s";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = sec % 60;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

export function formatTrafficMode(mode: string): string {
  switch (mode) {
    case "unlimited":
      return "نامحدود (Unlimited)";
    case "monthly":
      return "ترافیک ماهانه (ریست خودکار)";
    case "total":
      return "ترافیک کل (حجمی)";
    case "monthly_and_total":
      return "ماهانه + حجم کل";
    default:
      return "ارث‌بری از گروه";
  }
}

export async function apiFetch<T>(
  path: string,
  token: string | null,
  init?: RequestInit
): Promise<T> {
  const headers: Record<string, string> = {
    ...(init?.body instanceof FormData ? {} : { "Content-Type": "application/json" }),
    ...(init?.headers as Record<string, string>),
  };
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }
  const res = await fetch(`${getApiBase()}${path}`, {
    ...init,
    headers,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data as T;
}
