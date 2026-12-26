import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Alert } from '../components/Alert';
import { BarList, StackedDistribution } from '../components/BarList';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Empty } from '../components/Empty';
import { Icon } from '../components/Icon';
import { LineChart } from '../components/LineChart';
import type { TrendMetric } from '../components/LineChart';
import { LoadingBar, Skeleton } from '../components/Spinner';
import { PageHeader } from '../components/PageHeader';
import { Segmented } from '../components/Segmented';
import { Sparkline } from '../components/Sparkline';
import { Badge, StatusBadge } from '../components/Badge';
import { api } from '../lib/api';
import type { DashboardOverview, RangeKey, TimeseriesPoint } from '../lib/types-data';
import type { SubmissionLog, SubmissionTimeseriesPoint } from '../lib/types';
import { formatNumber, formatPercent, formatRelative, formatShortDate, hostnameOf, truncate } from '../lib/format';
import { SOURCE_LABELS, SUBMISSION_MODE_LABELS, SUBMISSION_STATUS_LABELS, submissionEngineLabel } from '../lib/labels';
import { useDocumentTitle } from '../lib/hooks';

const RANGE_OPTIONS: { value: RangeKey; label: string }[] = [
  { value: '7d', label: '近 7 天' },
  { value: '30d', label: '近 30 天' },
  { value: '90d', label: '近 90 天' },
];

const TREND_OPTIONS: { value: TrendMetric; label: string }[] = [
  { value: 'pv', label: '访问量' },
  { value: 'uv', label: '独立访客' },
  { value: 'clicks', label: '跳转点击' },
];

const METRIC_TITLES: Record<TrendMetric, string> = {
  pv: '访问量 PV',
  uv: '独立访客 UV',
  clicks: '跳转点击',
};

function Delta({ value }: { value: number | null | undefined }) {
  if (value === null || value === undefined || !Number.isFinite(Number(value))) {
    return <span className="delta delta--flat">—</span>;
  }
  const v = Number(value);
  const dir = v > 0 ? 'up' : v < 0 ? 'down' : 'flat';
  return (
    <span className={`delta delta--${dir}`}>
      {dir !== 'flat' && (
        <Icon name={dir === 'up' ? 'arrow-up' : 'arrow-down'} size={13} strokeWidth={2} />
      )}
      {v > 0 ? '+' : ''}
      {v.toFixed(1)}%
    </span>
  );
}

function sparkValues(series: TimeseriesPoint[], metric: TrendMetric): number[] {
  return series.slice(-30).map((point) => Number(point[metric]) || 0);
}

function niceStep(raw: number): number {
  if (!Number.isFinite(raw) || raw <= 0) return 1;
  const mag = Math.pow(10, Math.floor(Math.log10(raw)));
  const norm = raw / mag;
  const mult = norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 5 ? 5 : 10;
  return Math.max(1, Math.round(mult * mag));
}

function dailyFromRecent(recent: SubmissionLog[]): SubmissionTimeseriesPoint[] {
  const map = new Map<string, SubmissionTimeseriesPoint>();
  for (const item of recent) {
    const date = (item.ts || '').slice(0, 10);
    if (!date) continue;
    const point = map.get(date) || { date, success: 0, failed: 0 };
    if (item.status === 'success') point.success += 1;
    else if (item.status === 'failed') point.failed += 1;
    map.set(date, point);
  }
  return Array.from(map.values()).sort((a, b) => a.date.localeCompare(b.date));
}

function SubmissionTrendChart({ points }: { points: SubmissionTimeseriesPoint[] }) {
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

  const data = points.slice(-90);
  const total = data.reduce((sum, p) => sum + (Number(p.success) || 0) + (Number(p.failed) || 0), 0);
  if (data.length === 0 || total === 0) {
    return (
      <div className="chart-empty">
        <Empty compact title="暂无提交趋势" description="产生提交记录后，这里会按日展示成功与失败次数。" />
      </div>
    );
  }

  const w = Math.max(width || 560, 260);
  const h = 210;
  const m = { top: 12, right: 8, bottom: 26, left: 36 };
  const iw = Math.max(10, w - m.left - m.right);
  const ih = h - m.top - m.bottom;
  const maxV = Math.max(...data.map((p) => (Number(p.success) || 0) + (Number(p.failed) || 0)), 0);
  const step = niceStep(maxV / 3);
  const yMax = step * 3;
  const yAt = (v: number) => m.top + ih - (v / yMax) * ih;
  const baseY = m.top + ih;
  const slot = iw / data.length;
  const barW = Math.max(1.5, Math.min(18, slot * 0.64));
  const xAt = (i: number) => m.left + i * slot + (slot - barW) / 2;
  const ticks = [0, step, step * 2, step * 3];

  const maxLabels = w < 480 ? 4 : 7;
  const labelStep = Math.max(1, Math.ceil((data.length - 1) / (maxLabels - 1)));
  const labelIdx: number[] = [];
  for (let i = 0; i < data.length; i += labelStep) labelIdx.push(i);
  if (labelIdx[labelIdx.length - 1] !== data.length - 1) labelIdx.push(data.length - 1);

  const handleMove = (clientX: number) => {
    const el = wrapRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const idx = Math.floor(((clientX - rect.left - m.left) / iw) * data.length);
    setHover(Math.min(data.length - 1, Math.max(0, idx)));
  };
  const hovered = hover !== null ? data[hover] : null;
  const hoverTotal = hovered ? (Number(hovered.success) || 0) + (Number(hovered.failed) || 0) : 0;
  const tooltipLeft = hover !== null ? Math.min(Math.max(xAt(hover) + barW / 2, 70), w - 70) : 0;

  return (
    <div className="chart-wrap" ref={wrapRef} style={{ height: h }}>
      <svg className="chart-svg" width={w} height={h} viewBox={`0 0 ${w} ${h}`} role="img" aria-label="按天提交趋势，蓝色为成功，深灰为失败">
        {ticks.map((t) => (
          <g key={t}>
            <line x1={m.left} x2={m.left + iw} y1={yAt(t)} y2={yAt(t)} stroke="var(--line)" strokeWidth="1" />
            <text x={m.left - 7} y={yAt(t) + 4} textAnchor="end" className="chart-axis-text">
              {formatNumber(t)}
            </text>
          </g>
        ))}
        {labelIdx.map((i) => (
          <text
            key={i}
            x={xAt(i) + barW / 2}
            y={h - 8}
            textAnchor={i === 0 ? 'start' : i === data.length - 1 ? 'end' : 'middle'}
            className="chart-axis-text"
          >
            {formatShortDate(data[i].date)}
          </text>
        ))}
        {data.map((p, i) => {
          const success = Math.max(0, Number(p.success) || 0);
          const failed = Math.max(0, Number(p.failed) || 0);
          const ySuccess = yAt(success);
          const yFailed = yAt(success + failed);
          const x = xAt(i);
          return (
            <g key={p.date}>
              {success > 0 && <rect x={x} y={ySuccess} width={barW} height={Math.max(1, baseY - ySuccess)} fill="var(--brand)" rx={Math.min(2, barW / 2)} />}
              {failed > 0 && <rect x={x} y={yFailed} width={barW} height={Math.max(1, ySuccess - yFailed)} fill="var(--ink)" opacity="0.42" rx={Math.min(2, barW / 2)} />}
            </g>
          );
        })}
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
      {hovered && (
        <div className="chart-tooltip" style={{ left: tooltipLeft, top: Math.max(yAt(hoverTotal) - 8, 40) }}>
          <div className="chart-tooltip-date">{hovered.date}</div>
          <div className="chart-tooltip-value">
            <span className="chart-tooltip-dot" />
            成功
            <strong>{formatNumber(hovered.success)}</strong>
          </div>
          <div className="chart-tooltip-value">
            <span className="chart-tooltip-dot chart-tooltip-dot--dark" />
            失败
            <strong>{formatNumber(hovered.failed)}</strong>
          </div>
        </div>
      )}
    </div>
  );
}

export function Dashboard() {
  const [range, setRange] = useState<RangeKey>('30d');
  const [metric, setMetric] = useState<TrendMetric>('pv');
  const [data, setData] = useState<DashboardOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const reqRef = useRef(0);
  const dataRef = useRef<DashboardOverview | null>(null);
  useDocumentTitle('概览');

  const load = useCallback(async (nextRange: RangeKey, keep = true) => {
    const id = ++reqRef.current;
    if (!keep || !dataRef.current) setLoading(true);
    else setRefreshing(true);
    setError(null);
    try {
      const res = await api.dashboard.overview(nextRange);
      if (id !== reqRef.current) return;
      dataRef.current = res;
      setData(res);
    } catch (err) {
      if (id !== reqRef.current) return;
      setError(err instanceof Error ? err.message : '数据加载失败');
    } finally {
      if (id === reqRef.current) {
        setLoading(false);
        setRefreshing(false);
      }
    }
  }, []);

  useEffect(() => {
    void load(range, true);
  }, [range, load]);

  const handleRange = (next: RangeKey) => {
    if (next === range) return;
    setRange(next);
  };

  const header = (
    <PageHeader
      title="概览"
      description="追踪品牌在 AI 搜索与传统搜索中的可见度、流量与转化。"
      actions={
        <>
          <Segmented value={range} onChange={handleRange} options={RANGE_OPTIONS} ariaLabel="时间范围" />
          <Button
            variant="secondary"
            iconOnly
            icon={<Icon name="refresh" size={16} />}
            onClick={() => void load(range, true)}
            disabled={loading || refreshing}
            aria-label="刷新数据"
            title="刷新数据"
          />
        </>
      }
    />
  );

  if (loading && !data) {
    return (
      <div>
        {header}
        <div className="kpi-grid">
          {[0, 1, 2, 3].map((i) => (
            <div className="kpi-card card" key={i}>
              <Skeleton width={72} height={12} />
              <div className="kpi-skel-value">
                <Skeleton width="58%" height={30} />
              </div>
              <Skeleton width="46%" height={12} />
            </div>
          ))}
        </div>
        <div className="card dash-skel-block">
          <Skeleton width={120} height={14} />
          <div className="dash-skel-chart">
            <Skeleton height={260} radius={8} />
          </div>
        </div>
        <div className="dash-grid-2">
          {[0, 1].map((i) => (
            <div className="card dash-skel-block" key={i}>
              <Skeleton width={100} height={14} />
              <div className="dash-skel-chart">
                <Skeleton height={180} radius={8} />
              </div>
            </div>
          ))}
        </div>
      </div>
    );
  }

  if (error && !data) {
    return (
      <div>
        {header}
        <div className="card">
          <Empty
            title="概览数据加载失败"
            description={error}
            action={
              <Button variant="primary" onClick={() => void load(range, false)} icon={<Icon name="refresh" size={16} />}>
                重新加载
              </Button>
            }
          />
        </div>
      </div>
    );
  }

  if (!data) return <div>{header}</div>;

  const k = data.kpis;
  const deltas = data.deltas || { pv: null, uv: null, clicks: null };
  const isEmpty = k.pv === 0 && k.uv === 0 && k.clicks === 0 && k.articles === 0 && k.keywords === 0;
  const sourceItems = data.sources.map((s) => ({ name: s.name, value: s.value }));
  const engineItems = data.engines.slice(0, 6).map((e) => ({ name: e.name, value: e.value }));

  if (isEmpty) {
    return (
      <div>
        {header}
        <LoadingBar active={refreshing} />
        <div className="card onboarding-card">
          <div className="onboarding">
            <svg className="onboarding-art" viewBox="0 0 200 200" fill="none" stroke="currentColor" aria-hidden="true">
              <circle cx="100" cy="100" r="88" strokeWidth="1" opacity="0.2" />
              <circle cx="100" cy="100" r="64" strokeWidth="1" strokeDasharray="2 5" opacity="0.45" />
              <circle cx="100" cy="100" r="36" strokeWidth="1" opacity="0.25" />
              <path d="M100 22v156M22 100h156" strokeWidth="1" opacity="0.14" />
              <path d="M100 40l15 45 45 15-45 15-15 45-15-45-45-15 45-15z" strokeWidth="1.3" />
              <circle cx="100" cy="100" r="4" fill="var(--brand)" stroke="none" />
            </svg>
            <div className="onboarding-body">
              <div className="eyebrow">开始使用</div>
              <h2>从第一条关键词开始，让品牌被 AI 搜索看见</h2>
              <p>
                配置 AI 模型并添加目标关键词，Polaris 将生成结构化 GEO 文章，并持续追踪来自 AI 搜索与传统搜索的访问与转化。
              </p>
              <div className="onboarding-steps">
                <span><b>01</b> 配置 AI 模型</span>
                <span><b>02</b> 添加关键词</span>
                <span><b>03</b> 生成并发布文章</span>
                <span><b>04</b> 查看来源与转化</span>
              </div>
              <div className="onboarding-actions">
                <Link to="/settings/ai" className="btn btn--primary">
                  <Icon name="ai" size={16} />
                  配置 AI 模型
                </Link>
                <Link to="/keywords" className="btn btn--secondary">
                  <Icon name="plus" size={16} />
                  添加关键词
                </Link>
              </div>
            </div>
          </div>
        </div>
      </div>
    );
  }

  const kpiCards: {
    label: string;
    tag: string;
    value: string;
    delta: number | null;
    metric: TrendMetric | null;
    extra?: string;
  }[] = [
    { label: '访问量', tag: 'PV', value: formatNumber(k.pv), delta: deltas.pv, metric: 'pv' },
    { label: '独立访客', tag: 'UV', value: formatNumber(k.uv), delta: deltas.uv, metric: 'uv' },
    { label: '跳转点击', tag: 'CLICKS', value: formatNumber(k.clicks), delta: deltas.clicks, metric: 'clicks' },
    { label: 'AI 来源占比', tag: 'AI SHARE', value: formatPercent(k.ai_share, 1), delta: null, metric: null, extra: `AI 访问 ${formatNumber(k.ai_pv)} 次` },
  ];

  return (
    <div>
      {header}
      <LoadingBar active={refreshing} />
      {error && (
        <Alert
          kind="danger"
          className="dash-error"
          actions={
            <Button size="sm" variant="secondary" onClick={() => void load(range, true)}>
              重试
            </Button>
          }
        >
          {error}
        </Alert>
      )}

      <div className="kpi-grid">
        {kpiCards.map((card) => (
          <div className="kpi-card card" key={card.label}>
            <div className="kpi-head">
              <span className="kpi-label">{card.label}</span>
              <span className="kpi-tag">{card.tag}</span>
            </div>
            <div className="kpi-value num">{card.value}</div>
            <div className="kpi-foot">
              <div className="kpi-delta">
                <Delta value={card.delta} />
                <span className="kpi-compare">较上期</span>
              </div>
              {card.metric ? (
                <Sparkline values={sparkValues(data.timeseries, card.metric)} width={80} height={28} />
              ) : (
                <span className="kpi-extra">{card.extra}</span>
              )}
            </div>
          </div>
        ))}
      </div>

      <Card
        className="trend-card"
        title="访问趋势"
        subtitle={`${METRIC_TITLES[metric]} · 按日统计`}
        action={<Segmented value={metric} onChange={setMetric} options={TREND_OPTIONS} ariaLabel="趋势指标" />}
      >
        <LineChart data={data.timeseries} metric={metric} />
      </Card>

      <div className="dash-grid-2">
        <Card title="来源分布" subtitle="按访问来源归类的访问量占比">
          {sourceItems.some((item) => item.value > 0) ? (
            <StackedDistribution items={sourceItems} />
          ) : (
            <Empty compact title="暂无来源数据" description="追踪脚本记录访问后，这里会显示各来源的占比。" />
          )}
        </Card>
        <Card title="AI 与搜索来源引擎" subtitle="访问次数最高的 AI 引擎与搜索引擎">
          {engineItems.some((item) => item.value > 0) ? (
            <BarList items={engineItems} showPct />
          ) : (
            <Empty compact title="暂无引擎数据" description="当访客从 AI 搜索或搜索引擎进入时，这里会显示对应引擎。" />
          )}
        </Card>
      </div>

      <div className="dash-section-head">
        <div>
          <h2 className="dash-section-title">提交收录统计</h2>
          <p className="dash-section-sub">通知搜索引擎抓取的概况；提交仅用于通知抓取，不保证收录或排名。</p>
        </div>
        <Link to="/submissions" className="text-link card-head-link">
          管理收录提交
          <Icon name="chevron" size={13} className="chev-right" />
        </Link>
      </div>

      {(() => {
        const sub = data.submissions;
        const subSuccess = Number(sub?.success) || 0;
        const subFailed = Number(sub?.failed) || 0;
        const subUrls = Number(sub?.urls) || 0;
        const subEngines = Array.isArray(sub?.engines) ? sub.engines : [];
        const subRecent = Array.isArray(sub?.recent) ? sub.recent : [];
        const hasSubmissions = subUrls > 0 || subSuccess > 0 || subFailed > 0 || subEngines.length > 0 || subRecent.length > 0;

        if (!hasSubmissions) {
          return (
            <Card className="submission-dash-empty">
              <Empty
                title="暂无提交记录"
                description="启用免配置引擎或配置 API 凭据后，发布文章将自动通知引擎抓取；也可前往收录提交页面手动提交。"
                action={
                  <Link to="/submissions" className="btn btn--primary">
                    <Icon name="external" size={16} />
                    前往收录提交
                  </Link>
                }
              />
            </Card>
          );
        }

        const points = Array.isArray(sub?.timeseries) && sub.timeseries.length > 0
          ? sub.timeseries
          : dailyFromRecent(subRecent);
        const maxEngine = Math.max(1, ...subEngines.map((e) => (Number(e.success) || 0) + (Number(e.failed) || 0)));

        return (
          <>
            <div className="submission-dash-strip">
              <div className="submission-dash-stat">
                <span>提交 URL</span>
                <strong className="num">{formatNumber(subUrls)}</strong>
              </div>
              <div className="submission-dash-stat">
                <span>成功</span>
                <strong className="num submission-dash-success">{formatNumber(subSuccess)}</strong>
              </div>
              <div className="submission-dash-stat">
                <span>失败</span>
                <strong className="num">{formatNumber(subFailed)}</strong>
              </div>
              <div className="submission-dash-stat">
                <span>成功率</span>
                <strong className="num">{formatPercent(sub?.success_rate, 1)}</strong>
              </div>
            </div>

            <div className="dash-grid-2">
              <Card title="按引擎提交分布" subtitle="各引擎成功与失败次数，蓝色为成功、深灰为失败">
                {subEngines.length > 0 ? (
                  <div className="table-wrap">
                    <table className="table table--compact sub-engine-table">
                      <thead>
                        <tr>
                          <th>引擎</th>
                          <th>分布</th>
                          <th className="num">成功</th>
                          <th className="num">失败</th>
                        </tr>
                      </thead>
                      <tbody>
                        {subEngines.slice(0, 8).map((item, idx) => {
                          const success = Number(item.success) || 0;
                          const failed = Number(item.failed) || 0;
                          const total = success + failed;
                          return (
                            <tr key={`${item.name}-${idx}`}>
                              <td className="sub-engine-name" title={item.name}>{item.name || '未知引擎'}</td>
                              <td>
                                <div className="sub-engine-bar" title={`成功 ${success} · 失败 ${failed}`}>
                                  <span className="sub-engine-bar-ok" style={{ width: `${(success / maxEngine) * 100}%` }} />
                                  <span className="sub-engine-bar-fail" style={{ width: `${(failed / maxEngine) * 100}%` }} />
                                </div>
                              </td>
                              <td className="num submission-dash-success">{formatNumber(success)}</td>
                              <td className="num">{formatNumber(failed)}</td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                ) : (
                  <Empty compact title="暂无引擎分布" description="产生提交记录后，这里会按引擎展示成功与失败次数。" />
                )}
              </Card>

              <Card
                title="按天提交趋势"
                subtitle={Array.isArray(sub?.timeseries) ? '蓝为成功，深灰为失败' : '基于最近提交记录按日汇总，蓝为成功、深灰为失败'}
              >
                <SubmissionTrendChart points={points} />
              </Card>
            </div>

            <Card
              title="最近提交记录"
              subtitle="最近 5 条通知引擎抓取的结果"
              action={
                <Link to="/submissions" className="text-link card-head-link">
                  查看全部
                  <Icon name="chevron" size={13} className="chev-right" />
                </Link>
              }
            >
              {subRecent.length > 0 ? (
                <div className="feed-list">
                  {subRecent.slice(0, 5).map((item, idx) => (
                    <div className="feed-row" key={`${item.id}-${idx}`}>
                      <span className={`feed-dot ${item.status === 'failed' ? 'feed-dot--dark' : ''}`} aria-hidden="true" />
                      <div className="feed-main">
                        <span className="feed-title mono" title={item.url || ''}>
                          {truncate(item.url || submissionEngineLabel(item.engine), 64)}
                        </span>
                        <span className="feed-meta">
                          {submissionEngineLabel(item.engine)}
                          {' · '}
                          {SUBMISSION_MODE_LABELS[item.mode] || item.mode || '自动触发'}
                          {' · '}
                          {formatRelative(item.ts)}
                          {item.http_status ? ` · HTTP ${item.http_status}` : ''}
                        </span>
                      </div>
                      <Badge tone={item.status === 'success' ? 'ok' : 'danger'}>
                        {SUBMISSION_STATUS_LABELS[item.status] || item.status || '未知'}
                      </Badge>
                    </div>
                  ))}
                </div>
              ) : (
                <Empty compact title="暂无最近提交" description="提交文章后，最近结果会显示在这里。" />
              )}
            </Card>
          </>
        );
      })()}

      <div className="dash-grid-2">
        <Card
          title="热门文章"
          subtitle="按公开页访问量排序"
          action={
            <Link to="/articles" className="text-link card-head-link">
              全部文章
              <Icon name="chevron" size={13} className="chev-right" />
            </Link>
          }
        >
          {data.top_articles.length > 0 ? (
            <div className="rank-list">
              {data.top_articles.slice(0, 6).map((article, idx) => (
                <Link to={`/articles/${article.id}`} className="rank-row" key={article.id}>
                  <span className="rank-index num">{String(idx + 1).padStart(2, '0')}</span>
                  <span className="rank-main">
                    <span className="rank-title">{article.title || '未命名文章'}</span>
                    <span className="rank-meta num">
                      浏览 {formatNumber(article.views)} · 点击 {formatNumber(article.clicks)}
                    </span>
                  </span>
                  <Icon name="chevron" size={15} className="chev-right rank-arrow" />
                </Link>
              ))}
            </div>
          ) : (
            <Empty compact title="还没有文章数据" description="发布文章并开始获得访问后，这里会显示表现最好的内容。" />
          )}
        </Card>
        <Card
          title="热门跳转链接"
          subtitle="按点击次数排序"
          action={
            <Link to="/links" className="text-link card-head-link">
              管理链接
              <Icon name="chevron" size={13} className="chev-right" />
            </Link>
          }
        >
          {data.top_links.length > 0 ? (
            <div className="rank-list">
              {data.top_links.slice(0, 6).map((link, idx) => (
                <div className="rank-row rank-row--static" key={link.id}>
                  <span className="rank-index num">{String(idx + 1).padStart(2, '0')}</span>
                  <span className="rank-main">
                    <span className="rank-title mono">/go/{link.slug}</span>
                    <span className="rank-meta">
                      {link.title ? `${link.title} · ` : ''}
                      {hostnameOf(link.target_url) || link.target_url}
                    </span>
                  </span>
                  <span className="rank-stat num">
                    <strong>{formatNumber(link.clicks)}</strong>
                    <span>点击</span>
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <Empty compact title="还没有跳转链接" description="创建 /go/:slug 短链后，这里会显示点击最高的链接。" />
          )}
        </Card>
      </div>

      <div className="dash-grid-2">
        <Card
          title="最近访问"
          subtitle="实时访问记录"
          action={
            <Link to="/analytics" className="text-link card-head-link">
              查看明细
              <Icon name="chevron" size={13} className="chev-right" />
            </Link>
          }
        >
          {data.recent_visits.length > 0 ? (
            <div className="feed-list">
              {data.recent_visits.slice(0, 8).map((visit, idx) => (
                <div className="feed-row" key={`${visit.ts}-${idx}`}>
                  <span className="feed-dot" aria-hidden="true" />
                  <div className="feed-main">
                    <span className="feed-title mono">{visit.path || '/'}</span>
                    <span className="feed-meta">
                      {SOURCE_LABELS[visit.source] || visit.source || '直接访问'}
                      {visit.engine ? ` · ${visit.engine}` : ''}
                      {visit.referer ? ` · ${hostnameOf(visit.referer)}` : ''}
                    </span>
                  </div>
                  <span className="feed-time">{formatRelative(visit.ts)}</span>
                </div>
              ))}
            </div>
          ) : (
            <Empty compact title="暂无访问记录" description="安装追踪脚本或有访客访问后，这里会实时显示。" />
          )}
        </Card>
        <Card
          title="最近文章"
          subtitle="最近创建或更新的内容"
          action={
            <Link to="/articles" className="text-link card-head-link">
              全部文章
              <Icon name="chevron" size={13} className="chev-right" />
            </Link>
          }
        >
          {data.recent_articles.length > 0 ? (
            <div className="feed-list">
              {data.recent_articles.slice(0, 8).map((article) => (
                <Link to={`/articles/${article.id}`} className="feed-row feed-row--link" key={article.id}>
                  <div className="feed-main">
                    <span className="feed-title">{article.title || '未命名文章'}</span>
                    <span className="feed-meta">
                      {article.keyword || '未关联关键词'} · {formatRelative(article.created_at)}
                    </span>
                  </div>
                  <StatusBadge kind="article" value={article.status} />
                </Link>
              ))}
            </div>
          ) : (
            <Empty compact title="还没有文章" description="使用 AI 生成第一篇文章后，这里会显示最近的创作记录。" />
          )}
        </Card>
      </div>
    </div>
  );
}
