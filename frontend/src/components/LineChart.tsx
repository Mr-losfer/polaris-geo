import { useEffect, useRef, useState } from 'react';
import type { TimeseriesPoint } from '../lib/types-data';
import { formatCompact, formatNumber, formatShortDate } from '../lib/format';
import { Empty } from './Empty';

export type TrendMetric = 'pv' | 'uv' | 'clicks';

const METRIC_LABELS: Record<TrendMetric, string> = {
  pv: '访问量',
  uv: '独立访客',
  clicks: '跳转点击',
};

function niceStep(raw: number): number {
  if (!Number.isFinite(raw) || raw <= 0) return 1;
  const mag = Math.pow(10, Math.floor(Math.log10(raw)));
  const norm = raw / mag;
  const mult = norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 5 ? 5 : 10;
  return Math.max(1, Math.round(mult * mag));
}

interface LineChartProps {
  data: TimeseriesPoint[];
  metric: TrendMetric;
}

export function LineChart({ data, metric }: LineChartProps) {
  const wrapRef = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  const [hover, setHover] = useState<number | null>(null);

  useEffect(() => {
    const el = wrapRef.current;
    if (!el) return;
    const update = () => setWidth(el.clientWidth);
    update();
    if (typeof ResizeObserver !== 'undefined') {
      const ro = new ResizeObserver(update);
      ro.observe(el);
      return () => ro.disconnect();
    }
    window.addEventListener('resize', update);
    return () => window.removeEventListener('resize', update);
  }, []);

  useEffect(() => {
    setHover(null);
  }, [metric, data]);

  const compact = width > 0 && width < 560;
  const n = data.length;
  const values = data.map((d) => Number(d[metric]) || 0);
  const total = values.reduce((a, b) => a + b, 0);

  if (n === 0 || total === 0) {
    return (
      <div className="chart-empty">
        <Empty
          compact
          title={`暂无${METRIC_LABELS[metric]}数据`}
          description="该时间段内还没有相关记录，产生访问后会自动显示趋势。"
        />
      </div>
    );
  }

  const w = Math.max(width || 720, 280);
  const h = compact ? 240 : 300;
  const m = { top: 14, right: 14, bottom: 28, left: compact ? 36 : 46 };
  const iw = Math.max(10, w - m.left - m.right);
  const ih = h - m.top - m.bottom;
  const maxV = Math.max(...values, 0);
  const step = niceStep(maxV / 3);
  const yMax = step * 3;
  const ticks = [0, step, step * 2, step * 3];
  const xAt = (i: number) => (n === 1 ? m.left + iw / 2 : m.left + (i / (n - 1)) * iw);
  const yAt = (v: number) => m.top + ih - (v / yMax) * ih;
  const linePath = data
    .map((_, i) => `${i === 0 ? 'M' : 'L'}${xAt(i).toFixed(2)},${yAt(values[i]).toFixed(2)}`)
    .join(' ');

  const maxLabels = compact ? 4 : 7;
  const labelStep = Math.max(1, Math.ceil((n - 1) / (maxLabels - 1)));
  const labelIdx: number[] = [];
  for (let i = 0; i < n; i += labelStep) labelIdx.push(i);
  if (labelIdx[labelIdx.length - 1] !== n - 1) {
    if (n - 1 - labelIdx[labelIdx.length - 1] >= labelStep * 0.55) labelIdx.push(n - 1);
    else labelIdx[labelIdx.length - 1] = n - 1;
  }

  const handleMove = (clientX: number) => {
    const el = wrapRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const ratio = Math.min(1, Math.max(0, (clientX - rect.left - m.left) / iw));
    setHover(n === 1 ? 0 : Math.round(ratio * (n - 1)));
  };

  const hoverValue = hover !== null ? values[hover] : 0;
  const hoverX = hover !== null ? xAt(hover) : 0;
  const hoverY = hover !== null ? yAt(hoverValue) : 0;
  const tooltipLeft = Math.min(Math.max(hoverX, 66), w - 66);

  return (
    <div className="chart-wrap" ref={wrapRef} style={{ height: h }}>
      <svg
        className="chart-svg"
        width={w}
        height={h}
        viewBox={`0 0 ${w} ${h}`}
        role="img"
        aria-label={`${METRIC_LABELS[metric]}趋势`}
      >
        {ticks.map((t) => (
          <g key={t}>
            <line x1={m.left} x2={m.left + iw} y1={yAt(t)} y2={yAt(t)} stroke="var(--line)" strokeWidth="1" />
            <text x={m.left - 8} y={yAt(t) + 4} textAnchor="end" className="chart-axis-text">
              {formatCompact(t)}
            </text>
          </g>
        ))}
        {labelIdx.map((i) => (
          <text
            key={i}
            x={xAt(i)}
            y={h - 8}
            textAnchor={n === 1 ? 'middle' : i === 0 ? 'start' : i === n - 1 ? 'end' : 'middle'}
            className="chart-axis-text"
          >
            {formatShortDate(data[i].date)}
          </text>
        ))}
        <path d={linePath} fill="none" stroke="var(--brand)" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
        {n === 1 && <circle cx={xAt(0)} cy={yAt(values[0])} r="3.5" fill="var(--brand)" />}
        {hover !== null && (
          <g>
            <line
              x1={hoverX}
              x2={hoverX}
              y1={m.top}
              y2={m.top + ih}
              stroke="var(--line-strong)"
              strokeWidth="1"
              strokeDasharray="3 3"
            />
            <circle cx={hoverX} cy={hoverY} r="4.5" fill="var(--surface)" stroke="var(--brand)" strokeWidth="2" />
          </g>
        )}
        <rect
          x={m.left}
          y={m.top}
          width={iw}
          height={ih}
          fill="transparent"
          onMouseMove={(e) => handleMove(e.clientX)}
          onMouseLeave={() => setHover(null)}
          onTouchStart={(e) => handleMove(e.touches[0].clientX)}
          onTouchMove={(e) => handleMove(e.touches[0].clientX)}
          onTouchEnd={() => setHover(null)}
        />
      </svg>
      {hover !== null && hover < n && (
        <div className="chart-tooltip" style={{ left: tooltipLeft, top: Math.max(hoverY - 12, 48) }}>
          <div className="chart-tooltip-date">{data[hover].date}</div>
          <div className="chart-tooltip-value">
            <span className="chart-tooltip-dot" />
            {METRIC_LABELS[metric]}
            <strong>{formatNumber(hoverValue)}</strong>
          </div>
        </div>
      )}
    </div>
  );
}
