import type { SubmissionLog, SubmissionTimeseriesPoint } from './types';

export type { Paged, RangeKey, SubmissionLog } from './types';
/* 业务数据与统计类型（对齐 docs/CONTRACT.md 第 5 节，及 SUBMISSIONS_CONTRACT 第 4.3 节） */

export type KeywordIntent = 'informational' | 'commercial' | 'transactional' | 'brand';
export type KeywordStatus = 'active' | 'paused';
export type ArticleStatus = 'draft' | 'published' | 'failed';

export interface Keyword {
  id: number;
  keyword: string;
  intent: KeywordIntent | string;
  target_url: string;
  priority: number;
  status: KeywordStatus | string;
  locale: string;
  article_count: number;
  created_at: string;
  updated_at: string;
}

export interface KeywordInput {
  keyword: string;
  intent?: string;
  target_url?: string;
  priority?: number;
  locale?: string;
  status?: string;
}

export interface BatchGenerateRequest {
  ids?: number[];
  status?: 'active';
  limit?: number;
}

export interface FAQItem {
  q: string;
  a: string;
}

export interface ArticleListItem {
  id: number;
  title: string;
  slug: string;
  keyword: string;
  keyword_id: number | null;
  status: ArticleStatus | string;
  word_count: number;
  reading_minutes: number;
  model: string;
  target_url: string;
  views: number;
  clicks: number;
  created_at: string;
  updated_at: string;
  published_at: string | null;
}

export interface Article extends ArticleListItem {
  meta_description: string;
  excerpt: string;
  content_md: string;
  content_html: string;
  faq: FAQItem[];
  schema_json: unknown;
  error: string;
}

export interface ArticleUpdate {
  title?: string;
  meta_description?: string;
  excerpt?: string;
  content_md?: string;
  faq?: FAQItem[];
  target_url?: string;
}

export interface GenerateRequest {
  keyword?: string;
  keyword_id?: number;
  title?: string;
  angle?: string;
  tone?: string;
  length?: 'short' | 'medium' | 'long';
  auto_publish?: boolean;
}

export interface LinkItem {
  id: number;
  slug: string;
  target_url: string;
  title: string;
  redirect_type: number;
  utm_source: string;
  utm_medium: string;
  utm_campaign: string;
  status: string;
  expires_at: string | null;
  clicks: number;
  last_click_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface LinkInput {
  slug?: string;
  target_url: string;
  title?: string;
  redirect_type?: number;
  utm_source?: string;
  utm_medium?: string;
  utm_campaign?: string;
  expires_at?: string | null;
  status?: string;
}

export interface DashboardKpis {
  pv: number;
  uv: number;
  clicks: number;
  articles: number;
  published: number;
  keywords: number;
  ai_pv: number;
  ai_share: number;
  ctr: number;
}

export interface DashboardDeltas {
  pv: number | null;
  uv: number | null;
  clicks: number | null;
}

export interface TimeseriesPoint {
  date: string;
  pv: number;
  uv: number;
  clicks: number;
}

export interface SourceStat {
  name: string;
  value: number;
  pct: number;
}

export interface EngineStat {
  name: string;
  value: number;
  pct: number;
}

export interface TopArticle {
  id: number;
  title: string;
  views: number;
  clicks: number;
}

export interface TopLink {
  id: number;
  slug: string;
  title: string;
  target_url: string;
  clicks: number;
}

export interface TopKeyword {
  keyword: string;
  articles: number;
  views: number;
  clicks: number;
}

export interface RecentArticle {
  id: number;
  title: string;
  keyword: string;
  status: string;
  created_at: string;
}

export interface RecentVisit {
  ts: string;
  path: string;
  source: string;
  engine: string;
  referer: string;
}

export interface DashboardSubmissionEngine {
  name: string;
  success: number;
  failed: number;
}

export interface DashboardSubmissions {
  urls: number;
  success: number;
  failed: number;
  success_rate: number;
  engines: DashboardSubmissionEngine[];
  recent: SubmissionLog[];
  /** 可选扩展：后端若提供按天趋势则优先使用，否则由 recent 汇总 */
  timeseries?: SubmissionTimeseriesPoint[];
}

export interface DashboardOverview {
  range: string;
  kpis: DashboardKpis;
  deltas: DashboardDeltas;
  timeseries: TimeseriesPoint[];
  sources: SourceStat[];
  engines: EngineStat[];
  top_articles: TopArticle[];
  top_links: TopLink[];
  top_keywords: TopKeyword[];
  recent_articles: RecentArticle[];
  recent_visits: RecentVisit[];
  /** 向后兼容：旧版后端不返回该字段 */
  submissions?: DashboardSubmissions;
}

export interface RefererStat {
  domain: string;
  value: number;
}

export interface DeviceStat {
  name: string;
  value: number;
}

export interface TopPage {
  path: string;
  views: number;
  clicks: number;
  unique: number;
}

export interface AnalyticsSources {
  sources: SourceStat[];
  engines: EngineStat[];
  referers: RefererStat[];
  devices: DeviceStat[];
  top_pages: TopPage[];
}

export interface Visit {
  id: number;
  ts: string;
  event: string;
  path: string;
  title: string;
  referer: string;
  source: string;
  engine: string;
  device: string;
  visitor_id: string;
  country: string;
  article_id: number | null;
  link_id: number | null;
}
