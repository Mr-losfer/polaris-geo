import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { Alert } from '../components/Alert';
import { StatusBadge } from '../components/Badge';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Confirm } from '../components/Confirm';
import { CopyButton } from '../components/CopyButton';
import { Empty } from '../components/Empty';
import { Input, Textarea } from '../components/Field';
import { Icon } from '../components/Icon';
import { Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import type { Article, FAQItem } from '../lib/types-data';
import { formatDateTime, formatNumber } from '../lib/format';
import { useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

interface FormState {
  title: string;
  meta_description: string;
  excerpt: string;
  content_md: string;
  target_url: string;
  faq: FAQItem[];
}

function toForm(article: Article): FormState {
  return {
    title: article.title || '',
    meta_description: article.meta_description || '',
    excerpt: article.excerpt || '',
    content_md: article.content_md || '',
    target_url: article.target_url || '',
    faq: Array.isArray(article.faq) ? article.faq.map((f) => ({ q: f.q || '', a: f.a || '' })) : [],
  };
}

const EMPTY_FORM: FormState = {
  title: '',
  meta_description: '',
  excerpt: '',
  content_md: '',
  target_url: '',
  faq: [],
};

export function ArticleDetail() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const toast = useToast();
  const articleId = Number(id);

  const [article, setArticle] = useState<Article | null>(null);
  const [form, setForm] = useState<FormState>(EMPTY_FORM);
  const [baseline, setBaseline] = useState<FormState>(EMPTY_FORM);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tab, setTab] = useState<'edit' | 'preview'>('edit');
  const [saving, setSaving] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);

  useDocumentTitle(article ? article.title || '文章详情' : '文章详情');

  const load = useCallback(async () => {
    if (!Number.isFinite(articleId) || articleId <= 0) {
      setError('文章编号无效');
      setLoading(false);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const data = await api.articles.get(articleId);
      setArticle(data);
      const next = toForm(data);
      setForm(next);
      setBaseline(next);
    } catch (err) {
      setError(err instanceof Error ? err.message : '文章加载失败');
    } finally {
      setLoading(false);
    }
  }, [articleId]);

  useEffect(() => {
    void load();
  }, [load]);

  const dirty = useMemo(() => JSON.stringify(form) !== JSON.stringify(baseline), [form, baseline]);

  useEffect(() => {
    if (!dirty) return;
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [dirty]);

  const updateField = <K extends keyof FormState>(key: K, value: FormState[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const addFaq = () => {
    setForm((prev) => ({ ...prev, faq: [...prev.faq, { q: '', a: '' }] }));
  };

  const updateFaq = (index: number, key: 'q' | 'a', value: string) => {
    setForm((prev) => ({
      ...prev,
      faq: prev.faq.map((item, i) => (i === index ? { ...item, [key]: value } : item)),
    }));
  };

  const removeFaq = (index: number) => {
    setForm((prev) => ({ ...prev, faq: prev.faq.filter((_, i) => i !== index) }));
  };

  const save = async (silent = false): Promise<boolean> => {
    if (!article) return false;
    if (!form.title.trim()) {
      toast.error('标题不能为空');
      return false;
    }
    setSaving(true);
    try {
      const payload = {
        title: form.title.trim(),
        meta_description: form.meta_description.trim(),
        excerpt: form.excerpt.trim(),
        content_md: form.content_md,
        target_url: form.target_url.trim(),
        faq: form.faq
          .map((item) => ({ q: item.q.trim(), a: item.a.trim() }))
          .filter((item) => item.q || item.a),
      };
      const updated = await api.articles.update(article.id, payload);
      const next = updated && (updated as Article).id ? updated : await api.articles.get(article.id);
      setArticle(next);
      const nextForm = toForm(next);
      setForm(nextForm);
      setBaseline(nextForm);
      if (!silent) toast.success('修改已保存');
      return true;
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '保存失败，请重试');
      return false;
    } finally {
      setSaving(false);
    }
  };

  const togglePublish = async () => {
    if (!article) return;
    if (dirty) {
      const ok = await save(true);
      if (!ok) return;
    }
    setPublishing(true);
    try {
      const next =
        article.status === 'published'
          ? await api.articles.unpublish(article.id)
          : await api.articles.publish(article.id);
      setArticle(next);
      const nextForm = toForm(next);
      setForm(nextForm);
      setBaseline(nextForm);
      toast.success(next.status === 'published' ? '文章已发布，公开页已生效' : '文章已下线');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '操作失败，请重试');
    } finally {
      setPublishing(false);
    }
  };

  const handleDelete = async () => {
    if (!article) return;
    setDeleting(true);
    try {
      await api.articles.remove(article.id);
      toast.success('文章已删除');
      navigate('/articles', { replace: true });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '删除失败，请重试');
      setDeleting(false);
    }
  };

  if (loading) {
    return (
      <div className="article-skel">
        <Skeleton width={96} height={14} />
        <div className="article-skel-title">
          <Skeleton width="52%" height={30} />
        </div>
        <div className="article-layout">
          <div className="article-main">
            <div className="card article-skel-card">
              <Skeleton width={160} height={14} />
              <Skeleton height={420} radius={8} />
            </div>
          </div>
          <div className="article-side">
            <div className="card article-skel-card">
              <Skeleton width={100} height={14} />
              <Skeleton height={220} radius={8} />
            </div>
          </div>
        </div>
      </div>
    );
  }

  if (error && !article) {
    return (
      <div>
        <Link to="/articles" className="back-link">
          <Icon name="chevron" size={15} className="chev-left" />
          文章管理
        </Link>
        <div className="card">
          <Empty
            title="文章加载失败"
            description={error}
            action={
              <>
                <Button variant="secondary" onClick={() => navigate('/articles')}>
                  返回列表
                </Button>
                <Button variant="primary" icon={<Icon name="refresh" size={16} />} onClick={() => void load()}>
                  重试
                </Button>
              </>
            }
          />
        </div>
      </div>
    );
  }

  if (!article) return null;

  const isPublished = article.status === 'published';
  const publicHref = article.slug ? `/blog/${encodeURIComponent(article.slug)}` : '';

  return (
    <div>
      <div className="page-head article-head">
        <div className="page-head-main">
          <Link
            to="/articles"
            className="back-link"
            onClick={(e) => {
              if (dirty && !window.confirm('有未保存的修改，确定离开吗？')) e.preventDefault();
            }}
          >
            <Icon name="chevron" size={15} className="chev-left" />
            文章管理
          </Link>
          <div className="article-title-row">
            <input
              className="title-input"
              value={form.title}
              onChange={(e) => updateField('title', e.target.value)}
              placeholder="输入文章标题"
              aria-label="文章标题"
            />
            {dirty && (
              <span className="badge badge--warn dirty-badge">
                <span className="badge-dot" />
                未保存
              </span>
            )}
          </div>
          <div className="article-meta-line">
            <StatusBadge kind="article" value={article.status} />
            <span>{article.keyword ? `关键词：${article.keyword}` : '未关联关键词'}</span>
            {dirty ? <span className="dirty-text">有未保存的修改</span> : <span>更新于 {formatDateTime(article.updated_at)}</span>}
          </div>
        </div>
        <div className="page-actions article-actions">
          {isPublished && publicHref && (
            <a className="btn btn--secondary" href={publicHref} target="_blank" rel="noreferrer">
              <Icon name="external" size={15} />
              查看公开页
            </a>
          )}
          <Button variant="primary" icon={<Icon name="check" size={16} />} loading={saving} disabled={!dirty} onClick={() => void save()}>
            保存
          </Button>
          <Button variant="secondary" loading={publishing} onClick={() => void togglePublish()}>
            {isPublished ? '下线' : '发布'}
          </Button>
          <Button
            variant="danger"
            iconOnly
            icon={<Icon name="trash" size={16} />}
            aria-label="删除文章"
            title="删除文章"
            onClick={() => setDeleteOpen(true)}
          />
        </div>
      </div>

      <div className="article-layout">
        <div className="article-main">
          <section className="card editor-card">
            <div className="editor-top">
              <div className="tabs editor-tabs" role="tablist" aria-label="编辑模式">
                <button
                  type="button"
                  role="tab"
                  aria-selected={tab === 'edit'}
                  className={`tab ${tab === 'edit' ? 'is-active' : ''}`}
                  onClick={() => setTab('edit')}
                >
                  编辑
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={tab === 'preview'}
                  className={`tab ${tab === 'preview' ? 'is-active' : ''}`}
                  onClick={() => setTab('preview')}
                >
                  预览
                </button>
              </div>
              <span className="editor-hint">{tab === 'edit' ? 'Markdown · 支持 GFM 表格' : '后端渲染的 HTML 预览'}</span>
            </div>
            {tab === 'edit' ? (
              <div className="editor-body">
                <textarea
                  className="editor-textarea"
                  value={form.content_md}
                  onChange={(e) => updateField('content_md', e.target.value)}
                  spellCheck={false}
                  placeholder="在这里编写 Markdown 正文…"
                  aria-label="Markdown 正文"
                />
              </div>
            ) : (
              <div className="editor-body editor-preview-body">
                {dirty && (
                  <Alert kind="info" className="preview-note">
                    有未保存的修改，预览显示的是最近一次保存的渲染结果，保存后会自动更新。
                  </Alert>
                )}
                {article.content_html ? (
                  <div className="article-preview" dangerouslySetInnerHTML={{ __html: article.content_html }} />
                ) : (
                  <Empty compact title="暂无预览内容" description="保存正文后，这里会显示渲染结果。" />
                )}
                {article.faq && article.faq.length > 0 && (
                  <div className="preview-faq">
                    <h2>常见问题</h2>
                    {article.faq.map((item, idx) => (
                      <details key={idx} open={idx === 0}>
                        <summary>{item.q || '未填写问题'}</summary>
                        <p>{item.a || '未填写回答'}</p>
                      </details>
                    ))}
                  </div>
                )}
              </div>
            )}
          </section>

          <Card title="摘要与 SEO" subtitle="影响搜索结果摘要、社交分享卡片与文章内 CTA。">
            <div className="stack-form">
              <div className="field">
                <div className="field-label">
                  <label htmlFor="article-excerpt">摘要</label>
                  <span className="counter num">{form.excerpt.length} 字</span>
                </div>
                <Textarea
                  id="article-excerpt"
                  rows={2}
                  value={form.excerpt}
                  onChange={(e) => updateField('excerpt', e.target.value)}
                  placeholder="60–110 字的文章摘要，用于列表与分享卡片。"
                />
                <div className="field-hint">建议 60–110 字，概括文章的核心结论。</div>
              </div>
              <div className="field">
                <div className="field-label">
                  <label htmlFor="article-meta">Meta 描述</label>
                  <span className={`counter num ${form.meta_description.length > 155 ? 'is-over' : ''}`}>
                    {form.meta_description.length} / 155
                  </span>
                </div>
                <Textarea
                  id="article-meta"
                  rows={2}
                  value={form.meta_description}
                  onChange={(e) => updateField('meta_description', e.target.value)}
                  placeholder="搜索结果中展示的描述，建议不超过 155 个字符。"
                />
                <div className="field-hint">直接写入公开页的 meta description，建议不超过 155 个字符。</div>
              </div>
              <div className="field">
                <label className="field-label" htmlFor="article-target">
                  目标 URL
                </label>
                <Input
                  id="article-target"
                  value={form.target_url}
                  onChange={(e) => updateField('target_url', e.target.value)}
                  placeholder="https://example.com/landing（可选）"
                />
                <div className="field-hint">文章 CTA 与内链指向的落地页地址，可留空。</div>
              </div>
            </div>
          </Card>

          <Card
            title="FAQ 常见问题"
            subtitle="用于公开页 FAQ 区块与 FAQPage 结构化数据，建议至少 5 条。"
            action={
              <Button size="sm" variant="secondary" icon={<Icon name="plus" size={14} />} onClick={addFaq}>
                添加问题
              </Button>
            }
          >
            {form.faq.length === 0 ? (
              <Empty
                compact
                title="还没有 FAQ"
                description="添加常见问题，有助于内容被 AI 引擎引用和摘录。"
                action={
                  <Button size="sm" variant="secondary" icon={<Icon name="plus" size={14} />} onClick={addFaq}>
                    添加问题
                  </Button>
                }
              />
            ) : (
              <div className="faq-editor">
                {form.faq.map((item, idx) => (
                  <div className="faq-item" key={idx}>
                    <div className="faq-item-head">
                      <span className="faq-index">问题 {String(idx + 1).padStart(2, '0')}</span>
                      <Button
                        size="sm"
                        variant="ghost-danger"
                        iconOnly
                        icon={<Icon name="trash" size={15} />}
                        onClick={() => removeFaq(idx)}
                        aria-label={`删除问题 ${idx + 1}`}
                        title="删除问题"
                      />
                    </div>
                    <Input
                      value={item.q}
                      onChange={(e) => updateFaq(idx, 'q', e.target.value)}
                      placeholder="问题，例如：GEO 与传统 SEO 有什么区别？"
                      aria-label={`问题 ${idx + 1}`}
                    />
                    <Textarea
                      rows={2}
                      value={item.a}
                      onChange={(e) => updateFaq(idx, 'a', e.target.value)}
                      placeholder="回答，建议 2–4 句，结论先行。"
                      aria-label={`回答 ${idx + 1}`}
                    />
                  </div>
                ))}
              </div>
            )}
          </Card>

          <div className="card jsonld-card">
            <details>
              <summary className="jsonld-summary">
                <span className="jsonld-summary-text">
                  <span className="card-title">JSON-LD 结构化数据</span>
                  <span className="card-sub">Article · FAQPage · BreadcrumbList</span>
                </span>
                <Icon name="chevron" size={16} className="details-chevron" />
              </summary>
              <div className="jsonld-body">
                {article.schema_json ? (
                  <pre className="code-block">{JSON.stringify(article.schema_json, null, 2)}</pre>
                ) : (
                  <div className="muted">暂无结构化数据，保存或发布后由后端自动生成。</div>
                )}
              </div>
            </details>
          </div>
        </div>

        <aside className="article-side">
          <Card title="文章信息" className="side-card">
            {article.error && (
              <Alert kind="warn" title="生成提示" className="side-alert">
                {article.error}
              </Alert>
            )}
            <div className="info-list">
              <div className="info-row">
                <span className="info-label">状态</span>
                <span className="info-value">
                  <StatusBadge kind="article" value={article.status} />
                </span>
              </div>
              <div className="info-row">
                <span className="info-label">关键词</span>
                <span className="info-value">{article.keyword || '—'}</span>
              </div>
              <div className="info-row">
                <span className="info-label">生成模型</span>
                <span className="info-value mono">{article.model || '—'}</span>
              </div>
              <div className="info-row">
                <span className="info-label">字数</span>
                <span className="info-value num">{formatNumber(article.word_count)}</span>
              </div>
              <div className="info-row">
                <span className="info-label">阅读时长</span>
                <span className="info-value num">{article.reading_minutes || 0} 分钟</span>
              </div>
              <div className="info-row">
                <span className="info-label">浏览量</span>
                <span className="info-value num">{formatNumber(article.views)}</span>
              </div>
              <div className="info-row">
                <span className="info-label">点击量</span>
                <span className="info-value num">{formatNumber(article.clicks)}</span>
              </div>
              <div className="info-row">
                <span className="info-label">创建时间</span>
                <span className="info-value">{formatDateTime(article.created_at)}</span>
              </div>
              <div className="info-row">
                <span className="info-label">更新时间</span>
                <span className="info-value">{formatDateTime(article.updated_at)}</span>
              </div>
              <div className="info-row">
                <span className="info-label">发布时间</span>
                <span className="info-value">{article.published_at ? formatDateTime(article.published_at) : '—'}</span>
              </div>
            </div>
          </Card>

          <Card title="路径与链接" className="side-card">
            <div className="side-field">
              <div className="side-field-label">slug</div>
              <div className="copy-line">
                <code className="code-inline flex-1 truncate">{article.slug || '发布后自动生成'}</code>
                {article.slug && <CopyButton text={article.slug} label="复制 slug" toastMessage="已复制 slug" />}
              </div>
            </div>
            <div className="side-field">
              <div className="side-field-label">公开链接</div>
              {isPublished && publicHref ? (
                <div className="copy-line">
                  <a className="text-link mono truncate flex-1" href={publicHref} target="_blank" rel="noreferrer">
                    {publicHref}
                  </a>
                  <CopyButton text={`${window.location.origin}${publicHref}`} label="复制公开链接" toastMessage="已复制公开链接" />
                </div>
              ) : (
                <div className="side-note">
                  {article.slug ? `发布后可通过 ${publicHref} 访问` : '发布后会自动生成 slug 与公开地址。'}
                </div>
              )}
            </div>
            <div className="side-field">
              <div className="side-field-label">目标 URL</div>
              {article.target_url ? (
                <a className="text-link side-url" href={article.target_url} target="_blank" rel="noreferrer">
                  <span className="truncate">{article.target_url}</span>
                  <Icon name="external" size={13} />
                </a>
              ) : (
                <div className="side-note">未设置目标地址</div>
              )}
            </div>
          </Card>
        </aside>
      </div>

      <Confirm
        open={deleteOpen}
        title="删除文章"
        danger
        confirmText="删除"
        loading={deleting}
        message={<>确定要删除文章「{article.title || '未命名文章'}」吗？删除后公开页将立即失效，且无法恢复。</>}
        onCancel={() => {
          if (!deleting) setDeleteOpen(false);
        }}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
}
