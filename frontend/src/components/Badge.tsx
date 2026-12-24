import type { ReactNode } from 'react';
import {
  ARTICLE_STATUS_LABELS,
  JOB_STATUS_LABELS,
  KEYWORD_STATUS_LABELS,
  LINK_STATUS_LABELS,
} from '../lib/labels';

export type BadgeTone = 'neutral' | 'ok' | 'warn' | 'danger' | 'info';

export function Badge({ tone = 'neutral', children, dot = true }: { tone?: BadgeTone; children: ReactNode; dot?: boolean }) {
  return (
    <span className={`badge badge--${tone}`}>
      {dot && <span className="badge-dot" />}
      {children}
    </span>
  );
}

type StatusKind = 'article' | 'keyword' | 'link' | 'job' | 'update';

const STATUS_MAP: Record<StatusKind, Record<string, { label: string; tone: BadgeTone }>> = {
  article: {
    draft: { label: ARTICLE_STATUS_LABELS.draft, tone: 'warn' },
    published: { label: ARTICLE_STATUS_LABELS.published, tone: 'ok' },
    failed: { label: ARTICLE_STATUS_LABELS.failed, tone: 'danger' },
  },
  keyword: {
    active: { label: KEYWORD_STATUS_LABELS.active, tone: 'ok' },
    paused: { label: KEYWORD_STATUS_LABELS.paused, tone: 'warn' },
  },
  link: {
    active: { label: LINK_STATUS_LABELS.active, tone: 'ok' },
    disabled: { label: LINK_STATUS_LABELS.disabled, tone: 'neutral' },
  },
  job: {
    pending: { label: JOB_STATUS_LABELS.pending, tone: 'neutral' },
    running: { label: JOB_STATUS_LABELS.running, tone: 'info' },
    done: { label: JOB_STATUS_LABELS.done, tone: 'ok' },
    failed: { label: JOB_STATUS_LABELS.failed, tone: 'danger' },
  },
  update: {
    pending: { label: JOB_STATUS_LABELS.pending, tone: 'neutral' },
    running: { label: JOB_STATUS_LABELS.running, tone: 'info' },
    done: { label: JOB_STATUS_LABELS.done, tone: 'ok' },
    failed: { label: JOB_STATUS_LABELS.failed, tone: 'danger' },
  },
};

export function StatusBadge({ kind, value }: { kind: StatusKind; value: string }) {
  const item = STATUS_MAP[kind][value] || { label: value || '未知', tone: 'neutral' as BadgeTone };
  return <Badge tone={item.tone}>{item.label}</Badge>;
}
