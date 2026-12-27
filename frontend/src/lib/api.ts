/* 按契约封装的全部 API 调用 */

import { ApiError, request } from './http';
import type {
  AIConfig,
  AIConfigUpdate,
  AITestRequest,
  AITestResult,
  AuthResponse,
  Job,
  Paged,
  RangeKey,
  SiteSettings,
  SubmissionEngineInfo,
  SubmissionLog,
  SubmissionLogParams,
  SubmissionOverview,
  SubmissionSettings,
  SubmissionSettingsUpdate,
  SubmissionSubmitReq,
  EngineTestResult,
  SystemInfo,
  SystemStatus,
  UpdateApplyResult,
  UpdateCheck,
  UpdateHistoryItem,
  UpdateJob,
  UpdateSettings,
  UpdateSettingsUpdate,
  User,
  VerifyFile,
} from './types';
import type {
  AnalyticsSources,
  Article,
  ArticleListItem,
  ArticleUpdate,
  BatchGenerateRequest,
  DashboardOverview,
  GenerateRequest,
  Keyword,
  KeywordInput,
  LinkInput,
  LinkItem,
  Visit,
} from './types-data';

export { ApiError, streamGenerate, getToken, setToken, clearToken } from './http';

function unwrapArticle(res: unknown): Article {
  if (res && typeof res === 'object' && 'article' in res) {
    const inner = (res as { article?: Article }).article;
    if (inner) return inner;
  }
  return res as Article;
}

function normalizeMe(res: unknown): User {
  if (res && typeof res === 'object' && 'user' in res) {
    const inner = (res as { user?: User }).user;
    if (inner) return inner;
  }
  return res as User;
}

export interface KeywordListParams {
  q?: string;
  status?: string;
  page?: number;
  page_size?: number;
}

export interface ArticleListParams {
  q?: string;
  status?: string;
  keyword_id?: number;
  page?: number;
  page_size?: number;
}

export interface LinkListParams {
  q?: string;
  page?: number;
  page_size?: number;
}

export interface VisitListParams {
  range?: RangeKey;
  source?: string;
  engine?: string;
  event?: string;
  page?: number;
  page_size?: number;
}

export const api = {
  system: {
    status: () => request<SystemStatus>('/system/status', { auth: false, timeout: 15000 }),
    info: () => request<SystemInfo>('/system/info'),
    updateCheck: () => request<UpdateCheck>('/system/updates/check', { timeout: 30000 }),
    updateApply: (version?: string) =>
      request<UpdateApplyResult>('/system/updates/apply', {
        method: 'POST',
        body: version ? { version } : {},
        timeout: 20000,
      }),
    updateJob: (id: number | string) =>
      request<UpdateJob>(`/system/updates/jobs/${id}`, { timeout: 10000 }),
    updateHistory: () => request<{ items: UpdateHistoryItem[] }>('/system/updates/history'),
  },

  auth: {
    setup: (username: string, password: string) =>
      request<AuthResponse>('/auth/setup', {
        method: 'POST',
        body: { username, password },
        auth: false,
      }),
    login: (username: string, password: string) =>
      request<AuthResponse>('/auth/login', {
        method: 'POST',
        body: { username, password },
        auth: false,
      }),
    me: async () => normalizeMe(await request<unknown>('/auth/me')),
    changePassword: (old_password: string, new_password: string) =>
      request<{ ok: boolean }>('/auth/change-password', {
        method: 'POST',
        body: { old_password, new_password },
      }),
  },

  settings: {
    getSite: () => request<SiteSettings>('/settings/site'),
    putSite: (body: Partial<SiteSettings>) => request<SiteSettings>('/settings/site', { method: 'PUT', body }),
    getAI: () => request<AIConfig>('/settings/ai'),
    putAI: (body: AIConfigUpdate) => request<AIConfig>('/settings/ai', { method: 'PUT', body }),
    getUpdate: () => request<UpdateSettings>('/settings/update'),
    putUpdate: (body: UpdateSettingsUpdate) =>
      request<UpdateSettings>('/settings/update', { method: 'PUT', body }),
    getSubmissions: () => request<SubmissionSettings>('/settings/submissions'),
    putSubmissions: (body: SubmissionSettingsUpdate) =>
      request<SubmissionSettings>('/settings/submissions', { method: 'PUT', body }),
  },

  siteVerifyFiles: {
    list: () => request<{ items: VerifyFile[] }>('/site/verify-files'),
    create: (body: { name: string; content: string }) =>
      request<{ item: VerifyFile }>('/site/verify-files', { method: 'POST', body }),
    remove: (name: string) =>
      request<void>(`/site/verify-files/${encodeURIComponent(name)}`, { method: 'DELETE' }),
  },

  ai: {
    test: (body: AITestRequest) => request<AITestResult>('/ai/test', { method: 'POST', body, timeout: 45000 }),
    models: () => request<{ models: string[] }>('/ai/models', { timeout: 30000 }),
  },

  keywords: {
    list: (params: KeywordListParams) => request<Paged<Keyword>>('/keywords', { query: { ...params } }),
    create: (body: KeywordInput) => request<Keyword>('/keywords', { method: 'POST', body }),
    bulk: (keywords: string) =>
      request<{ created: number; skipped: number }>('/keywords/bulk', { method: 'POST', body: { keywords } }),
    update: (id: number, body: Partial<KeywordInput>) =>
      request<Keyword>(`/keywords/${id}`, { method: 'PUT', body }),
    remove: (id: number) => request<void>(`/keywords/${id}`, { method: 'DELETE' }),
    batchGenerate: (body: BatchGenerateRequest) =>
      request<{ job_id: number }>('/keywords/batch-generate', { method: 'POST', body }),
    /** 单条同步生成；若后端未提供 /keywords/:id/generate 则回退到契约端点 /articles/generate */
    generate: async (id: number): Promise<Article> => {
      try {
        const res = await request<unknown>(`/keywords/${id}/generate`, { method: 'POST', timeout: 180000 });
        return unwrapArticle(res);
      } catch (err) {
        if (err instanceof ApiError && (err.status === 404 || err.status === 405)) {
          const res = await request<unknown>('/articles/generate', {
            method: 'POST',
            body: { keyword_id: id },
            timeout: 180000,
          });
          return unwrapArticle(res);
        }
        throw err;
      }
    },
  },

  articles: {
    list: (params: ArticleListParams) => request<Paged<ArticleListItem>>('/articles', { query: { ...params } }),
    get: (id: number) => request<Article>(`/articles/${id}`),
    update: async (id: number, body: ArticleUpdate) =>
      unwrapArticle(await request<unknown>(`/articles/${id}`, { method: 'PUT', body })),
    remove: (id: number) => request<void>(`/articles/${id}`, { method: 'DELETE' }),
    publish: async (id: number) =>
      unwrapArticle(await request<unknown>(`/articles/${id}/publish`, { method: 'POST' })),
    unpublish: async (id: number) =>
      unwrapArticle(await request<unknown>(`/articles/${id}/unpublish`, { method: 'POST' })),
    generate: async (body: GenerateRequest) =>
      unwrapArticle(await request<unknown>('/articles/generate', { method: 'POST', body, timeout: 180000 })),
    /** 异步生成：立即返回 job_id，避免长连接被代理或预览通道切断 */
    generateAsync: (body: GenerateRequest) =>
      request<{ job_id: number; status: string; message: string }>('/articles/generate/async', {
        method: 'POST',
        body,
      }),
  },

  links: {
    list: (params: LinkListParams) => request<Paged<LinkItem>>('/links', { query: { ...params } }),
    create: (body: LinkInput) => request<LinkItem>('/links', { method: 'POST', body }),
    update: (id: number, body: Partial<LinkInput>) => request<LinkItem>(`/links/${id}`, { method: 'PUT', body }),
    remove: (id: number) => request<void>(`/links/${id}`, { method: 'DELETE' }),
  },

  dashboard: {
    overview: (range: RangeKey) => request<DashboardOverview>('/dashboard/overview', { query: { range } }),
  },

  analytics: {
    sources: (range: RangeKey) => request<AnalyticsSources>('/analytics/sources', { query: { range } }),
    visits: (params: VisitListParams) => request<Paged<Visit>>('/analytics/visits', { query: { ...params } }),
  },

  jobs: {
    get: (id: number | string) => request<Job>(`/jobs/${id}`),
  },

  submissions: {
    submit: (body: SubmissionSubmitReq) =>
      request<{ job_id: number }>('/submissions/submit', { method: 'POST', body, timeout: 30000 }),
    job: (id: number | string) => request<Job>(`/submissions/jobs/${id}`),
    testEngine: (engine: string) =>
      request<EngineTestResult>(`/submissions/engines/${encodeURIComponent(engine)}/test`, {
        method: 'POST',
        timeout: 45000,
      }),
    overview: (range: RangeKey) => request<SubmissionOverview>('/submissions/overview', { query: { range } }),
    logs: (params: SubmissionLogParams) =>
      request<Paged<SubmissionLog>>('/submissions/logs', { query: { ...params } }),
  },
};

export type {
  Article,
  ArticleListItem,
  Keyword,
  LinkItem,
  Visit,
  DashboardOverview,
  AnalyticsSources,
  SubmissionEngineInfo,
  SubmissionSettings,
  SubmissionOverview,
  SubmissionLog,
  SubmissionSubmitReq,
  EngineTestResult,
};
