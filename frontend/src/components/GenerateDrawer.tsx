import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../lib/api';
import type { Article, Keyword } from '../lib/types-data';
import { useToast } from '../lib/toast';
import { Alert } from './Alert';
import { Button } from './Button';
import { Drawer } from './Drawer';
import { Field, Input, SwitchRow } from './Field';
import { Icon } from './Icon';
import { Segmented } from './Segmented';
import { Spinner } from './Spinner';

interface GenerateDrawerProps {
  open: boolean;
  onClose: () => void;
  onDone: (article: Article) => void;
}

type LengthKey = 'short' | 'medium' | 'long';

const LENGTH_OPTIONS: { value: LengthKey; label: string }[] = [
  { value: 'short', label: '短' },
  { value: 'medium', label: '中' },
  { value: 'long', label: '长' },
];

const LENGTH_HINTS: Record<LengthKey, string> = {
  short: '精简：聚焦核心结论与关键要点。',
  medium: '标准：结构完整，包含对比表格与 FAQ。',
  long: '深度：覆盖更多长尾问题与论据。',
};

const ANGLE_PRESETS = ['对比评测', '选型指南', '概念科普', '行业趋势', '实操教程'];

type GenStatus = 'idle' | 'generating' | 'error';

function wait(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) {
      reject(new DOMException('Aborted', 'AbortError'));
      return;
    }
    const timer = window.setTimeout(() => {
      signal.removeEventListener('abort', onAbort);
      resolve();
    }, ms);
    const onAbort = () => {
      window.clearTimeout(timer);
      reject(new DOMException('Aborted', 'AbortError'));
    };
    signal.addEventListener('abort', onAbort, { once: true });
  });
}

export function GenerateDrawer({ open, onClose, onDone }: GenerateDrawerProps) {
  const toast = useToast();
  const [keyword, setKeyword] = useState('');
  const [title, setTitle] = useState('');
  const [angle, setAngle] = useState('');
  const [tone, setTone] = useState('');
  const [length, setLength] = useState<LengthKey>('medium');
  const [autoPublish, setAutoPublish] = useState(false);
  const [keywords, setKeywords] = useState<Keyword[]>([]);
  const [defaultTone, setDefaultTone] = useState('');
  const [status, setStatus] = useState<GenStatus>('idle');
  const [progressText, setProgressText] = useState('');
  const [progress, setProgress] = useState(0);
  const [fieldError, setFieldError] = useState('');
  const [errorMsg, setErrorMsg] = useState('');
  const abortRef = useRef<AbortController | null>(null);
  const closedRef = useRef(false);

  useEffect(() => {
    if (!open) return;
    closedRef.current = false;
    abortRef.current?.abort();
    abortRef.current = null;
    setKeyword('');
    setTitle('');
    setAngle('');
    setTone('');
    setLength('medium');
    setAutoPublish(false);
    setStatus('idle');
    setProgressText('');
    setProgress(0);
    setFieldError('');
    setErrorMsg('');
    let alive = true;
    api.keywords
      .list({ status: 'active', page: 1, page_size: 100 })
      .then((res) => {
        if (alive) setKeywords(res.items.slice(0, 100));
      })
      .catch(() => undefined);
    api.settings
      .getSite()
      .then((site) => {
        if (alive) setDefaultTone(site.default_tone || '');
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [open]);

  useEffect(
    () => () => {
      abortRef.current?.abort();
    },
    [],
  );

  const handleClose = useCallback(() => {
    closedRef.current = true;
    abortRef.current?.abort();
    abortRef.current = null;
    onClose();
  }, [onClose]);

  const handleCancel = () => {
    abortRef.current?.abort();
    abortRef.current = null;
  };

  const start = async () => {
    const kw = keyword.trim();
    if (!kw) {
      setFieldError('请输入或选择一个关键词');
      return;
    }
    if (status === 'generating') return;
    setFieldError('');
    setErrorMsg('');
    setProgressText('已提交生成任务，等待 AI 响应…');
    setProgress(5);
    setStatus('generating');
    const controller = new AbortController();
    abortRef.current = controller;
    try {
      const task = await api.articles.generateAsync({
        keyword: kw,
        title: title.trim() || undefined,
        angle: angle.trim() || undefined,
        tone: tone.trim() || undefined,
        length,
        auto_publish: autoPublish,
      });
      const deadline = Date.now() + 300000;
      let transient = 0;
      while (Date.now() < deadline) {
        await wait(2000, controller.signal);
        let job;
        try {
          job = await api.jobs.get(task.job_id);
          transient = 0;
        } catch (pollErr) {
          if (pollErr instanceof Error && pollErr.name === 'AbortError') throw pollErr;
          transient += 1;
          if (transient >= 5) throw new Error('查询生成状态失败，请检查网络连接后重试');
          continue;
        }
        setProgress(job.progress || 10);
        setProgressText(job.message || '正在生成…');
        if (job.status === 'done') {
          const articleId = job.result?.article_id;
          if (!articleId) throw new Error('生成完成但未找到文章记录，请刷新文章列表');
          const article = await api.articles.get(articleId);
          abortRef.current = null;
          toast.success(article.status === 'published' ? '文章已生成并发布' : '文章已生成');
          onDone(article);
          return;
        }
        if (job.status === 'failed') {
          throw new Error(job.message || '生成失败，请检查 AI 配置后重试');
        }
      }
      throw new Error('生成超时，请在文章列表中稍后查看结果');
    } catch (err) {
      abortRef.current = null;
      if (err instanceof Error && err.name === 'AbortError') {
        setStatus('idle');
        if (!closedRef.current) toast.info('已停止等待，生成任务仍在后台继续');
        return;
      }
      setStatus('error');
      setErrorMsg(err instanceof Error ? err.message : '生成失败，请稍后重试');
      if (closedRef.current) return;
    }
  };

  const streaming = status === 'generating';
  const suggestionKeywords = keywords.slice(0, 6);
  const showPreview = streaming || status === 'error';

  return (
    <Drawer
      open={open}
      onClose={handleClose}
      title="AI 生成文章"
      description="输入关键词与可选方向，AI 会按照 GEO 方法生成结构化文章。"
      footer={
        streaming ? (
          <>
            <span className="drawer-foot-note">正在后台生成，通常需要 30–120 秒</span>
            <Button variant="secondary" onClick={handleCancel}>
              停止生成
            </Button>
            <Button variant="primary" loading disabled>
              生成中
            </Button>
          </>
        ) : (
          <>
            <Button variant="secondary" onClick={handleClose}>
              取消
            </Button>
            <Button variant="primary" onClick={() => void start()} icon={<Icon name="ai" size={16} />}>
              {status === 'error' ? '重新生成' : '开始生成'}
            </Button>
          </>
        )
      }
    >
      <Field label="关键词" htmlFor="gen-keyword" required error={fieldError}>
        <Input
          id="gen-keyword"
          list="gen-keyword-list"
          value={keyword}
          onChange={(e) => {
            setKeyword(e.target.value);
            if (fieldError) setFieldError('');
          }}
          placeholder="输入目标关键词，或从建议中选择"
          autoComplete="off"
          invalid={!!fieldError}
          disabled={streaming}
        />
        <datalist id="gen-keyword-list">
          {keywords.map((item) => (
            <option key={item.id} value={item.keyword} />
          ))}
        </datalist>
      </Field>

      {suggestionKeywords.length > 0 && (
        <div className="suggest-block">
          <div className="suggest-label">活跃关键词</div>
          <div className="suggest-chips">
            {suggestionKeywords.map((item) => (
              <button
                key={item.id}
                type="button"
                className={`suggest-chip ${keyword === item.keyword ? 'is-active' : ''}`}
                onClick={() => {
                  setKeyword(item.keyword);
                  setFieldError('');
                }}
                disabled={streaming}
              >
                {item.keyword}
              </button>
            ))}
          </div>
        </div>
      )}

      <Field label="标题（可选）" htmlFor="gen-title" hint="留空时由 AI 根据关键词和角度自动拟定。">
        <Input
          id="gen-title"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="自定义文章标题"
          disabled={streaming}
        />
      </Field>

      <div className="field-row">
        <Field label="角度（可选）" htmlFor="gen-angle">
          <Input
            id="gen-angle"
            list="gen-angle-list"
            value={angle}
            onChange={(e) => setAngle(e.target.value)}
            placeholder="如：对比评测"
            autoComplete="off"
            disabled={streaming}
          />
          <datalist id="gen-angle-list">
            {ANGLE_PRESETS.map((item) => (
              <option key={item} value={item} />
            ))}
          </datalist>
        </Field>
        <Field label="语气（可选）" htmlFor="gen-tone" hint={defaultTone ? `留空使用站点默认语气：${defaultTone}` : undefined}>
          <Input
            id="gen-tone"
            value={tone}
            onChange={(e) => setTone(e.target.value)}
            placeholder={defaultTone ? `默认：${defaultTone}` : '如：专业、克制、可验证'}
            disabled={streaming}
          />
        </Field>
      </div>

      <Field label="篇幅" hint={LENGTH_HINTS[length]}>
        <div>
          <Segmented value={length} onChange={setLength} options={LENGTH_OPTIONS} ariaLabel="文章篇幅" />
        </div>
      </Field>

      <div className="drawer-switch">
        <SwitchRow
          title="生成后直接发布"
          desc="关闭时保存为草稿，可在文章详情页检查后再发布。"
          checked={autoPublish}
          onChange={setAutoPublish}
          disabled={streaming}
        />
      </div>

      {showPreview && (
        <div className="stream-section">
          <div className="stream-head">
            <span className="field-label">生成状态</span>
            {streaming && (
              <span className="stream-status">
                <Spinner size={13} />
                后台任务 · {progress}%
              </span>
            )}
          </div>
          {status === 'error' && (
            <Alert kind="danger" title="生成失败">
              {errorMsg || '生成失败，请检查 AI 配置后重试。'}
            </Alert>
          )}
          {streaming && (
            <div className="gen-progress" role="progressbar" aria-valuenow={progress} aria-valuemin={0} aria-valuemax={100}>
              <div className="gen-progress-bar" style={{ width: `${Math.max(5, Math.min(100, progress))}%` }} />
            </div>
          )}
          <p className="stream-status-text" aria-live="polite">
            {progressText}
          </p>
        </div>
      )}
    </Drawer>
  );
}
