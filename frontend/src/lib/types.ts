/* 系统、认证、设置相关类型（对齐 docs/CONTRACT.md 第 5 节） */

export type RangeKey = '7d' | '30d' | '90d';

export interface Paged<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

export interface User {
  id: number;
  username: string;
  role: string;
  created_at: string;
}

export interface AuthResponse {
  token: string;
  user: User;
}

export interface SystemStatus {
  initialized: boolean;
  version: string;
  site_name: string;
  brand_name: string;
}

export interface SystemCounts {
  articles: number;
  keywords: number;
  links: number;
  visits: number;
}

export interface SystemInfo {
  version: string;
  commit: string;
  build_time: string;
  go_version: string;
  uptime_seconds: number;
  db_size_bytes: number;
  counts: SystemCounts;
  runtime: string;
  can_self_update: boolean;
  update_mode: string;
}

export interface UpdateAsset {
  name: string;
  size: number;
  download_url: string;
}

export interface UpdateCheck {
  current_version: string;
  latest_version: string;
  has_update: boolean;
  release_notes: string;
  release_url: string;
  published_at: string;
  assets: UpdateAsset[];
  can_auto_update: boolean;
  update_mode: string;
  checked_at: string;
  error?: string;
}

export interface UpdateHistoryItem {
  id: number;
  from_version: string;
  to_version: string;
  mode: string;
  status: string;
  message: string;
  created_at: string;
}

export interface Job {
  id: number;
  type: string;
  status: string;
  progress: number;
  message: string;
  created_at: string;
  finished_at: string | null;
}

export interface UpdateJob extends Job {
  from_version: string;
  to_version: string;
  mode: string;
}

export interface UpdateApplyResult {
  job_id: number;
  mode: string;
}

export interface SiteSettings {
  site_name: string;
  site_url: string;
  site_description: string;
  brand_name: string;
  brand_aliases: string;
  default_cta: string;
  default_language: string;
  default_author: string;
  default_tone: string;
  tracking_enabled: boolean;
  timezone: string;
}

export interface AIConfig {
  base_url: string;
  api_key: string;
  has_key: boolean;
  model: string;
  temperature: number;
  max_tokens: number;
  system_prompt: string;
  enabled: boolean;
}

export interface AIConfigUpdate {
  base_url: string;
  api_key: string;
  model: string;
  temperature: number;
  max_tokens: number;
  system_prompt: string;
  enabled: boolean;
}

export interface AITestRequest {
  base_url?: string;
  api_key?: string;
  model?: string;
}

export interface AITestResult {
  ok: boolean;
  latency_ms: number;
  models: string[];
  message: string;
}

export interface UpdateSettings {
  repo: string;
  token: string;
  has_token: boolean;
  auto_check: boolean;
  channel: string;
}

export interface UpdateSettingsUpdate {
  repo: string;
  token: string;
  auto_check: boolean;
  channel: string;
}
