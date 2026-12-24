import { useEffect, useRef, useState } from 'react';
import { Alert } from '../components/Alert';
import { BarList } from '../components/BarList';
import { Badge } from '../components/Badge';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Empty } from '../components/Empty';
import { Icon } from '../components/Icon';
import { PageHeader } from '../components/PageHeader';
import { Pagination } from '../components/Pagination';
import { Segmented } from '../components/Segmented';
import { LoadingBar, Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import type { AnalyticsSources, Paged, RangeKey, Visit } from '../lib/types-data';
import { formatDateTime, formatNumber, hostnameOf, truncate } from '../lib/format';
import { DEVICE_LABELS, EVENT_LABELS, SOURCE_LABELS } from '../lib/labels';
import { useDocumentTitle } from '../lib/hooks';

const RANGE_OPTIONS: { value: RangeKey; label: string }[] = [
  { value: '7d', label: '近 7 天' },
  { value: '30d', label: '近 30 天' },
  { value: '90d', label: '近 90 天' },
];

const PAGE_SIZE = 20;

const EVENT_TONES: Record<string, 'neutral' | 'info' | 'ok'> = {
  pageview: 'neutral',
  click: 'info',
  conversion: 'ok',
};

interface StatCardProps {
  title: string;
  subtitle: string;
  loading: boolean;
  items: { name: string; value: number }[];
  emptyTitle: string;
  emptyDesc: string;
}

function StatCard({ title, subtitle, loading, items, emptyTitle, emptyDesc }: StatCardProps) {
  return (
    <Card title={title} subtitle={subtitle}>
      {loading ? (
        <div className="skel-lines">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} height={16} />
          ))}
        </div>
      ) : items.some((item) => item.value > 0) ? (
        <BarList items={items} showPct />
      ) : (
        <Empty compact title={emptyTitle} description={emptyDesc} />
      )}
    </Card>
  );
}

export function Analytics() {
  const [range, setRange] = useState<RangeKey>('30d');
  const [overview, setOverview] = useState<AnalyticsSources | null>(null);
  const [overviewLoading, setOverviewLoading] = useState(true);
  const [overviewError, setOverviewError] = useState<string | null>(null);
  const [visits, setVisits] = useState<Paged<Visit> | null>(null);
  const [visitsLoading, setVisitsLoading] = useState(true);
  const [visitsError, setVisitsError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [event, setEvent] = useState('');
  const [source, setSource] = useState('');
  const [engine, setEngine] = useState('');
  const [page, setPage] = useState(1);
  const [tick, setTick] = useState(0);
  const overviewReq = useRef(0);
  const visitsReq = useRef(0);
  useDocumentTitle('流量分析');

  useEffect(() => {
    const id = ++overviewReq.current;
    setOverviewLoading(true);
    setOverviewError(null);
    api.analytics
      .sources(range)
      .then((res) => {
        if (id !== overviewReq.current) return;
        setOverview(res);
      })
      .catch((err) => {
        if (id !== overviewReq.current) return;
        setOverviewError(err instanceof Error ? err.message : '来源数据加载失败');
      })
      .finally(() => {
        if (id === overviewReq.current) setOverviewLoading(false);
      });
  }, [range, tick]);

  useEffect(() => {
    const id = ++visitsReq.current;
    setVisitsLoading(true);
    setVisitsError(null);
    api.analytics
      .visits({
        range,
        event: event || undefined,
        source: source || undefined,
        engine: engine || undefined,
        page,
        page_size: PAGE_SIZE,
      })
      .then((res) => {
        if (id !== visitsReq.current) return;
        setVisits(res);
      })
      .catch((err) => {
        if (id !== visitsReq.current) return;
        setVisitsError(err instanceof Error ? err.message : '访问明细加载失败');
      })
      .finally(() => {
        if (id === visitsReq.current) setVisitsLoading(false);
      });
  }, [range, event, source, engine, page, tick]);

  useEffect(() => {
    if (refreshing && !overviewLoading && !visitsLoading) setRefreshing(false);
  }, [refreshing, overviewLoading, visitsLoading]);

  const handleRefresh = () => {
    setRefreshing(true);
    setTick((t) => t + 1);
  };

  const handleRange = (next: RangeKey) => {
    if (next === range) return;
    setRange(next);
    setPage(1);
  };

  const handleEvent = (value: string) => {
    setEvent(value);
    setPage(1);
  };

  const handleSource = (value: string) => {
    setSource(value);
    setPage(1);
  };

  const handleEngine = (value: string) => {
    setEngine(value);
    setPage(1);
  };

  const engineOptions = Array.from(new Set((overview?.engines || []).map((e) => e.name).filter(Boolean)));
  if (engine && !engineOptions.includes(engine)) engineOptions.push(engine);

  const sourceItems = (overview?.sources || []).map((s) => ({ name: s.name, value: s.value }));
  const engineItems = (overview?.engines || []).map((e) => ({ name: e.name, value: e.value }));
  const deviceItems = (overview?.devices || []).map((d) => ({
    name: DEVICE_LABELS[d.name] || d.name || '未知设备',
    value: d.value,
  }));
  const refererItems = (overview?.referers || []).map((r) => ({ name: r.domain || '无 Referer', value: r.value }));
  const hasVisitFilters = !!event || !!source || !!engine;

  const loadingOverview = overviewLoading && !overview;

  return (
    <div>
      <PageHeader
        title="流量分析"
        description="查看访问来源、引擎、设备与页面表现，识别真正带来客户的渠道。"
        actions={
          <>
            <Segmented value={range} onChange={handleRange} options={RANGE_OPTIONS} ariaLabel="时间范围" />
            <Button
              variant="secondary"
              iconOnly
              icon={<Icon name="refresh" size={16} />}
              onClick={handleRefresh}
              disabled={refreshing}
              aria-label="刷新数据"
              title="刷新数据"
            />
          </>
        }
      />
      <LoadingBar active={refreshing} />

      {overviewError && (
        <Alert
          kind="danger"
          className="page-alert"
          actions={
            <Button size="sm" variant="secondary" onClick={handleRefresh}>
              重试
            </Button>
          }
        >
          {overviewError}
        </Alert>
      )}

      <div className="analytics-grid-3">
        <StatCard
          title="来源分布"
          subtitle="按访问来源分类"
          loading={loadingOverview}
          items={sourceItems}
          emptyTitle="暂无来源数据"
          emptyDesc="有访问记录后，这里会显示各来源的占比。"
        />
        <StatCard
          title="引擎分布"
          subtitle="AI 引擎与搜索引擎"
          loading={loadingOverview}
          items={engineItems}
          emptyTitle="暂无引擎数据"
          emptyDesc="来自 AI 引擎与搜索引擎的访问会在这里归因。"
        />
        <StatCard
          title="设备分布"
          subtitle="访客终端类型"
          loading={loadingOverview}
          items={deviceItems}
          emptyTitle="暂无设备数据"
          emptyDesc="有访问记录后，这里会显示访客使用的设备类型。"
        />
      </div>

      <div className="dash-grid-2 analytics-mid">
        <Card title="Referer 域名 Top" subtitle="带来访问最多的外部域名">
          {loadingOverview ? (
            <div className="skel-lines">
              {[0, 1, 2, 3].map((i) => (
                <Skeleton key={i} height={16} />
              ))}
            </div>
          ) : refererItems.some((item) => item.value > 0) ? (
            <BarList items={refererItems} />
          ) : (
            <Empty compact title="暂无 Referer 数据" description="来自外部页面的访问会在这里按域名汇总。" />
          )}
        </Card>
        <Card title="页面排行" subtitle="按页面浏览量排序" className="pages-rank-card">
          {loadingOverview ? (
            <div className="skel-lines">
              {[0, 1, 2, 3].map((i) => (
                <Skeleton key={i} height={16} />
              ))}
            </div>
          ) : overview && overview.top_pages.length > 0 ? (
            <div className="table-wrap">
              <table className="table table--compact top-pages-table">
                <thead>
                  <tr>
                    <th>页面路径</th>
                    <th className="num">浏览</th>
                    <th className="num">点击</th>
                    <th className="num">独立访客</th>
                  </tr>
                </thead>
                <tbody>
                  {overview.top_pages.slice(0, 10).map((item) => (
                    <tr key={item.path}>
                      <td>
                        <span className="mono path-cell" title={item.path}>
                          {item.path || '/'}
                        </span>
                      </td>
                      <td className="num">{formatNumber(item.views)}</td>
                      <td className="num">{formatNumber(item.clicks)}</td>
                      <td className="num">{formatNumber(item.unique)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty compact title="暂无页面数据" description="有访问记录后，这里会显示浏览最多的页面。" />
          )}
        </Card>
      </div>

      <Card title="访问明细" subtitle="按时间倒序，记录每次浏览与跳转点击" className="visits-card">
        <div className="toolbar toolbar--inset">
          <div className="toolbar-left">
            <select className="select toolbar-select" value={event} onChange={(e) => handleEvent(e.target.value)} aria-label="按事件筛选">
              <option value="">全部事件</option>
              <option value="pageview">浏览</option>
              <option value="click">点击</option>
              <option value="conversion">转化</option>
            </select>
            <select className="select toolbar-select" value={source} onChange={(e) => handleSource(e.target.value)} aria-label="按来源筛选">
              <option value="">全部来源</option>
              {Object.entries(SOURCE_LABELS).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
            <select className="select toolbar-select" value={engine} onChange={(e) => handleEngine(e.target.value)} aria-label="按引擎筛选">
              <option value="">全部引擎</option>
              {engineOptions.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </div>
          <div className="toolbar-right">
            {hasVisitFilters && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  setEvent('');
                  setSource('');
                  setEngine('');
                  setPage(1);
                }}
              >
                清除筛选
              </Button>
            )}
            {visits && <span className="toolbar-count">共 {formatNumber(visits.total)} 条记录</span>}
          </div>
        </div>

        {visitsError && (
          <Alert
            kind="danger"
            className="visits-alert"
            actions={
              <Button size="sm" variant="secondary" onClick={handleRefresh}>
                重试
              </Button>
            }
          >
            {visitsError}
          </Alert>
        )}

        {visitsLoading ? (
          <div className="list-skeleton list-skeleton--table">
            {[0, 1, 2, 3].map((i) => (
              <div className="list-skeleton-row" key={i}>
                <Skeleton width={128} height={12} />
                <Skeleton width={52} height={20} radius={999} />
                <Skeleton width="24%" height={12} />
                <Skeleton width={64} height={12} />
                <Skeleton width={70} height={12} />
              </div>
            ))}
          </div>
        ) : visits && visits.items.length > 0 ? (
          <>
            <div className="table-wrap visits-table-wrap">
              <table className="table visits-table">
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>事件</th>
                    <th>路径</th>
                    <th>来源</th>
                    <th>引擎</th>
                    <th>设备</th>
                    <th>访客 ID</th>
                    <th>Referer</th>
                  </tr>
                </thead>
                <tbody>
                  {visits.items.map((visit) => (
                    <tr key={visit.id}>
                      <td className="td-time">{formatDateTime(visit.ts)}</td>
                      <td>
                        <Badge tone={EVENT_TONES[visit.event] || 'neutral'}>
                          {EVENT_LABELS[visit.event] || visit.event || '浏览'}
                        </Badge>
                      </td>
                      <td>
                        <span className="mono path-cell" title={`${visit.path || '/'}${visit.title ? ` — ${visit.title}` : ''}`}>
                          {visit.path || '/'}
                        </span>
                      </td>
                      <td>{SOURCE_LABELS[visit.source] || visit.source || '直接访问'}</td>
                      <td>{visit.engine || <span className="muted">—</span>}</td>
                      <td>{DEVICE_LABELS[visit.device] || visit.device || '—'}</td>
                      <td>
                        <span className="mono" title={visit.visitor_id || ''}>
                          {visit.visitor_id ? truncate(visit.visitor_id, 8) : '—'}
                        </span>
                      </td>
                      <td>
                        <span className="referer-cell" title={visit.referer || ''}>
                          {visit.referer ? truncate(hostnameOf(visit.referer) || visit.referer, 24) : '—'}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Pagination
              page={visits.page || page}
              pageSize={visits.page_size || PAGE_SIZE}
              total={visits.total}
              onChange={setPage}
              disabled={visitsLoading}
            />
          </>
        ) : !visitsError ? (
          <Empty
            compact
            title={hasVisitFilters ? '没有符合条件的访问记录' : '暂无访问记录'}
            description={
              hasVisitFilters
                ? '尝试调整事件、来源或引擎筛选条件。'
                : '启用追踪脚本并产生访问后，访问明细会显示在这里。'
            }
            action={
              hasVisitFilters ? (
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    setEvent('');
                    setSource('');
                    setEngine('');
                    setPage(1);
                  }}
                >
                  清除筛选
                </Button>
              ) : undefined
            }
          />
        ) : null}
      </Card>
    </div>
  );
}
