import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { Alert } from '../components/Alert';
import { StatusBadge } from '../components/Badge';
import { BatchGenerateModal } from '../components/BatchGenerateModal';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Confirm } from '../components/Confirm';
import { Empty } from '../components/Empty';
import { GenerateDrawer } from '../components/GenerateDrawer';
import { Icon } from '../components/Icon';
import { PageHeader } from '../components/PageHeader';
import { Pagination } from '../components/Pagination';
import { LoadingBar, Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import type { ArticleListItem, Paged } from '../lib/types-data';
import { formatNumber, formatRelative } from '../lib/format';
import { useDebounced, useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

const PAGE_SIZE = 20;

export function Articles() {
  const navigate = useNavigate();
  const toast = useToast();
  const [searchParams, setSearchParams] = useSearchParams();
  const keywordParam = searchParams.get('keyword_id');
  const keywordId = keywordParam && /^\d+$/.test(keywordParam) ? Number(keywordParam) : undefined;

  const [q, setQ] = useState('');
  const debouncedQ = useDebounced(q, 300);
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);
  const [data, setData] = useState<Paged<ArticleListItem> | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [batchOpen, setBatchOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<ArticleListItem | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [rowBusyId, setRowBusyId] = useState<number | null>(null);
  const reqRef = useRef(0);
  const dataRef = useRef<Paged<ArticleListItem> | null>(null);
  useDocumentTitle('文章管理');

  const load = useCallback(
    async (silent = false) => {
      const id = ++reqRef.current;
      if (silent && dataRef.current) setRefreshing(true);
      else setLoading(true);
      setError(null);
      try {
        const res = await api.articles.list({
          q: debouncedQ.trim() || undefined,
          status: status || undefined,
          keyword_id: keywordId,
          page,
          page_size: PAGE_SIZE,
        });
        if (id !== reqRef.current) return;
        dataRef.current = res;
        setData(res);
      } catch (err) {
        if (id !== reqRef.current) return;
        setError(err instanceof Error ? err.message : '文章列表加载失败');
      } finally {
        if (id === reqRef.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [debouncedQ, status, keywordId, page],
  );

  useEffect(() => {
    void load(true);
  }, [load]);

  const clearKeywordFilter = () => {
    const next = new URLSearchParams(searchParams);
    next.delete('keyword_id');
    setSearchParams(next, { replace: true });
    setPage(1);
  };

  const handlePublishToggle = async (item: ArticleListItem) => {
    setRowBusyId(item.id);
    try {
      if (item.status === 'published') {
        await api.articles.unpublish(item.id);
        toast.success('文章已下线');
      } else {
        await api.articles.publish(item.id);
        toast.success('文章已发布，公开页已生效');
      }
      await load(true);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '操作失败，请重试');
    } finally {
      setRowBusyId(null);
    }
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.articles.remove(deleteTarget.id);
      toast.success('文章已删除');
      setDeleteTarget(null);
      if (data && data.items.length === 1 && page > 1) setPage(page - 1);
      else await load(true);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '删除失败，请重试');
    } finally {
      setDeleting(false);
    }
  };

  const handleGenerated = (article: { id: number }) => {
    setDrawerOpen(false);
    void load(true);
    navigate(`/articles/${article.id}`);
  };

  const items = data?.items || [];
  const hasFilters = !!debouncedQ.trim() || !!status || keywordId !== undefined;
  const showSkeleton = loading && !data;
  const showEmpty = !showSkeleton && !error && data && items.length === 0;

  const rowActions = (item: ArticleListItem) => (
    <div className="row-actions">
      <Link to={`/articles/${item.id}`} className="btn btn--ghost btn--sm">
        查看
      </Link>
      <Button
        size="sm"
        variant="ghost"
        loading={rowBusyId === item.id}
        onClick={() => void handlePublishToggle(item)}
      >
        {item.status === 'published' ? '下线' : '发布'}
      </Button>
      <Button
        size="sm"
        variant="ghost-danger"
        iconOnly
        icon={<Icon name="trash" size={15} />}
        onClick={() => setDeleteTarget(item)}
        aria-label={`删除 ${item.title || '未命名文章'}`}
        title="删除"
      />
    </div>
  );

  return (
    <div>
      <PageHeader
        title="文章管理"
        description="生成、编辑并发布结构化的 GEO 文章，公开页会自动输出完整的 SEO 元数据与结构化数据。"
        actions={
          <>
            <Button variant="secondary" icon={<Icon name="ai" size={16} />} onClick={() => setBatchOpen(true)}>
              批量生成
            </Button>
            <Button variant="primary" icon={<Icon name="plus" size={16} />} onClick={() => setDrawerOpen(true)}>
              AI 生成
            </Button>
          </>
        }
      />
      <LoadingBar active={refreshing} />

      <div className="toolbar">
        <div className="toolbar-left">
          <div className="input-icon">
            <Icon name="search" size={16} />
            <input
              className="input"
              placeholder="搜索标题、关键词或 slug"
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                setPage(1);
              }}
              aria-label="搜索文章"
            />
          </div>
          <select
            className="select toolbar-select"
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setPage(1);
            }}
            aria-label="按状态筛选"
          >
            <option value="">全部状态</option>
            <option value="draft">草稿</option>
            <option value="published">已发布</option>
            <option value="failed">生成失败</option>
          </select>
          {keywordId !== undefined && (
            <span className="filter-chip">
              关键词 #{keywordId}
              <button type="button" onClick={clearKeywordFilter} aria-label="清除关键词筛选">
                <Icon name="x" size={12} />
              </button>
            </span>
          )}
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
          {data && (
            <span className="toolbar-count">
              共 {formatNumber(data.total)} 篇
            </span>
          )}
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
            {[0, 1, 2, 3, 4].map((i) => (
              <div className="list-skeleton-row" key={i}>
                <div className="list-skeleton-main">
                  <Skeleton width="44%" height={14} />
                  <Skeleton width="22%" height={11} />
                </div>
                <Skeleton width={68} height={22} radius={999} />
                <Skeleton width={44} height={12} />
                <Skeleton width={78} height={12} />
              </div>
            ))}
          </div>
        </Card>
      ) : error && !data ? null : showEmpty ? (
        <Card>
          <Empty
            title={hasFilters ? '没有找到匹配的文章' : '还没有文章'}
            description={
              hasFilters
                ? '尝试调整搜索关键词、状态或清除筛选条件后再试。'
                : '使用 AI 生成第一篇文章，自动完成标题、摘要、正文、FAQ 与结构化数据。'
            }
            action={
              hasFilters ? (
                <Button
                  variant="secondary"
                  onClick={() => {
                    setQ('');
                    setStatus('');
                    setPage(1);
                    if (keywordId !== undefined) clearKeywordFilter();
                  }}
                >
                  清除筛选条件
                </Button>
              ) : (
                <Button variant="primary" icon={<Icon name="plus" size={16} />} onClick={() => setDrawerOpen(true)}>
                  AI 生成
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
                    <th>标题</th>
                    <th>关键词</th>
                    <th>状态</th>
                    <th className="num">字数</th>
                    <th className="num">浏览</th>
                    <th className="num">点击</th>
                    <th>更新时间</th>
                    <th className="actions">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((item) => (
                    <tr key={item.id}>
                      <td>
                        <div className="cell-title">
                          <Link to={`/articles/${item.id}`} className="cell-title-link">
                            {item.title || '未命名文章'}
                          </Link>
                          <span className="cell-sub mono">/{item.slug || '—'}</span>
                        </div>
                      </td>
                      <td>
                        {item.keyword ? (
                          <span className="cell-keyword" title={item.keyword}>{item.keyword}</span>
                        ) : (
                          <span className="muted">—</span>
                        )}
                      </td>
                      <td>
                        <StatusBadge kind="article" value={item.status} />
                      </td>
                      <td className="num">{formatNumber(item.word_count)}</td>
                      <td className="num">{formatNumber(item.views)}</td>
                      <td className="num">{formatNumber(item.clicks)}</td>
                      <td className="td-time">{formatRelative(item.updated_at)}</td>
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
                  <Link to={`/articles/${item.id}`} className="m-card-title">
                    {item.title || '未命名文章'}
                  </Link>
                  <StatusBadge kind="article" value={item.status} />
                </div>
                <div className="m-card-sub">
                  {[item.keyword || '未关联关键词', `${formatNumber(item.word_count)} 字`, formatRelative(item.updated_at)].join(' · ')}
                </div>
                <div className="m-card-metrics">
                  <span>
                    浏览 <strong className="num">{formatNumber(item.views)}</strong>
                  </span>
                  <span>
                    点击 <strong className="num">{formatNumber(item.clicks)}</strong>
                  </span>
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

      <GenerateDrawer open={drawerOpen} onClose={() => setDrawerOpen(false)} onDone={handleGenerated} />

      <BatchGenerateModal
        open={batchOpen}
        onClose={() => setBatchOpen(false)}
        onDone={() => {
          void load(true);
        }}
      />

      <Confirm
        open={!!deleteTarget}
        title="删除文章"
        danger
        confirmText="删除"
        loading={deleting}
        message={
          <>
            确定要删除文章「{deleteTarget?.title || '未命名文章'}」吗？删除后公开页将立即失效，且无法恢复。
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
