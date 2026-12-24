import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Alert } from '../components/Alert';
import { Badge } from '../components/Badge';
import { BatchGenerateModal } from '../components/BatchGenerateModal';
import { BulkImportModal } from '../components/BulkImportModal';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Confirm } from '../components/Confirm';
import { Empty } from '../components/Empty';
import { Switch } from '../components/Field';
import { Icon } from '../components/Icon';
import { KeywordDrawer } from '../components/KeywordDrawer';
import { PageHeader } from '../components/PageHeader';
import { Pagination } from '../components/Pagination';
import { LoadingBar, Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import type { Keyword, Paged } from '../lib/types-data';
import { formatNumber } from '../lib/format';
import { INTENT_LABELS } from '../lib/labels';
import { useDebounced, useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

const PAGE_SIZE = 20;

export function Keywords() {
  const navigate = useNavigate();
  const toast = useToast();
  const [q, setQ] = useState('');
  const debouncedQ = useDebounced(q, 300);
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);
  const [data, setData] = useState<Paged<Keyword> | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<Keyword | null>(null);
  const [bulkOpen, setBulkOpen] = useState(false);
  const [batchOpen, setBatchOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Keyword | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [togglingId, setTogglingId] = useState<number | null>(null);
  const [generatingId, setGeneratingId] = useState<number | null>(null);
  const reqRef = useRef(0);
  const dataRef = useRef<Paged<Keyword> | null>(null);
  useDocumentTitle('关键词库');

  const load = useCallback(
    async (silent = false) => {
      const id = ++reqRef.current;
      if (silent && dataRef.current) setRefreshing(true);
      else setLoading(true);
      setError(null);
      try {
        const res = await api.keywords.list({
          q: debouncedQ.trim() || undefined,
          status: status || undefined,
          page,
          page_size: PAGE_SIZE,
        });
        if (id !== reqRef.current) return;
        dataRef.current = res;
        setData(res);
      } catch (err) {
        if (id !== reqRef.current) return;
        setError(err instanceof Error ? err.message : '关键词列表加载失败');
      } finally {
        if (id === reqRef.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [debouncedQ, status, page],
  );

  useEffect(() => {
    void load(true);
  }, [load]);

  const openCreate = () => {
    setEditing(null);
    setDrawerOpen(true);
  };

  const openEdit = (item: Keyword) => {
    setEditing(item);
    setDrawerOpen(true);
  };

  const toggleStatus = async (item: Keyword) => {
    const next = item.status === 'active' ? 'paused' : 'active';
    setTogglingId(item.id);
    try {
      await api.keywords.update(item.id, { status: next });
      setData((prev) =>
        prev
          ? { ...prev, items: prev.items.map((k) => (k.id === item.id ? { ...k, status: next } : k)) }
          : prev,
      );
      toast.success(next === 'active' ? `已启用「${item.keyword}」` : `已暂停「${item.keyword}」`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '状态切换失败，请重试');
    } finally {
      setTogglingId(null);
    }
  };

  const handleGenerate = async (item: Keyword) => {
    if (generatingId !== null) return;
    setGeneratingId(item.id);
    try {
      const article = await api.keywords.generate(item.id);
      toast.success('文章已生成');
      navigate(`/articles/${article.id}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '生成失败，请稍后重试');
    } finally {
      setGeneratingId(null);
    }
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.keywords.remove(deleteTarget.id);
      toast.success('关键词已删除');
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
  const hasFilters = !!debouncedQ.trim() || !!status;
  const showSkeleton = loading && !data;
  const showEmpty = !showSkeleton && !error && data && items.length === 0;

  const rowActions = (item: Keyword) => (
    <div className="row-actions">
      <Button
        size="sm"
        variant="ghost"
        loading={generatingId === item.id}
        disabled={generatingId !== null && generatingId !== item.id}
        onClick={() => void handleGenerate(item)}
        title="AI 生成文章，通常需要 30–90 秒"
      >
        {generatingId === item.id ? '生成中…' : '生成文章'}
      </Button>
      <Button size="sm" variant="ghost" onClick={() => openEdit(item)} disabled={generatingId === item.id}>
        编辑
      </Button>
      <Button
        size="sm"
        variant="ghost-danger"
        iconOnly
        icon={<Icon name="trash" size={15} />}
        onClick={() => setDeleteTarget(item)}
        disabled={generatingId === item.id}
        aria-label={`删除 ${item.keyword}`}
        title="删除"
      />
    </div>
  );

  return (
    <div>
      <PageHeader
        title="关键词库"
        description="维护品牌希望被 AI 搜索与传统搜索命中的主题词，按意图与优先级组织内容生产。"
        actions={
          <>
            <Button variant="secondary" icon={<Icon name="download" size={15} />} onClick={() => setBulkOpen(true)}>
              批量导入
            </Button>
            <Button variant="secondary" icon={<Icon name="ai" size={15} />} onClick={() => setBatchOpen(true)}>
              批量生成
            </Button>
            <Button variant="primary" icon={<Icon name="plus" size={16} />} onClick={openCreate}>
              新增关键词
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
              placeholder="搜索关键词"
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                setPage(1);
              }}
              aria-label="搜索关键词"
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
            <option value="active">启用</option>
            <option value="paused">已暂停</option>
          </select>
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
          {data && <span className="toolbar-count">共 {formatNumber(data.total)} 个关键词</span>}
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
                  <Skeleton width="46%" height={14} />
                  <Skeleton width="20%" height={11} />
                </div>
                <Skeleton width={60} height={22} radius={999} />
                <Skeleton width={90} height={12} />
                <Skeleton width={80} height={12} />
              </div>
            ))}
          </div>
        </Card>
      ) : error && !data ? null : showEmpty ? (
        <Card>
          <Empty
            title={hasFilters ? '没有找到匹配的关键词' : '还没有关键词'}
            description={
              hasFilters
                ? '尝试更换搜索词或状态筛选条件。'
                : '添加目标关键词后，可以让 AI 围绕它们持续生成结构化 GEO 文章。'
            }
            action={
              hasFilters ? (
                <Button
                  variant="secondary"
                  onClick={() => {
                    setQ('');
                    setStatus('');
                    setPage(1);
                  }}
                >
                  清除筛选条件
                </Button>
              ) : (
                <Button variant="primary" icon={<Icon name="plus" size={16} />} onClick={openCreate}>
                  新增关键词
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
                    <th>关键词</th>
                    <th>意图</th>
                    <th>优先级</th>
                    <th className="num">关联文章</th>
                    <th>状态</th>
                    <th className="actions">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((item) => (
                    <tr key={item.id}>
                      <td>
                        <div className="cell-title">
                          <span className="cell-title-text">{item.keyword}</span>
                          <span className="cell-sub">
                            {item.locale || 'zh-CN'}
                            {item.target_url ? ` · ${item.target_url}` : ''}
                          </span>
                        </div>
                      </td>
                      <td>
                        <Badge tone={item.intent === 'commercial' || item.intent === 'transactional' ? 'info' : 'neutral'}>
                          {INTENT_LABELS[item.intent] || item.intent || '未知'}
                        </Badge>
                      </td>
                      <td>
                        <div className="priority-cell">
                          <div className="priority-track">
                            <div
                              className="priority-fill"
                              style={{ width: `${Math.max(0, Math.min(100, Number(item.priority) || 0))}%` }}
                            />
                          </div>
                          <span className="num">{item.priority}</span>
                        </div>
                      </td>
                      <td className="num">
                        <Link to={`/articles?keyword_id=${item.id}`} className="text-link">
                          {formatNumber(item.article_count)} 篇
                        </Link>
                      </td>
                      <td>
                        <div className="status-switch-cell">
                          <Switch
                            checked={item.status === 'active'}
                            onChange={() => void toggleStatus(item)}
                            disabled={togglingId === item.id}
                            label={`切换「${item.keyword}」启用状态`}
                          />
                          <span>{item.status === 'active' ? '启用' : '已暂停'}</span>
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
                  <span className="m-card-title">{item.keyword}</span>
                  <div className="m-card-switch">
                    <Switch
                      checked={item.status === 'active'}
                      onChange={() => void toggleStatus(item)}
                      disabled={togglingId === item.id}
                      label={`切换「${item.keyword}」启用状态`}
                    />
                  </div>
                </div>
                <div className="m-card-sub">
                  <Badge tone={item.intent === 'commercial' || item.intent === 'transactional' ? 'info' : 'neutral'}>
                    {INTENT_LABELS[item.intent] || item.intent || '未知'}
                  </Badge>
                  <span>优先级 {item.priority}</span>
                  <span>{item.locale || 'zh-CN'}</span>
                </div>
                <div className="m-card-metrics">
                  <Link to={`/articles?keyword_id=${item.id}`} className="text-link">
                    {formatNumber(item.article_count)} 篇关联文章
                  </Link>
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

      <KeywordDrawer
        open={drawerOpen}
        editing={editing}
        onClose={() => setDrawerOpen(false)}
        onSaved={() => {
          setDrawerOpen(false);
          void load(true);
        }}
      />

      <BulkImportModal
        open={bulkOpen}
        onClose={() => setBulkOpen(false)}
        onDone={() => {
          setPage(1);
          void load(true);
        }}
      />

      <BatchGenerateModal
        open={batchOpen}
        onClose={() => setBatchOpen(false)}
        onDone={() => {
          void load(true);
        }}
      />

      <Confirm
        open={!!deleteTarget}
        title="删除关键词"
        danger
        confirmText="删除"
        loading={deleting}
        message={
          <>
            确定要删除关键词「{deleteTarget?.keyword}」吗？已生成的文章会保留，但不再与该关键词关联。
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
