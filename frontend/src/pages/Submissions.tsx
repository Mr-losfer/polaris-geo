import { useCallback, useEffect, useRef, useState } from 'react';
import { Alert } from '../components/Alert';
import { Badge } from '../components/Badge';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Confirm } from '../components/Confirm';
import { CopyButton } from '../components/CopyButton';
import { Empty } from '../components/Empty';
import { Field, Input, Select, SwitchRow, Textarea } from '../components/Field';
import { Icon } from '../components/Icon';
import { PageHeader } from '../components/PageHeader';
import { Pagination } from '../components/Pagination';
import { Segmented } from '../components/Segmented';
import { LoadingBar, Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import type { EngineTestResult, Job, Paged, RangeKey, SubmissionEngineConfig, SubmissionLog, SubmissionSettings, SubmissionSettingsUpdate, SubmissionSubmitReq } from '../lib/types';
import type { ArticleListItem } from '../lib/types-data';
import { formatNumber, formatPercent, formatDateTime, truncate } from '../lib/format';
import { SUBMISSION_MODE_LABELS, SUBMISSION_STATUS_LABELS, submissionEngineLabel } from '../lib/labels';
import { useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

const RANGE_OPTIONS: { value: RangeKey; label: string }[] = [
  { value: '7d', label: '近 7 天' },
  { value: '30d', label: '近 30 天' },
  { value: '90d', label: '近 90 天' },
];

const SOURCE_OPTIONS: { value: 'articles' | 'urls'; label: string }[] = [
  { value: 'articles', label: '选择已发布文章' },
  { value: 'urls', label: '输入 URL 列表' },
];

const PAGE_SIZE = 10;

interface EngineDraft {
  enabled: boolean;
  key: string;
  token: string;
  api_key: string;
  service_account_json: string;
  endpoint: string;
  method: string;
  headers_json: string;
  body_template: string;
  batch_mode: boolean;
}

const EMPTY_DRAFT: EngineDraft = {
  enabled: false,
  key: '',
  token: '',
  api_key: '',
  service_account_json: '',
  endpoint: '',
  method: 'POST',
  headers_json: '',
  body_template: '',
  batch_mode: true,
};

interface PolicyDraft {
  auto_submit_on_publish: boolean;
  auto_submit_on_update: boolean;
  scheduled_retry: boolean;
}

interface TestState {
  ok: boolean;
  result?: EngineTestResult;
  error?: string;
}

function draftFromSettings(settings: SubmissionSettings): Record<string, EngineDraft> {
  const out: Record<string, EngineDraft> = {};
  for (const item of settings.engines || []) {
    out[item.id] = {
      ...EMPTY_DRAFT,
      enabled: !!item.enabled,
      endpoint: item.endpoint || '',
    };
  }
  return out;
}

function policyFromSettings(settings: SubmissionSettings): PolicyDraft {
  return {
    auto_submit_on_publish: !!settings.auto_submit_on_publish,
    auto_submit_on_update: !!settings.auto_submit_on_update,
    scheduled_retry: !!settings.scheduled_retry,
  };
}

function buildEnginePayload(id: string, draft: EngineDraft): SubmissionEngineConfig {
  switch (id) {
    case 'indexnow':
      return { enabled: draft.enabled, key: draft.key.trim() };
    case 'baidu_js':
      return { enabled: draft.enabled };
    case 'baidu_api':
      return { enabled: draft.enabled, token: draft.token };
    case 'bing_api':
      return { enabled: draft.enabled, api_key: draft.api_key };
    case 'google_indexing':
      return { enabled: draft.enabled, service_account_json: draft.service_account_json };
    case 'so360':
      return { enabled: draft.enabled, token: draft.token, endpoint: draft.endpoint.trim() };
    case 'custom_webhook':
      return {
        enabled: draft.enabled,
        endpoint: draft.endpoint.trim(),
        method: draft.method,
        headers_json: draft.headers_json,
        body_template: draft.body_template,
        token: draft.token,
        batch_mode: draft.batch_mode,
      };
    default:
      return { enabled: draft.enabled };
  }
}

function statusTone(status: string): 'ok' | 'danger' | 'neutral' {
  if (status === 'success') return 'ok';
  if (status === 'failed') return 'danger';
  return 'neutral';
}

export function Submissions() {
  const toast = useToast();
  const [range, setRange] = useState<RangeKey>('30d');
  const [settings, setSettings] = useState<SubmissionSettings | null>(null);
  const [settingsLoading, setSettingsLoading] = useState(true);
  const [settingsError, setSettingsError] = useState<string | null>(null);
  const [drafts, setDrafts] = useState<Record<string, EngineDraft>>({});
  const [baselines, setBaselines] = useState<Record<string, EngineDraft>>({});
  const [policy, setPolicy] = useState<PolicyDraft>({
    auto_submit_on_publish: true,
    auto_submit_on_update: true,
    scheduled_retry: true,
  });
  const [policyBaseline, setPolicyBaseline] = useState<PolicyDraft>(policy);
  const [policySaving, setPolicySaving] = useState(false);
  const [savingEngine, setSavingEngine] = useState<string | null>(null);
  const [testingEngine, setTestingEngine] = useState<string | null>(null);
  const [testStates, setTestStates] = useState<Record<string, TestState>>({});

  const [overview, setOverview] = useState<Awaited<ReturnType<typeof api.submissions.overview>> | null>(null);
  const [overviewLoading, setOverviewLoading] = useState(true);
  const [overviewError, setOverviewError] = useState<string | null>(null);

  const [logs, setLogs] = useState<Paged<SubmissionLog> | null>(null);
  const [logsLoading, setLogsLoading] = useState(true);
  const [logsError, setLogsError] = useState<string | null>(null);
  const [logEngine, setLogEngine] = useState('');
  const [logStatus, setLogStatus] = useState('');
  const [logPage, setLogPage] = useState(1);

  const [job, setJob] = useState<Job | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [confirmAll, setConfirmAll] = useState(false);

  const [sourceMode, setSourceMode] = useState<'articles' | 'urls'>('articles');
  const [articles, setArticles] = useState<ArticleListItem[]>([]);
  const [articlesLoading, setArticlesLoading] = useState(false);
  const [articleQuery, setArticleQuery] = useState('');
  const [selectedArticleIds, setSelectedArticleIds] = useState<number[]>([]);
  const [urlText, setUrlText] = useState('');
  const [targetEngines, setTargetEngines] = useState<string[]>([]);
  const targetInitRef = useRef(false);

  const [tick, setTick] = useState(0);
  const pollTimer = useRef<number | null>(null);
  useDocumentTitle('收录提交');

  const clearPoll = useCallback(() => {
    if (pollTimer.current !== null) {
      window.clearTimeout(pollTimer.current);
      pollTimer.current = null;
    }
  }, []);

  useEffect(() => clearPoll, [clearPoll]);

  const loadSettings = useCallback(async () => {
    setSettingsLoading(true);
    setSettingsError(null);
    try {
      const res = await api.settings.getSubmissions();
      setSettings(res);
      const nextDrafts = draftFromSettings(res);
      setDrafts(nextDrafts);
      setBaselines(nextDrafts);
      const nextPolicy = policyFromSettings(res);
      setPolicy(nextPolicy);
      setPolicyBaseline(nextPolicy);
      if (!targetInitRef.current) {
        setTargetEngines(
          (res.engines || [])
            .filter((e) => e.enabled && e.configured && e.id !== 'baidu_js')
            .map((e) => e.id),
        );
        targetInitRef.current = true;
      }
    } catch (err) {
      setSettingsError(err instanceof Error ? err.message : '提交配置加载失败');
    } finally {
      setSettingsLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadSettings();
  }, [loadSettings]);

  useEffect(() => {
    let active = true;
    setOverviewLoading(true);
    setOverviewError(null);
    api.submissions
      .overview(range)
      .then((res) => {
        if (active) setOverview(res);
      })
      .catch((err) => {
        if (active) setOverviewError(err instanceof Error ? err.message : '提交统计加载失败');
      })
      .finally(() => {
        if (active) setOverviewLoading(false);
      });
    return () => {
      active = false;
    };
  }, [range, tick]);

  useEffect(() => {
    let active = true;
    setLogsLoading(true);
    setLogsError(null);
    api.submissions
      .logs({
        range,
        engine: logEngine || undefined,
        status: logStatus || undefined,
        page: logPage,
        page_size: PAGE_SIZE,
      })
      .then((res) => {
        if (active) setLogs(res);
      })
      .catch((err) => {
        if (active) setLogsError(err instanceof Error ? err.message : '提交记录加载失败');
      })
      .finally(() => {
        if (active) setLogsLoading(false);
      });
    return () => {
      active = false;
    };
  }, [range, logEngine, logStatus, logPage, tick]);

  useEffect(() => {
    let active = true;
    setArticlesLoading(true);
    api.articles
      .list({ status: 'published', page: 1, page_size: 100 })
      .then((res) => {
        if (active) setArticles(res.items || []);
      })
      .catch(() => {
        /* 手动提交区保留空态，不阻塞页面其他功能 */
      })
      .finally(() => {
        if (active) setArticlesLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  const applySettingsResponse = (res: SubmissionSettings) => {
    setSettings(res);
    const nextDrafts = draftFromSettings(res);
    setDrafts(nextDrafts);
    setBaselines(nextDrafts);
    const nextPolicy = policyFromSettings(res);
    setPolicy(nextPolicy);
    setPolicyBaseline(nextPolicy);
    setTick((t) => t + 1);
  };

  const isDraftDirty = (id: string): boolean => {
    const current = drafts[id];
    const base = baselines[id];
    if (!current || !base) return false;
    return JSON.stringify(current) !== JSON.stringify(base);
  };

  const updateDraft = <K extends keyof EngineDraft>(id: string, key: K, value: EngineDraft[K]) => {
    setDrafts((prev) => ({
      ...prev,
      [id]: { ...(prev[id] || EMPTY_DRAFT), [key]: value },
    }));
  };

  const handleSaveEngine = async (id: string, name: string) => {
    const draft = drafts[id];
    if (!draft) return;
    setSavingEngine(id);
    try {
      const payload = buildEnginePayload(id, draft);
      const res = await api.settings.putSubmissions({ engines: { [id]: payload } });
      applySettingsResponse(res);
      setTestStates((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
      toast.success(`${name} 配置已保存`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '保存失败，请重试');
    } finally {
      setSavingEngine(null);
    }
  };

  const handleTestEngine = async (id: string) => {
    setTestingEngine(id);
    setTestStates((prev) => ({ ...prev, [id]: { ok: false } }));
    try {
      const result = await api.submissions.testEngine(id);
      setTestStates((prev) => ({ ...prev, [id]: { ok: result.ok, result } }));
      if (result.ok) toast.success('连通测试成功');
      else toast.error(result.message || '连通测试失败');
      setTick((t) => t + 1);
    } catch (err) {
      const message = err instanceof Error ? err.message : '连通测试失败';
      setTestStates((prev) => ({ ...prev, [id]: { ok: false, error: message } }));
      toast.error(message);
    } finally {
      setTestingEngine(null);
    }
  };

  const policyDirty =
    policy.auto_submit_on_publish !== policyBaseline.auto_submit_on_publish ||
    policy.auto_submit_on_update !== policyBaseline.auto_submit_on_update ||
    policy.scheduled_retry !== policyBaseline.scheduled_retry;

  const handleSavePolicy = async () => {
    setPolicySaving(true);
    try {
      const res = await api.settings.putSubmissions({ ...policy });
      applySettingsResponse(res);
      toast.success('自动提交通道策略已保存');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '保存失败，请重试');
    } finally {
      setPolicySaving(false);
    }
  };

  const pollJob = useCallback(
    (id: number) => {
      const step = async () => {
        try {
          const res = await api.submissions.job(id);
          setJob(res);
          if (res.status === 'done' || res.status === 'failed') {
            clearPoll();
            setSubmitting(false);
            if (res.status === 'done') toast.success(res.message || '提交任务已完成');
            else toast.error(res.message || '提交任务失败');
            setTick((t) => t + 1);
            return;
          }
          pollTimer.current = window.setTimeout(() => void step(), 1500);
        } catch (err) {
          clearPoll();
          setSubmitting(false);
          toast.error(err instanceof Error ? err.message : '查询提交进度失败');
        }
      };
      void step();
    },
    [clearPoll, toast],
  );

  const startSubmit = async (body: SubmissionSubmitReq) => {
    clearPoll();
    setSubmitting(true);
    setJob(null);
    try {
      const res = await api.submissions.submit(body);
      setJob({
        id: res.job_id,
        type: 'submit',
        status: 'pending',
        progress: 0,
        message: '提交任务已创建，等待执行',
        created_at: '',
        finished_at: null,
      });
      pollJob(res.job_id);
    } catch (err) {
      setSubmitting(false);
      toast.error(err instanceof Error ? err.message : '发起提交失败');
    }
  };

  const parsedUrls = urlText
    .split(/[\r\n]+/)
    .map((line) => line.trim())
    .filter(Boolean);

  const handleManualSubmit = () => {
    if (targetEngines.length === 0) {
      toast.error('请至少勾选一个目标引擎');
      return;
    }
    if (sourceMode === 'articles' && selectedArticleIds.length === 0) {
      toast.error('请选择至少一篇已发布文章');
      return;
    }
    if (sourceMode === 'urls' && parsedUrls.length === 0) {
      toast.error('请至少输入一条 URL');
      return;
    }
    const body: SubmissionSubmitReq = {
      engines: targetEngines,
      mode: 'manual',
    };
    if (sourceMode === 'articles') body.article_ids = selectedArticleIds;
    else body.urls = parsedUrls;
    void startSubmit(body);
  };

  const filteredArticles = articles.filter((a) => {
    const q = articleQuery.trim().toLowerCase();
    if (!q) return true;
    return (a.title || '').toLowerCase().includes(q) || (a.slug || '').toLowerCase().includes(q);
  });

  const toggleArticle = (id: number) => {
    setSelectedArticleIds((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  };

  const toggleTargetEngine = (id: string) => {
    setTargetEngines((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  };

  const submitEngineOptions = (settings?.engines || []).filter((e) => e.id !== 'baidu_js');
  const logEngineOptions = Array.from(
    new Set([
      ...(settings?.engines || []).map((e) => e.id),
      ...(overview?.engines || []).map((e) => e.engine),
      ...(logs?.items || []).map((l) => l.engine),
    ].filter(Boolean)),
  );
  const kpis = overview?.kpis;

  const header = (
    <PageHeader
      title="收录提交"
      description="配置各搜索引擎提交通道，发布后自动通知抓取。"
      actions={
        <>
          <Segmented value={range} onChange={setRange} options={RANGE_OPTIONS} ariaLabel="统计时间范围" />
          <Button
            variant="primary"
            icon={<Icon name="external" size={16} />}
            loading={submitting}
            onClick={() => setConfirmAll(true)}
          >
            提交全部已发布
          </Button>
        </>
      }
    />
  );

  if (settingsLoading && !settings) {
    return (
      <div>
        {header}
        <div className="submissions-kpis">
          {[0, 1, 2, 3, 4].map((i) => (
            <div className="kpi-card card" key={i}>
              <Skeleton width={72} height={12} />
              <div className="kpi-skel-value">
                <Skeleton width="58%" height={30} />
              </div>
            </div>
          ))}
        </div>
        <div className="submission-engine-grid">
          {[0, 1, 2, 3].map((i) => (
            <div className="card submission-engine-card" key={i}>
              <Skeleton width={140} height={16} />
              <Skeleton height={220} radius={8} />
            </div>
          ))}
        </div>
      </div>
    );
  }

  if (settingsError && !settings) {
    return (
      <div>
        {header}
        <div className="card">
          <Empty
            title="收录提交配置加载失败"
            description={settingsError}
            action={
              <Button variant="primary" icon={<Icon name="refresh" size={16} />} onClick={() => void loadSettings()}>
                重新加载
              </Button>
            }
          />
        </div>
      </div>
    );
  }

  return (
    <div>
      {header}
      <LoadingBar active={overviewLoading || logsLoading} />

      <Alert kind="info" title="提交说明" className="submission-notice">
        <p>提交仅通知搜索引擎来抓取页面，不保证收录、排名或展示效果；重复提交不会提升收录结果，请留意各平台配额。</p>
        <p>Google Indexing API 主要面向 JobPosting、BroadcastEvent 等限时内容，普通网页建议同时使用 sitemap.xml 与 Search Console。</p>
        <p>
          ChatGPT、Perplexity、豆包、Kimi、DeepSeek 等 AI 搜索引擎无公开 URL 提交 API，可通过 <code className="code-inline">/llms.txt</code> 与{' '}
          <code className="code-inline">/sitemap.xml</code> 提升可发现性。
        </p>
      </Alert>

      {job && (
        <Card className="submission-job-card" title="提交任务进度" subtitle={`任务 #${job.id}`}>
          <div className="batch-progress">
            <div className="batch-progress-head">
              <div className="batch-progress-status">
                <Badge tone={job.status === 'done' ? 'ok' : job.status === 'failed' ? 'danger' : 'info'}>
                  {job.status === 'done' ? '已完成' : job.status === 'failed' ? '失败' : job.status === 'running' ? '进行中' : '等待中'}
                </Badge>
                <span className="batch-progress-title">
                  已完成 <span className="num">{Math.min(100, Math.max(0, Number(job.progress) || 0))}%</span>
                </span>
              </div>
              <span className="batch-progress-pct num">{Math.min(100, Math.max(0, Number(job.progress) || 0))}%</span>
            </div>
            <div
              className={`progress ${job.status !== 'done' && job.status !== 'failed' && !job.progress ? 'progress--indeterminate' : ''}`}
              role="progressbar"
              aria-label="提交任务进度"
              aria-valuenow={Math.min(100, Math.max(0, Number(job.progress) || 0))}
              aria-valuemin={0}
              aria-valuemax={100}
            >
              <div
                className="progress-bar"
                style={{ width: `${Math.min(100, Math.max(0, Number(job.progress) || 0))}%` }}
              />
            </div>
            {job.message && <div className="batch-progress-msg">{job.message}</div>}
          </div>
        </Card>
      )}

      <div className="submissions-kpis">
        <div className="kpi-card card">
          <div className="kpi-label">提交 URL 数</div>
          <div className="kpi-value num">{formatNumber(kpis?.urls_submitted)}</div>
          <div className="kpi-foot"><span className="kpi-compare">区间内成功提交的 URL 次数</span></div>
        </div>
        <div className="kpi-card card">
          <div className="kpi-label">成功</div>
          <div className="kpi-value num">{formatNumber(kpis?.success)}</div>
          <div className="kpi-foot"><span className="kpi-compare">引擎接受抓取通知的次数</span></div>
        </div>
        <div className="kpi-card card">
          <div className="kpi-label">失败</div>
          <div className="kpi-value num">{formatNumber(kpis?.failed)}</div>
          <div className="kpi-foot"><span className="kpi-compare">未成功送达的次数</span></div>
        </div>
        <div className="kpi-card card">
          <div className="kpi-label">成功率</div>
          <div className="kpi-value num">{overview ? formatPercent(kpis?.success_rate, 1) : '—'}</div>
          <div className="kpi-foot"><span className="kpi-compare">成功 /（成功 + 失败）</span></div>
        </div>
        <div className="kpi-card card">
          <div className="kpi-label">启用引擎数</div>
          <div className="kpi-value num">{formatNumber(kpis?.enabled_engines)}</div>
          <div className="kpi-foot"><span className="kpi-compare">免配置 {formatNumber(kpis?.zero_config_engines)} 个</span></div>
        </div>
      </div>

      {overviewError && (
        <Alert
          kind="danger"
          className="page-alert"
          actions={<Button size="sm" variant="secondary" onClick={() => setTick((t) => t + 1)}>重试</Button>}
        >
          {overviewError}
        </Alert>
      )}

      <Card
        title="自动提交策略"
        subtitle="发布或更新已发布文章时自动通知启用中的引擎；定时补提会重试失败引擎。"
      >
        <div className="stack-form">
          <SwitchRow
            title="发布文章后自动提交"
            desc="文章发布成功即异步通知抓取，不影响发布主流程。"
            checked={policy.auto_submit_on_publish}
            onChange={(v) => setPolicy((prev) => ({ ...prev, auto_submit_on_publish: v }))}
          />
          <SwitchRow
            title="更新已发布文章后自动提交"
            desc="已发布文章内容更新后重新通知引擎抓取。"
            checked={policy.auto_submit_on_update}
            onChange={(v) => setPolicy((prev) => ({ ...prev, auto_submit_on_update: v }))}
          />
          <SwitchRow
            title="定时补提交"
            desc="按固定周期扫描已发布文章，对未成功送达的引擎重试提交。"
            checked={policy.scheduled_retry}
            onChange={(v) => setPolicy((prev) => ({ ...prev, scheduled_retry: v }))}
          />
          <div className="form-footer">
            <span className="form-footer-note">策略变更后立即生效。</span>
            <Button variant="secondary" loading={policySaving} disabled={!policyDirty} onClick={() => void handleSavePolicy()}>
              保存策略
            </Button>
          </div>
        </div>
      </Card>

      <div className="submission-section-title">
        <h2>引擎配置</h2>
        <span>免配置通道默认开启；API Key 模式需填入凭据后启用。</span>
      </div>

      <div className="submission-engine-grid">
        {(settings?.engines || []).map((engine) => {
          const draft = drafts[engine.id] || EMPTY_DRAFT;
          const dirty = isDraftDirty(engine.id);
          const test = testStates[engine.id];
          const isTesting = testingEngine === engine.id;
          const isSaving = savingEngine === engine.id;
          const keyPrefix = `sub-${engine.id}`;

          return (
            <Card
              className="submission-engine-card"
              key={engine.id}
              title={engine.name}
              action={
                <div className="submission-engine-badges">
                  <Badge tone={engine.mode === 'zero_config' ? 'info' : 'neutral'} dot={false}>
                    {engine.mode === 'zero_config' ? '免配置' : 'API Key'}
                  </Badge>
                  <Badge tone={engine.enabled ? 'ok' : 'neutral'}>{engine.enabled ? '已启用' : '未启用'}</Badge>
                </div>
              }
            >
              <div className="submission-engine-body">
                <p className="submission-engine-hint">{engine.hint || submissionEngineLabel(engine.id)}</p>

                <div className="form-switch-box">
                  <SwitchRow
                    title="启用该引擎"
                    desc={engine.configured ? '已就绪，可在自动提交中使用。' : '请先完成所需配置再启用。'}
                    checked={draft.enabled}
                    onChange={(v) => updateDraft(engine.id, 'enabled', v)}
                    label={`启用 ${engine.name}`}
                  />
                </div>

                {engine.id === 'indexnow' && (
                  <div className="stack-form">
                    <div className="submission-key-box">
                      <div className="submission-key-row">
                        <span className="submission-key-label">自动生成 Key</span>
                        <code className="mono submission-key-value" title={settings?.indexnow_key || ''}>
                          {settings?.indexnow_key || '—'}
                        </code>
                        {settings?.indexnow_key && <CopyButton text={settings.indexnow_key} label="复制 IndexNow Key" />}
                      </div>
                      <div className="submission-key-row">
                        <span className="submission-key-label">固定验证地址</span>
                        <code className="mono submission-key-value" title={settings?.indexnow_key_location || ''}>
                          {settings?.indexnow_key_location || '—'}
                        </code>
                        {settings?.indexnow_key_location && (
                          <CopyButton text={settings.indexnow_key_location} label="复制固定验证地址" />
                        )}
                      </div>
                    </div>
                    <div className="submission-key-note">
                      系统同时托管 <code className="code-inline">/indexnow.txt</code>、
                      <code className="code-inline">/indexnow-key.txt</code> 与{' '}
                      <code className="code-inline">/{'{key}'}.txt</code>，可直接通过 IndexNow 官方校验。
                    </div>
                    <Field
                      label="自定义 Key（可选）"
                      htmlFor={`${keyPrefix}-key`}
                      hint="8 至 128 位字母、数字或短横线；留空由系统自动生成并持久化。"
                    >
                      <Input
                        id={`${keyPrefix}-key`}
                        value={draft.key}
                        onChange={(e) => updateDraft(engine.id, 'key', e.target.value)}
                        placeholder={settings?.indexnow_key ? '留空沿用当前 Key' : '留空自动生成'}
                        autoComplete="off"
                      />
                    </Field>
                  </div>
                )}

                {engine.id === 'baidu_js' && (
                  <div className="submission-key-box">
                    <div className="submission-key-row">
                      <span className="submission-key-label">推送脚本</span>
                      <code className="mono submission-key-value" title={settings?.baidu_js_script || ''}>
                        {settings?.baidu_js_script || 'https://zz.bdstatic.com/linksubmit/push.js'}
                      </code>
                      {settings?.baidu_js_script && (
                        <CopyButton text={settings.baidu_js_script} label="复制百度推送脚本地址" />
                      )}
                    </div>
                    <div className="submission-key-note">
                      页面端行为：启用后由百度蜘蛛访问已发布文章页时自动推送，不产生服务端提交记录，也无需测试连通。
                    </div>
                  </div>
                )}

                {engine.id === 'baidu_api' && (
                  <Field
                    label="普通收录 Token"
                    htmlFor={`${keyPrefix}-token`}
                    hint="在百度搜索资源平台获取；凭据加密存储，留空表示保留原值。"
                  >
                    <Input
                      id={`${keyPrefix}-token`}
                      type="password"
                      value={draft.token}
                      onChange={(e) => updateDraft(engine.id, 'token', e.target.value)}
                      placeholder={engine.has_credential ? `已保存：${engine.credential_mask}（留空不改）` : '请输入 Token'}
                      autoComplete="new-password"
                    />
                  </Field>
                )}

                {engine.id === 'bing_api' && (
                  <Field
                    label="Bing API Key"
                    htmlFor={`${keyPrefix}-apikey`}
                    hint="在 Bing Webmaster Tools 获取；凭据加密存储，留空表示保留原值。"
                  >
                    <Input
                      id={`${keyPrefix}-apikey`}
                      type="password"
                      value={draft.api_key}
                      onChange={(e) => updateDraft(engine.id, 'api_key', e.target.value)}
                      placeholder={engine.has_credential ? `已保存：${engine.credential_mask}（留空不改）` : '请输入 API Key'}
                      autoComplete="new-password"
                    />
                  </Field>
                )}

                {engine.id === 'google_indexing' && (
                  <Field
                    label="Service Account JSON"
                    htmlFor={`${keyPrefix}-sa`}
                    hint="仅保存于本地加密库，不回显明文；留空不改。Indexing API 主要面向限时内容，普通网页建议同时使用 sitemap.xml 与 Search Console。"
                  >
                    <Textarea
                      id={`${keyPrefix}-sa`}
                      className="textarea--mono"
                      rows={5}
                      value={draft.service_account_json}
                      onChange={(e) => updateDraft(engine.id, 'service_account_json', e.target.value)}
                      placeholder={engine.has_credential ? `已保存：${engine.credential_mask}（留空不改）` : '粘贴服务账号 JSON 全文'}
                      autoComplete="off"
                    />
                  </Field>
                )}

                {engine.id === 'so360' && (
                  <div className="stack-form">
                    <Field
                      label="推送 Token"
                      htmlFor={`${keyPrefix}-token`}
                      hint="凭据加密存储，留空表示保留原值；接口以 360 站长平台当前说明为准。"
                    >
                      <Input
                        id={`${keyPrefix}-token`}
                        type="password"
                        value={draft.token}
                        onChange={(e) => updateDraft(engine.id, 'token', e.target.value)}
                        placeholder={engine.has_credential ? `已保存：${engine.credential_mask}（留空不改）` : '请输入 Token'}
                        autoComplete="new-password"
                      />
                    </Field>
                    <Field label="自定义 Endpoint（可选）" htmlFor={`${keyPrefix}-endpoint`} hint="留空使用默认 360 推送地址。">
                      <Input
                        id={`${keyPrefix}-endpoint`}
                        value={draft.endpoint}
                        onChange={(e) => updateDraft(engine.id, 'endpoint', e.target.value)}
                        placeholder="https://data.360.cn/api/submit"
                        autoComplete="off"
                      />
                    </Field>
                  </div>
                )}

                {engine.id === 'custom_webhook' && (
                  <div className="stack-form">
                    <Field label="Endpoint" htmlFor={`${keyPrefix}-endpoint`} required>
                      <Input
                        id={`${keyPrefix}-endpoint`}
                        value={draft.endpoint}
                        onChange={(e) => updateDraft(engine.id, 'endpoint', e.target.value)}
                        placeholder="https://example.com/submit"
                        autoComplete="off"
                      />
                    </Field>
                    <div className="field-row">
                      <Field label="请求方法" htmlFor={`${keyPrefix}-method`}>
                        <Select
                          id={`${keyPrefix}-method`}
                          value={draft.method}
                          onChange={(e) => updateDraft(engine.id, 'method', e.target.value)}
                        >
                          <option value="POST">POST</option>
                          <option value="PUT">PUT</option>
                        </Select>
                      </Field>
                      <Field label="Token（可选）" htmlFor={`${keyPrefix}-token`} hint="凭据加密存储，留空不改。">
                        <Input
                          id={`${keyPrefix}-token`}
                          type="password"
                          value={draft.token}
                          onChange={(e) => updateDraft(engine.id, 'token', e.target.value)}
                          placeholder={engine.has_credential ? `已保存：${engine.credential_mask}（留空不改）` : '可选'}
                          autoComplete="new-password"
                        />
                      </Field>
                    </div>
                    <Field
                      label="请求头 JSON（可选）"
                      htmlFor={`${keyPrefix}-headers`}
                      hint={'例如 {"Content-Type": "application/json"}。'}
                    >
                      <Textarea
                        id={`${keyPrefix}-headers`}
                        className="textarea--mono"
                        rows={3}
                        value={draft.headers_json}
                        onChange={(e) => updateDraft(engine.id, 'headers_json', e.target.value)}
                        placeholder='{"Content-Type": "application/json"}'
                      />
                    </Field>
                    <Field
                      label="请求体模板（可选）"
                      htmlFor={`${keyPrefix}-body`}
                      hint="支持 {{urls}}、{{url}}、{{site_url}}、{{token}} 占位符；留空使用默认负载。"
                    >
                      <Textarea
                        id={`${keyPrefix}-body`}
                        className="textarea--mono"
                        rows={3}
                        value={draft.body_template}
                        onChange={(e) => updateDraft(engine.id, 'body_template', e.target.value)}
                        placeholder='{"urls": {{urls}}}'
                      />
                    </Field>
                    <div className="form-switch-box">
                      <SwitchRow
                        title="批量模式"
                        desc="开启后一次请求发送多个 URL，关闭则逐条发送。"
                        checked={draft.batch_mode}
                        onChange={(v) => updateDraft(engine.id, 'batch_mode', v)}
                        label={`${engine.name}批量模式`}
                      />
                    </div>
                  </div>
                )}

                {test && (
                  <div className={`test-result ${test.ok ? 'test-result--ok' : 'test-result--danger'}`}>
                    <div className="test-result-head">
                      <span className="test-result-dot" />
                      <strong>{test.ok ? '连通测试成功' : '连通测试失败'}</strong>
                    </div>
                    {test.result && (
                      <div className="test-result-metrics">
                        <span>
                          HTTP <b className="num">{test.result.http_status || '—'}</b>
                        </span>
                        <span>
                          延迟 <b className="num">{formatNumber(test.result.latency_ms)} ms</b>
                        </span>
                      </div>
                    )}
                    {(test.result?.message || test.error) && (
                      <div className="test-result-msg">{test.result?.message || test.error}</div>
                    )}
                  </div>
                )}

                {engine.id !== 'baidu_js' && (
                  <div className="submission-engine-test-hint">
                    测试会向站点首页 URL 发起一次真实提交并消耗一次配额；未保存的凭据请先保存配置。
                  </div>
                )}

                <div className="form-footer submission-engine-footer">
                  <Button
                    variant="secondary"
                    loading={isSaving}
                    disabled={!dirty}
                    onClick={() => void handleSaveEngine(engine.id, engine.name)}
                  >
                    保存配置
                  </Button>
                  {engine.id !== 'baidu_js' && (
                    <Button
                      variant="ghost"
                      loading={isTesting}
                      icon={<Icon name="external" size={15} />}
                      onClick={() => void handleTestEngine(engine.id)}
                    >
                      测试连通
                    </Button>
                  )}
                </div>
              </div>
            </Card>
          );
        })}
      </div>

      <Card title="手动提交" subtitle="选择已发布文章或输入任意 URL，通知选中的引擎抓取。">
        <div className="stack-form">
          <div className="submission-source-head">
            <Segmented value={sourceMode} onChange={setSourceMode} options={SOURCE_OPTIONS} ariaLabel="提交来源" />
            {sourceMode === 'articles' && (
              <span className="toolbar-count">已选 {selectedArticleIds.length} 篇</span>
            )}
          </div>

          {sourceMode === 'articles' ? (
            <div className="submission-picker">
              {articlesLoading ? (
                <div className="skel-lines">
                  {[0, 1, 2].map((i) => <Skeleton key={i} height={28} />)}
                </div>
              ) : articles.length === 0 ? (
                <Empty compact title="暂无已发布文章" description="发布文章后即可在此选择并提交通知引擎抓取。" />
              ) : (
                <>
                  <div className="toolbar toolbar--inset">
                    <div className="toolbar-left">
                      <div className="input-icon">
                        <Icon name="search" size={16} />
                        <Input
                          className="input"
                          value={articleQuery}
                          onChange={(e) => setArticleQuery(e.target.value)}
                          placeholder="搜索文章标题或 slug"
                          aria-label="搜索已发布文章"
                        />
                      </div>
                    </div>
                    <div className="toolbar-right">
                      <Button size="sm" variant="ghost" onClick={() => setSelectedArticleIds(filteredArticles.map((a) => a.id))}>
                        全选当前
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => setSelectedArticleIds([])} disabled={selectedArticleIds.length === 0}>
                        清空
                      </Button>
                    </div>
                  </div>
                  <div className="submission-article-list">
                    {filteredArticles.map((article) => (
                      <label className="submission-check-row" key={article.id}>
                        <input
                          type="checkbox"
                          checked={selectedArticleIds.includes(article.id)}
                          onChange={() => toggleArticle(article.id)}
                        />
                        <span className="submission-check-main">
                          <span className="submission-check-title">{article.title || '未命名文章'}</span>
                          <span className="submission-check-sub mono">/blog/{article.slug}</span>
                        </span>
                      </label>
                    ))}
                    {filteredArticles.length === 0 && (
                      <div className="submission-check-empty">没有匹配的文章，请调整搜索词。</div>
                    )}
                  </div>
                </>
              )}
            </div>
          ) : (
            <Field
              label="URL 列表"
              htmlFor="submission-urls"
              hint="每行一条完整 URL（含 https://），仅通知引擎抓取，不保证收录。"
            >
              <Textarea
                id="submission-urls"
                className="textarea--mono"
                rows={6}
                value={urlText}
                onChange={(e) => setUrlText(e.target.value)}
                placeholder={'https://example.com/blog/article-one\nhttps://example.com/blog/article-two'}
              />
              <div className="field-hint">已输入 {parsedUrls.length} 条 URL</div>
            </Field>
          )}

          <div className="submission-target-block">
            <div className="submission-block-title">目标引擎</div>
            {submitEngineOptions.length === 0 ? (
              <div className="field-hint">暂无可选引擎，请先加载配置。</div>
            ) : (
              <div className="submission-engine-checks">
                {submitEngineOptions.map((engine) => (
                  <label className="submission-check-row" key={engine.id}>
                    <input
                      type="checkbox"
                      checked={targetEngines.includes(engine.id)}
                      onChange={() => toggleTargetEngine(engine.id)}
                    />
                    <span className="submission-check-main">
                      <span className="submission-check-title">{engine.name}</span>
                      <span className="submission-check-sub">
                        {engine.mode === 'zero_config' ? '免配置' : 'API Key'}
                        {engine.has_credential ? ' · 已配置凭据' : engine.mode === 'api_key' ? ' · 未配置凭据' : ''}
                      </span>
                    </span>
                  </label>
                ))}
              </div>
            )}
          </div>

          <div className="form-footer">
            <span className="form-footer-note">提交任务在后台执行，可在下方进度条与提交记录中查看结果。</span>
            <Button
              variant="primary"
              loading={submitting}
              icon={<Icon name="external" size={16} />}
              onClick={handleManualSubmit}
            >
              立即提交
            </Button>
          </div>
        </div>
      </Card>

      <Card title="提交记录" subtitle="按时间倒序展示通知引擎抓取的结果">
        <div className="toolbar toolbar--inset">
          <div className="toolbar-left">
            <Select
              className="toolbar-select"
              value={logEngine}
              onChange={(e) => {
                setLogEngine(e.target.value);
                setLogPage(1);
              }}
              aria-label="按引擎筛选"
            >
              <option value="">全部引擎</option>
              {logEngineOptions.map((id) => (
                <option key={id} value={id}>{submissionEngineLabel(id)}</option>
              ))}
            </Select>
            <Select
              className="toolbar-select"
              value={logStatus}
              onChange={(e) => {
                setLogStatus(e.target.value);
                setLogPage(1);
              }}
              aria-label="按状态筛选"
            >
              <option value="">全部状态</option>
              <option value="success">成功</option>
              <option value="failed">失败</option>
            </Select>
            {(logEngine || logStatus) && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  setLogEngine('');
                  setLogStatus('');
                  setLogPage(1);
                }}
              >
                清除筛选
              </Button>
            )}
          </div>
          <div className="toolbar-right">
            <Button
              variant="secondary"
              iconOnly
              icon={<Icon name="refresh" size={16} />}
              onClick={() => setTick((t) => t + 1)}
              disabled={logsLoading}
              aria-label="刷新提交记录"
              title="刷新提交记录"
            />
          </div>
        </div>

        {logsError && (
          <Alert
            kind="danger"
            className="page-alert"
            actions={<Button size="sm" variant="secondary" onClick={() => setTick((t) => t + 1)}>重试</Button>}
          >
            {logsError}
          </Alert>
        )}

        {logsLoading && !logs ? (
          <div className="list-skeleton">
            {[0, 1, 2, 3].map((i) => (
              <div className="list-skeleton-row" key={i}>
                <Skeleton width={110} height={12} />
                <Skeleton width={80} height={22} radius={999} />
                <Skeleton width="28%" height={12} />
                <Skeleton width={60} height={12} />
                <Skeleton width={60} height={22} radius={999} />
              </div>
            ))}
          </div>
        ) : logs && logs.items.length > 0 ? (
          <div className="submission-logs-card">
            <div className="desktop-only">
              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr>
                      <th>时间</th>
                      <th>引擎</th>
                      <th>URL</th>
                      <th>触发方式</th>
                      <th>状态</th>
                      <th className="num">HTTP</th>
                      <th>消息</th>
                    </tr>
                  </thead>
                  <tbody>
                    {logs.items.map((item) => (
                      <tr key={item.id}>
                        <td className="td-time">{formatDateTime(item.ts)}</td>
                        <td>{submissionEngineLabel(item.engine)}</td>
                        <td>
                          <span className="mono submission-url-cell" title={item.url}>
                            {truncate(item.url || '—', 44)}
                          </span>
                        </td>
                        <td>{SUBMISSION_MODE_LABELS[item.mode] || item.mode || '—'}</td>
                        <td>
                          <Badge tone={statusTone(item.status)}>
                            {SUBMISSION_STATUS_LABELS[item.status] || item.status || '未知'}
                          </Badge>
                        </td>
                        <td className="num">{item.http_status || '—'}</td>
                        <td>
                          <span className="submission-msg-cell" title={item.message || ''}>
                            {item.message ? truncate(item.message, 42) : '—'}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            <div className="mobile-only mobile-list">
              {logs.items.map((item) => (
                <div className="m-card" key={item.id}>
                  <div className="m-card-top">
                    <span className="m-card-title mono" title={item.url}>
                      {truncate(item.url || '—', 60)}
                    </span>
                    <Badge tone={statusTone(item.status)}>
                      {SUBMISSION_STATUS_LABELS[item.status] || item.status || '未知'}
                    </Badge>
                  </div>
                  <div className="m-card-sub">
                    {[
                      submissionEngineLabel(item.engine),
                      SUBMISSION_MODE_LABELS[item.mode] || item.mode || '—',
                      formatDateTime(item.ts),
                      item.http_status ? `HTTP ${item.http_status}` : '',
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </div>
                  {item.message && <div className="m-card-sub">{item.message}</div>}
                </div>
              ))}
            </div>
            <Pagination
              page={logs.page || logPage}
              pageSize={logs.page_size || PAGE_SIZE}
              total={logs.total}
              onChange={setLogPage}
              disabled={logsLoading}
            />
          </div>
        ) : !logsError ? (
          <Empty
            compact
            title={logEngine || logStatus ? '没有符合条件的提交记录' : '暂无提交记录'}
            description={
              logEngine || logStatus
                ? '尝试调整引擎或状态筛选条件。'
                : '启用引擎并提交文章后，通知结果会记录在这里。'
            }
            action={
              logEngine || logStatus ? (
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    setLogEngine('');
                    setLogStatus('');
                    setLogPage(1);
                  }}
                >
                  清除筛选
                </Button>
              ) : undefined
            }
          />
        ) : null}
      </Card>

      <Confirm
        open={confirmAll}
        title="提交全部已发布文章"
        confirmText="确认提交"
        loading={submitting}
        message={
          <>
            将向所有已启用且已配置的引擎（不含百度自动推送 JS）通知抓取全部已发布文章。此操作仅通知引擎抓取，不保证收录，且可能消耗平台配额；已成功且未变更的 URL 会自动去重。
          </>
        }
        onCancel={() => {
          if (!submitting) setConfirmAll(false);
        }}
        onConfirm={() => {
          setConfirmAll(false);
          void startSubmit({ all_published: true, mode: 'manual' });
        }}
      />
    </div>
  );
}
