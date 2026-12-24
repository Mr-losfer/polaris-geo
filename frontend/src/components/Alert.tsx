import type { ReactNode } from 'react';
import { Icon } from './Icon';
import type { IconName } from './Icon';

export type AlertKind = 'info' | 'ok' | 'warn' | 'danger';

interface AlertProps {
  kind?: AlertKind;
  title?: ReactNode;
  children?: ReactNode;
  actions?: ReactNode;
  className?: string;
}

export function Alert({ kind = 'info', title, children, actions, className = '' }: AlertProps) {
  const icon: IconName = kind === 'ok' ? 'check' : kind === 'danger' || kind === 'warn' ? 'alert' : 'info';
  return (
    <div className={`alert alert--${kind} ${className}`} role={kind === 'danger' ? 'alert' : undefined}>
      <span className="alert-icon">
        <Icon name={icon} size={16} />
      </span>
      <div className="alert-content">
        {title && <div className="alert-title">{title}</div>}
        {children && <div className="alert-body">{children}</div>}
      </div>
      {actions && <div className="alert-actions">{actions}</div>}
    </div>
  );
}
