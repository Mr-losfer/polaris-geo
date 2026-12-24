import { formatNumber, formatPercent, formatShare } from '../lib/format';
import { SOURCE_ORDER } from '../lib/labels';

export interface BarItem {
  name: string;
  value: number;
}

interface BarListProps {
  items: BarItem[];
  showPct?: boolean;
  formatValue?: (value: number) => string;
}

export function BarList({ items, showPct = false, formatValue = formatNumber }: BarListProps) {
  const list = items.filter((item) => item.value > 0);
  if (!list.length) return null;
  const total = list.reduce((sum, item) => sum + item.value, 0);
  const max = Math.max(...list.map((item) => item.value), 1);
  return (
    <div className="barlist">
      {list.map((item, idx) => {
        const width = Math.max(3, (item.value / max) * 100);
        return (
          <div className="barlist-row" key={`${item.name}-${idx}`}>
            <div className="barlist-meta">
              <span className="barlist-name" title={item.name}>{item.name || '未知'}</span>
              <span className="barlist-value">
                {showPct && <span className="barlist-pct">{formatShare(item.value, total)}</span>}
                <span>{formatValue(item.value)}</span>
              </span>
            </div>
            <div className="barlist-track">
              <div className={`barlist-fill barlist-fill--${Math.min(idx, 4)}`} style={{ width: `${width}%` }} />
            </div>
          </div>
        );
      })}
    </div>
  );
}

interface StackedDistributionProps {
  items: BarItem[];
}

export function StackedDistribution({ items }: StackedDistributionProps) {
  const list = items.filter((item) => item.value > 0);
  const total = list.reduce((sum, item) => sum + item.value, 0);
  if (!total) return null;

  const segClass = (name: string, idx: number) => {
    const order = SOURCE_ORDER.indexOf(name);
    return `seg-${order >= 0 ? order : Math.min(idx, 4)}`;
  };

  return (
    <div>
      <div className="stacked" role="img" aria-label="来源分布">
        {list.map((item, idx) => (
          <div
            key={item.name}
            className={`stacked-seg ${segClass(item.name, idx)}`}
            style={{ flexGrow: item.value, flexBasis: 0 }}
            title={`${item.name} ${formatNumber(item.value)}（${formatPercent(item.value / total)}）`}
          />
        ))}
      </div>
      <div className="legend">
        {list.map((item, idx) => (
          <div className="legend-row" key={item.name}>
            <span className={`legend-dot ${segClass(item.name, idx)}`} />
            <span className="legend-name">{item.name}</span>
            <span className="legend-value">{formatNumber(item.value)}</span>
            <span className="legend-pct">{formatPercent(item.value / total)}</span>
          </div>
        ))}
      </div>
    </div>
  );
}
