import { useCallback, useEffect, useRef, useState } from 'react';
import { Alert } from '../components/Alert';
import { Badge } from '../components/Badge';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Confirm } from '../components/Confirm';
import { CopyButton } from '../components/CopyButton';
import { Empty } from '../components/Empty';
import { Switch } from '../components/Field';
import { Icon } from '../components/Icon';
import { LinkDrawer } from '../components/LinkDrawer';
import { PageHeader } from '../components/PageHeader';
import { Pagination } from '../components/Pagination';
import { LoadingBar, Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import type { LinkItem, Paged } from '../lib/types-data';
import { formatDate, formatNumber, formatRelative, truncate } from '../lib/format';
import { prettyUrl } from '../lib/labels';
import { useDebounced, useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

const PAGE_SIZE = 20;

export function Links() {
  const toast = useToast();
  const [q, setQ] = useState('');
  const debouncedQ = useDebounced(q, 300);
  const [page, setPage] = useState(1);
  const [data, setData] = useState<Paged<LinkItem> | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<LinkItem | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<LinkItem | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [togglingId, setTogglingId] = useState<number | null>(null);
  const reqRef = useRef(0);
  const dataRef = useRef<Paged<LinkItem> | null>(null);
  useDocumentTitle('跳转链接');

  const load = useCallback(
    async (silent = false) => {
      const id = ++reqRef.current;
      if (silent && dataRef.current) setRefreshing(true);
      else setLoading(true);
      setError(null);
      try {
        const res = await api.links.list({ q: debouncedQ.trim() || undefined, page, page_size: PAGE_SIZE });
        if (id !== reqRef.current) return;
        dataRef.current = res;
        setData(res);
      } catch (err) {
        if (id !== reqRef.current) return;
        setError(err instanceof Error ? err.message : '链接列表加载失败');
      } finally {
        if (id === reqRef.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [debouncedQ, page],
  );

  useEffect(() => {
    void load(true);
  }, [load]);

  const openCreate = () => {
    setEditing(null);
    setDrawerOpen(true);
  };

  const openEdit = (item: LinkItem) => {
    setEditing(item);
    setDrawerOpen(true);
  };

  const toggleStatus = async (item: LinkItem) => {
    const next = item.status === 'active' ? 'disabled' : 'active';
    setTogglingId(item.id);
    try {
      await api.links.update(item.id, { status: next });
      setData((prev) =>
        prev
          ? { ...prev, items: prev.items.map((l) => (l.id === item.id ? { ...l, status: next } : l)) }
          : prev,
      );
      toast.success(next === 'active' ? `已启用 /go/${item.slug}` : `已停用 /go/${item.slug}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '状态切换失败，请重试');
    } finally {
      setTogglingId(null);
    }
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.links.remove(deleteTarget.id);
      toast.success('链接已删除');
      setDeleteTarget(null);
      if (data && data.items.length === 1 && page > 1) setPage(page - 1);
      else await load(true);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '删除失败，请重试');
    } finally {
      setDeleting(false);
    }
  };

  const items = data?.items || [];
  const showSkeleton = loading && !data;
  const showEmpty = !showSkeleton && !error && data && items.length === 0;
  const origin = typeof window !== 'undefined' ? window.location.origin : '';

  const rowActions = (item: LinkItem) => (
    <div className="row-actions">
      <Button size="sm" variant="ghost" onClick={() => openEdit(item)}>
        编辑
      </Button>
      <Button
        size="sm"
        variant="ghost-danger"
        iconOnly
        icon={<Icon name="trash" size={15} />}
        onClick={() => setDeleteTarget(item)}
        aria-label={`删除 /go/${item.slug}`}
        title="删除"
      />
    </div>
  );

  return (
    <div>
      <PageHeader
        title="跳转链接"
        description="创建可控的短链与 301 / 302 跳转，每次点击都会被统计并归因到来源。"
        actions={
          <Button variant="primary" icon={<Icon name="plus" size={16} />} onClick={openCreate}>
            新增链接
          </Button>
        }
      />
      <LoadingBar active={refreshing} />

      <div className="notice links-notice">
        <Icon name="link" size={18} />
        <div className="notice-body">
          <strong>如何使用跳转链接</strong>
          <span>
            在文章正文或外部投放中把链接指向 <code className="code-inline">/go/{'{slug}'}</code>（或
            <code className="code-inline">/r/{'{slug}'}</code>），访客会被 301 / 302 跳转到目标地址，同时记录点击、来源与引擎。站内地址与外部地址均支持，并可按需追加 UTM 参数。
          </span>
        </div>
      </div>

      <div className="toolbar toolbar--links">
        <div className="toolbar-left">
          <div className="input-icon">
            <Icon name="search" size={16} />
            <input
              className="input"
              placeholder="搜索短链、标题或目标地址"
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                setPage(1);
              }}
              aria-label="搜索链接"
            />
          </div>
          <Button
            variant="secondary"
            iconOnly
            icon={<Icon name="refresh" size={16} />}
            onClick={() => void load(true)}
            disabled={loading || refreshing}
            aria-label="刷新列表"
            title="刷新列表"
          />
        </div>
        <div className="toolbar-right">
          {data && <span className="toolbar-count">共 {formatNumber(data.total)} 条链接</span>}
        </div>
      </div>

      {error && (
        <Alert
          kind="danger"
          className="page-alert"
          actions={
            <Button size="sm" variant="secondary" onClick={() => void load(false)}>
              重试
            </Button>
          }
        >
          {error}
        </Alert>
      )}

      {!error && showSkeleton ? (
        <Card>
          <div className="list-skeleton">
            {[0, 1, 2, 3].map((i) => (
              <div className="list-skeleton-row" key={i}>
                <div className="list-skeleton-main">
                  <Skeleton width="36%" height={14} />
                  <Skeleton width="52%" height={11} />
                </div>
                <Skeleton width={68} height={22} radius={999} />
                <Skeleton width={44} height={12} />
              </div>
            ))}
          </div>
        </Card>
      ) : error && !data ? null : showEmpty ? (
        <Card>
          <Empty
            title={debouncedQ.trim() ? '没有找到匹配的链接' : '还没有跳转链接'}
            description={
              debouncedQ.trim()
                ? '尝试更换搜索关键词，或清空搜索条件。'
                : '创建短链，把文章内链、广告投放与二维码统一到可追踪的跳转地址。'
            }
            action={
              debouncedQ.trim() ? (
                <Button
                  variant="secondary"
                  onClick={() => {
                    setQ('');
                    setPage(1);
                  }}
                >
                  清空搜索
                </Button>
              ) : (
                <Button variant="primary" icon={<Icon name="plus" size={16} />} onClick={openCreate}>
                  新增链接
                </Button>
              )
            }
          />
        </Card>
      ) : data ? (
        <div className="card card--table">
          <div className="desktop-only">
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>短链路径</th>
                    <th>目标地址</th>
                    <th>标题</th>
                    <th>类型</th>
                    <th className="num">点击</th>
                    <th>状态</th>
                    <th className="actions">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((item) => (
                    <tr key={item.id}>
                      <td>
                        <div className="copy-line">
                          <code className="code-inline">/go/{item.slug}</code>
                          <CopyButton text={`${origin}/go/${item.slug}`} label="复制短链" toastMessage="已复制短链" />
                        </div>
                      </td>
                      <td>
                        <a
                          className="text-link target-link"
                          href={item.target_url}
                          target="_blank"
                          rel="noreferrer"
                          title={item.target_url}
                        >
                          <span className="truncate">{truncate(prettyUrl(item.target_url), 34)}</span>
                          <Icon name="external" size={13} />
                        </a>
                      </td>
                      <td>
                        <div className="cell-title">
                          <span className="cell-primary">{item.title || '—'}</span>
                          {item.expires_at && (
                            <span className="cell-sub">到期 {formatDate(item.expires_at)}</span>
                          )}
                        </div>
                      </td>
                      <td>
                        <Badge tone="neutral" dot={false}>
                          {Number(item.redirect_type) === 301 ? '301 永久' : '302 临时'}
                        </Badge>
                      </td>
                      <td className="num">
                        <div className="cell-title cell-title--end">
                          <span className="cell-primary num">{formatNumber(item.clicks)}</span>
                          {item.last_click_at && (
                            <span className="cell-sub">最近 {formatRelative(item.last_click_at)}</span>
                          )}
                        </div>
                      </td>
                      <td>
                        <div className="status-switch-cell">
                          <Switch
                            checked={item.status === 'active'}
                            onChange={() => void toggleStatus(item)}
                            disabled={togglingId === item.id}
                            label={`切换 /go/${item.slug} 启用状态`}
                          />
                          <span>{item.status === 'active' ? '启用' : '已停用'}</span>
                        </div>
                      </td>
                      <td className="actions">{rowActions(item)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          <div className="mobile-only mobile-list">
            {items.map((item) => (
              <div className="m-card" key={item.id}>
                <div className="m-card-top">
                  <div className="copy-line">
                    <code className="code-inline">/go/{item.slug}</code>
                    <CopyButton text={`${origin}/go/${item.slug}`} label="复制短链" toastMessage="已复制短链" />
                  </div>
                  <Switch
                    checked={item.status === 'active'}
                    onChange={() => void toggleStatus(item)}
                    disabled={togglingId === item.id}
                    label={`切换 /go/${item.slug} 启用状态`}
                  />
                </div>
                <a className="text-link target-link m-card-target" href={item.target_url} target="_blank" rel="noreferrer">
                  <span className="truncate">{prettyUrl(item.target_url)}</span>
                  <Icon name="external" size={13} />
                </a>
                <div className="m-card-sub">
                  {[item.title || '未命名链接', Number(item.redirect_type) === 301 ? '301 永久' : '302 临时'].join(' · ')}
                </div>
                <div className="m-card-metrics">
                  <span>
                    点击 <strong className="num">{formatNumber(item.clicks)}</strong>
                  </span>
                  {item.last_click_at && <span>最近 {formatRelative(item.last_click_at)}</span>}
                </div>
                <div className="m-card-actions">{rowActions(item)}</div>
              </div>
            ))}
          </div>

          <Pagination
            page={data.page || page}
            pageSize={data.page_size || PAGE_SIZE}
            total={data.total}
            onChange={setPage}
            disabled={refreshing}
          />
        </div>
      ) : null}

      <LinkDrawer
        open={drawerOpen}
        editing={editing}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => {
          setDrawerOpen(false);
          void load(true);
        }}
      />

      <Confirm
        open={!!deleteTarget}
        title="删除跳转链接"
        danger
        confirmText="删除"
        loading={deleting}
        message={
          <>
            确定要删除短链 <code className="code-inline">/go/{deleteTarget?.slug}</code> 吗？删除后该地址将立即失效，历史点击数据不再保留。
          </>
        }
        onCancel={() => {
          if (!deleting) setDeleteTarget(null);
        }}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
}
