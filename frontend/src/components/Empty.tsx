import type { ReactNode } from 'react';

interface EmptyProps {
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
  compact?: boolean;
}

function CompassArt() {
  return (
    <svg className="empty-art" viewBox="0 0 64 64" fill="none" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <circle cx="32" cy="32" r="22" opacity="0.28" />
      <circle cx="32" cy="32" r="21" strokeDasharray="2 5" opacity="0.65" />
      <path d="M32 13l4.6 14.4L51 32l-14.4 4.6L32 51l-4.6-14.4L13 32l14.4-4.6z" />
      <circle cx="32" cy="32" r="2.6" fill="currentColor" stroke="none" />
    </svg>
  );
}

export function Empty({ title, description, action, compact = false }: EmptyProps) {
  return (
    <div className={`empty ${compact ? 'empty--compact' : ''}`}>
      {!compact && <CompassArt />}
      <div className="empty-title">{title}</div>
      {description && <div className="empty-desc">{description}</div>}
      {action && <div className="empty-actions">{action}</div>}
    </div>
  );
}
