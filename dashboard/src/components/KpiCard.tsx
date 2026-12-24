import type { CSSProperties, ReactNode } from 'react';

interface PanelProps {
  title?: string;
  subtitle?: string;
  action?: ReactNode;
  className?: string;
  children: ReactNode;
}

export function Panel({ title, subtitle, action, className = '', children }: PanelProps) {
  return (
    <section className={`panel ${className}`.trim()}>
      {(title || subtitle || action) && (
        <div className="panel-header">
          <div>
            {title && <h2 className="panel-title">{title}</h2>}
            {subtitle && <p className="panel-subtitle">{subtitle}</p>}
          </div>
          {action && <div className="panel-action">{action}</div>}
        </div>
      )}
      {children}
    </section>
  );
}

interface KpiCardProps {
  label: string;
  value: string;
  detail?: ReactNode;
  accent: string;
  hint?: string;
}

export function KpiCard({ label, value, detail, accent, hint }: KpiCardProps) {
  return (
    <article
      className="kpi-card"
      style={{ '--card-accent': accent } as CSSProperties}
      title={hint}
    >
      <div className="kpi-label-row">
        <span className="kpi-dot" />
        <span className="kpi-label">{label}</span>
      </div>
      <div className="kpi-value">{value}</div>
      {detail && <div className="kpi-detail">{detail}</div>}
    </article>
  );
}
