/* HTTP 底座：token、统一请求、错误归一化、SSE 流读取 */

import type { Article, GenerateRequest } from './types-data';

const API_BASE = '/api/v1';
const TOKEN_KEY = 'polaris.token';

export function getToken(): string | null {
  try {
    return localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function setToken(token: string): void {
  try {
    localStorage.setItem(TOKEN_KEY, token);
  } catch {
    /* ignore */
  }
}

export function clearToken(): void {
  try {
    localStorage.removeItem(TOKEN_KEY);
  } catch {
    /* ignore */
  }
}

export class ApiError extends Error {
  status: number;
  code?: string;

  constructor(message: string, status = 0, code?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

export type QueryValue = string | number | boolean | null | undefined;

export function buildQuery(params?: Record<string, QueryValue>): string {
  if (!params) return '';
  const sp = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value === undefined || value === null || value === '') return;
    sp.append(key, String(value));
  });
  const qs = sp.toString();
  return qs ? `?${qs}` : '';
}

function notifyUnauthorized(): void {
  if (getToken()) {
    clearToken();
    window.dispatchEvent(new Event('polaris:unauthorized'));
  }
}

async function parseError(res: Response): Promise<ApiError> {
  let message = '';
  let code: string | undefined;
  try {
    const data = (await res.json()) as { error?: unknown; code?: unknown };
    if (data && typeof data.error === 'string') message = data.error;
    if (data && typeof data.code === 'string') code = data.code;
  } catch {
    /* 非 JSON 响应 */
  }
  if (!message) {
    if (res.status === 401) message = '登录已过期，请重新登录';
    else if (res.status === 403) message = '没有权限执行此操作';
    else if (res.status === 404) message = '请求的资源不存在';
    else if (res.status === 409) message = '数据冲突，请检查后重试';
    else if (res.status === 429) message = '操作过于频繁，请稍后再试';
    else if (res.status >= 500) message = '服务暂时不可用，请稍后重试';
    else message = `请求失败（${res.status}）`;
  }
  return new ApiError(message, res.status, code);
}

export interface RequestOptions {
  method?: string;
  body?: unknown;
  query?: Record<string, QueryValue>;
  signal?: AbortSignal;
  timeout?: number;
  auth?: boolean;
}

export async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const { method = 'GET', body, query, signal, timeout, auth = true } = opts;
  const url = `${API_BASE}${path}${buildQuery(query)}`;

  const headers: Record<string, string> = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const token = auth ? getToken() : null;
  if (token) headers.Authorization = `Bearer ${token}`;

  const controller = new AbortController();
  let timedOut = false;
  let timer: number | undefined;
  const onCallerAbort = () => controller.abort();
  if (signal) {
    if (signal.aborted) controller.abort();
    else signal.addEventListener('abort', onCallerAbort, { once: true });
  }
  if (timeout && timeout > 0) {
    timer = window.setTimeout(() => {
      timedOut = true;
      controller.abort();
    }, timeout);
  }

  try {
    const res = await fetch(url, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
      signal: controller.signal,
    });
    if (!res.ok) {
      const err = await parseError(res);
      if (res.status === 401) notifyUnauthorized();
      throw err;
    }
    if (res.status === 204) return undefined as T;
    const text = await res.text();
    if (!text) return undefined as T;
    try {
      return JSON.parse(text) as T;
    } catch {
      throw new ApiError('服务返回了无法解析的数据', res.status, 'bad_response');
    }
  } catch (err) {
    if (err instanceof ApiError) throw err;
    if (timedOut) throw new ApiError('请求超时，请稍后重试', 0, 'timeout');
    if (err instanceof Error && err.name === 'AbortError') throw err;
    throw new ApiError('网络连接失败，请检查网络后重试', 0, 'network');
  } finally {
    if (timer) window.clearTimeout(timer);
    signal?.removeEventListener('abort', onCallerAbort);
  }
}

/**
 * 流式生成文章：fetch + ReadableStream 解析 SSE
 * 事件：delta / done / error
 */
export async function streamGenerate(
  body: GenerateRequest,
  opts: { signal?: AbortSignal; onDelta?: (text: string) => void; onFallback?: (reason: string) => void } = {},
): Promise<Article> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    Accept: 'text/event-stream',
  };
  const token = getToken();
  if (token) headers.Authorization = `Bearer ${token}`;

  const fallbackGenerate = async (): Promise<Article> => {
    opts.onFallback?.('流式连接中断，已自动切换为普通模式生成');
    const payload = await request<unknown>('/articles/generate', {
      method: 'POST',
      body,
      timeout: 180000,
      signal: opts.signal,
    });
    const fallbackArticle =
      payload && typeof payload === 'object' && 'article' in payload
        ? (payload as { article: Article }).article
        : (payload as Article);
    if (!fallbackArticle || !fallbackArticle.id) throw new ApiError('生成结果无效', 0, 'bad_response');
    return fallbackArticle;
  };

  let res: Response;
  try {
    res = await fetch(`${API_BASE}/articles/generate/stream`, {
      method: 'POST',
      headers,
      body: JSON.stringify(body),
      signal: opts.signal,
    });
  } catch (err) {
    if (err instanceof Error && err.name === 'AbortError') throw err;
    if (!opts.signal?.aborted) {
      try {
        return await fallbackGenerate();
      } catch {
        /* 回退也失败时保留原始流连接错误 */
      }
    }
    throw new ApiError('网络连接失败，请检查网络后重试', 0, 'network');
  }

  if (!res.ok) {
    if (res.status >= 500 && !opts.signal?.aborted) {
      try {
        return await fallbackGenerate();
      } catch {
        /* 回退也失败时保留原始错误 */
      }
    }
    const err = await parseError(res);
    if (res.status === 401) notifyUnauthorized();
    throw err;
  }
  if (!res.body) {
    try {
      return await fallbackGenerate();
    } catch {
      throw new ApiError('当前浏览器不支持流式响应', 0, 'no_stream');
    }
  }

  const reader = res.body.getReader();
  const decoder = new TextDecoder('utf-8');
  let lineBuf = '';
  const dataLines: string[] = [];
  let article: Article | null = null;
  let streamError: string | null = null;
  let received = 0;

  const handlePayload = (payload: string) => {
    if (!payload || payload === '[DONE]') {
      return;
    }
    let evt: { type?: string; text?: string; message?: string; article?: Article };
    try {
      evt = JSON.parse(payload);
    } catch {
      return;
    }
    if (evt.type === 'delta' && typeof evt.text === 'string' && evt.text) {
      received += evt.text.length;
      opts.onDelta?.(evt.text);
    } else if (evt.type === 'done' && evt.article) {
      article = evt.article;
    } else if (evt.type === 'error') {
      streamError = evt.message || '生成失败，请重试';
    }
  };

  const flush = () => {
    if (!dataLines.length) return;
    const payload = dataLines.join('\n');
    dataLines.length = 0;
    handlePayload(payload);
  };

  const processLine = (rawLine: string) => {
    const line = rawLine.replace(/\r$/, '');
    if (line === '') {
      flush();
    } else if (line.startsWith('data:')) {
      dataLines.push(line.slice(5).replace(/^ /, ''));
    }
    // 其他 SSE 字段（event/id/retry/注释）忽略
  };

  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      lineBuf += decoder.decode(value, { stream: true });
      let nl = lineBuf.indexOf('\n');
      while (nl !== -1) {
        processLine(lineBuf.slice(0, nl));
        lineBuf = lineBuf.slice(nl + 1);
        nl = lineBuf.indexOf('\n');
      }
    }
    lineBuf += decoder.decode();
    if (lineBuf.length > 0) processLine(lineBuf);
    flush();
  } catch (err) {
    try {
      await reader.cancel();
    } catch {
      /* ignore */
    }
    if (err instanceof Error && err.name === 'AbortError') throw err;
    // Some browser preview tunnels / proxies terminate SSE streams early.
    // If no delta arrived, transparently retry via the non-streaming endpoint.
    if (received === 0 && !opts.signal?.aborted) {
      try {
        return await fallbackGenerate();
      } catch (fallbackErr) {
        if (fallbackErr instanceof ApiError) throw fallbackErr;
      }
    }
    throw new ApiError('生成连接中断：上游 AI 服务或反向代理断开连接，请重试；持续出现请检查 AI 的 max_tokens 与代理超时设置', 0, 'network');
  }

  if (streamError) throw new ApiError(streamError, 0, 'stream_error');
  if (!article) throw new ApiError('生成中断，未收到完整结果，请重试', 0, 'stream_incomplete');
  return article;
}
