import type { ReactNode } from 'react';

interface CardProps {
  title?: ReactNode;
  subtitle?: ReactNode;
  action?: ReactNode;
  children?: ReactNode;
  className?: string;
  table?: boolean;
}

export function Card({ title, subtitle, action, children, className = '', table = false }: CardProps) {
  return (
    <section className={`card ${table ? 'card--table' : ''} ${className}`}>
      {(title || action) && (
        <div className="card-head">
          <div>
            {title && <h2 className="card-title">{title}</h2>}
            {subtitle && <div className="card-sub">{subtitle}</div>}
          </div>
          {action && <div className="card-action">{action}</div>}
        </div>
      )}
      {table ? children : <div className="card-body">{children}</div>}
    </section>
  );
}
