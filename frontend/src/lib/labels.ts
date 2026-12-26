/* 枚举值到中文文案的映射 */

export const SOURCE_LABELS: Record<string, string> = {
  ai: 'AI 搜索',
  search: '自然搜索',
  direct: '直接访问',
  social: '社交媒体',
  external: '外部引荐',
};

export const SOURCE_ORDER = ['AI 搜索', '自然搜索', '直接访问', '社交媒体', '外部引荐'];

export const DEVICE_LABELS: Record<string, string> = {
  desktop: '桌面设备',
  mobile: '移动设备',
  tablet: '平板设备',
  bot: '机器人',
  other: '其他设备',
};

export const INTENT_LABELS: Record<string, string> = {
  informational: '信息型',
  commercial: '商业型',
  transactional: '交易型',
  brand: '品牌型',
};

export const EVENT_LABELS: Record<string, string> = {
  pageview: '浏览',
  click: '点击',
  conversion: '转化',
};

export const ARTICLE_STATUS_LABELS: Record<string, string> = {
  draft: '草稿',
  published: '已发布',
  failed: '生成失败',
};

export const KEYWORD_STATUS_LABELS: Record<string, string> = {
  active: '启用',
  paused: '已暂停',
};

export const LINK_STATUS_LABELS: Record<string, string> = {
  active: '启用',
  disabled: '已停用',
};

export const JOB_STATUS_LABELS: Record<string, string> = {
  pending: '等待中',
  running: '进行中',
  done: '已完成',
  failed: '失败',
};

export const RUNTIME_LABELS: Record<string, string> = {
  docker: 'Docker 容器',
  binary: '二进制程序',
};

export const UPDATE_MODE_LABELS: Record<string, string> = {
  docker: 'Docker 自动重建',
  binary: '二进制自动替换',
  manual: '手动更新（不支持一键更新）',
  none: '不支持自动更新',
  unsupported: '不支持自动更新',
};

export const SUBMISSION_MODE_LABELS: Record<string, string> = {
  auto: '自动触发',
  manual: '手动提交',
  scheduled: '定时补提',
  test: '连通测试',
};

export const SUBMISSION_STATUS_LABELS: Record<string, string> = {
  success: '成功',
  failed: '失败',
};

export const SUBMISSION_ENGINE_NAMES: Record<string, string> = {
  indexnow: 'IndexNow',
  baidu_js: '百度自动推送 JS',
  baidu_api: '百度普通收录 API',
  bing_api: 'Bing URL Submission API',
  google_indexing: 'Google Indexing API',
  so360: '360 搜索主动推送',
  custom_webhook: '自定义 Webhook',
};

export function submissionEngineLabel(id: string): string {
  return SUBMISSION_ENGINE_NAMES[id] || id || '未知引擎';
}

export function formatDelta(value: number | null | undefined): string {
  if (value === null || value === undefined) return '—';
  const v = Number(value);
  if (!Number.isFinite(v)) return '—';
  const sign = v > 0 ? '+' : '';
  return `${sign}${v.toFixed(1)}%`;
}

export function prettyUrl(url: string): string {
  return (url || '').replace(/^https?:\/\//i, '').replace(/\/$/, '');
}

export function sourceLabel(source: string): string {
  return SOURCE_LABELS[source] || source || '直接访问';
}
