export function getApiBase(): string {
  if (process.env.NEXT_PUBLIC_API_URL) {
    return process.env.NEXT_PUBLIC_API_URL;
  }
  if (typeof window !== "undefined") {
    return `${window.location.protocol}//${window.location.hostname}:8080`;
  }
  return "http://localhost:8080";
}

export const API_BASE = getApiBase();

export interface AdminUser {
  id: string;
  username: string;
  full_name: string;
  role: string;
}

export interface DashboardStats {
  total_users: number;
  active_users: number;
  expired_users: number;
  online_sessions: number;
  total_ras: number;
  active_ras: number;
  total_groups: number;
  total_plans: number;
  recent_auth_accepts: number;
  recent_auth_rejects: number;
  live_upload_bytes: number;
  live_download_bytes: number;
}

export interface User {
  id: string;
  username: string;
  password_plain?: string;
  full_name: string;
  email: string;
  phone: string;
  group_id?: string | null;
  charge_plan_id?: string | null;
  status: string;
  credit_balance: number;
  traffic_limit_bytes: number;
  traffic_used_bytes: number;
  time_limit_seconds: number;
  time_used_seconds: number;
  first_login_at?: string | null;
  expires_at?: string | null;
  simultaneous_use?: number | null;
  download_kbps?: number | null;
  upload_kbps?: number | null;
  static_ip?: string;
  mac_binding?: string;
  comment: string;
  created_at: string;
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
  simultaneous_use?: number | null;
  allowed_ras_ids: string[];
  allowed_protocols: string[];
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

export interface VSADef {
  id?: string;
  vendor_name: string;
  vendor_id: number;
  attr_name: string;
  attr_id: number;
  data_type: string;
  description?: string;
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

export async function apiFetch<T>(
  path: string,
  token: string | null,
  init?: RequestInit
): Promise<T> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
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
