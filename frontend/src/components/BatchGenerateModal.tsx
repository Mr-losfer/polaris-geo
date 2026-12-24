import { useEffect, useRef, useState } from 'react';
import { api } from '../lib/api';
import type { Job } from '../lib/types';
import { useToast } from '../lib/toast';
import { Alert } from './Alert';
import { StatusBadge } from './Badge';
import { Button } from './Button';
import { Icon } from './Icon';
import { Modal } from './Modal';
import { Spinner } from './Spinner';

interface BatchGenerateModalProps {
  open: boolean;
  onClose: () => void;
  onDone: () => void;
}

export function BatchGenerateModal({ open, onClose, onDone }: BatchGenerateModalProps) {
  const toast = useToast();
  const [mode, setMode] = useState<'all' | 'limit'>('all');
  const [limit, setLimit] = useState('5');
  const [starting, setStarting] = useState(false);
  const [jobId, setJobId] = useState<number | null>(null);
  const [job, setJob] = useState<Job | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pollError, setPollError] = useState<string | null>(null);
  const onDoneRef = useRef(onDone);
  onDoneRef.current = onDone;

  useEffect(() => {
    if (!open) return;
    setMode('all');
    setLimit('5');
    setStarting(false);
    setJobId(null);
    setJob(null);
    setError(null);
    setPollError(null);
  }, [open]);

  const start = async () => {
    let parsedLimit: number | undefined;
    if (mode === 'limit') {
      parsedLimit = Number(limit);
      if (!Number.isInteger(parsedLimit) || parsedLimit < 1 || parsedLimit > 100) {
        setError('请输入 1 到 100 之间的整数');
        return;
      }
    }
    setStarting(true);
    setError(null);
    setPollError(null);
    try {
      const body = parsedLimit !== undefined ? { status: 'active' as const, limit: parsedLimit } : { status: 'active' as const };
      const res = await api.keywords.batchGenerate(body);
      setJob({
        id: res.job_id,
        type: 'batch_article',
        status: 'pending',
        progress: 0,
        message: '任务已创建，等待执行',
        created_at: new Date().toISOString(),
        finished_at: null,
      });
      setJobId(res.job_id);
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建批量任务失败');
    } finally {
      setStarting(false);
    }
  };

  useEffect(() => {
    if (!open || jobId === null) return;
    let stopped = false;
    let timer: number | undefined;
    const poll = async () => {
      try {
        const res = await api.jobs.get(jobId);
        if (stopped) return;
        setJob(res);
        setPollError(null);
        if (res.status === 'done') {
          toast.success('批量生成任务已完成');
          onDoneRef.current();
          return;
        }
        if (res.status === 'failed') return;
      } catch (err) {
        if (stopped) return;
        setPollError(err instanceof Error ? err.message : '获取任务状态失败');
      }
      timer = window.setTimeout(poll, 1500);
    };
    timer = window.setTimeout(poll, 700);
    return () => {
      stopped = true;
      if (timer) window.clearTimeout(timer);
    };
  }, [open, jobId, toast]);

  const failed = job?.status === 'failed';
  const done = job?.status === 'done';
  const running = jobId !== null && !failed && !done;
  const progress = Math.max(0, Math.min(100, Math.round(job?.progress ?? 0)));

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="批量生成文章"
      description="为关键词库中的活跃关键词批量生成 GEO 文章，任务将在后台依次执行。"
      footer={
        jobId === null ? (
          <>
            <Button variant="secondary" onClick={onClose} disabled={starting}>
              取消
            </Button>
            <Button variant="primary" loading={starting} onClick={start} icon={<Icon name="ai" size={16} />}>
              开始生成
            </Button>
          </>
        ) : failed ? (
          <>
            <Button variant="secondary" onClick={onClose}>
              关闭
            </Button>
            <Button
              variant="primary"
              onClick={() => {
                setJobId(null);
                setJob(null);
                setError(null);
                setPollError(null);
              }}
            >
              重新设置
            </Button>
          </>
        ) : (
          <Button variant={done ? 'primary' : 'secondary'} onClick={onClose}>
            {done ? '完成' : '关闭'}
          </Button>
        )
      }
    >
      {jobId === null ? (
        <div className="batch-form">
          <div className="choice-list" role="radiogroup" aria-label="生成范围">
            <label className={`choice-card ${mode === 'all' ? 'is-active' : ''}`}>
              <input type="radio" name="batch-mode" checked={mode === 'all'} onChange={() => setMode('all')} />
              <div className="choice-card-body">
                <div className="choice-title">全部活跃关键词</div>
                <div className="choice-desc">为所有状态为「启用」的关键词依次生成文章。</div>
              </div>
            </label>
            <label className={`choice-card ${mode === 'limit' ? 'is-active' : ''}`}>
              <input type="radio" name="batch-mode" checked={mode === 'limit'} onChange={() => setMode('limit')} />
              <div className="choice-card-body">
                <div className="choice-title">仅生成指定数量</div>
                <div className="choice-desc">只处理前若干条活跃关键词，适合分批控制生成量。</div>
                <div className="choice-inline" onClick={(e) => e.preventDefault()}>
                  <span>最多生成</span>
                  <input
                    className="input input--sm choice-input"
                    type="number"
                    min={1}
                    max={100}
                    value={limit}
                    disabled={mode !== 'limit'}
                    onFocus={() => setMode('limit')}
                    onChange={(e) => {
                      setLimit(e.target.value);
                      setMode('limit');
                    }}
                    aria-label="生成数量上限"
                  />
                  <span>篇</span>
                </div>
              </div>
            </label>
          </div>
          {error && <Alert kind="danger" className="batch-alert">{error}</Alert>}
          <div className="choice-hint">任务在后台执行，关闭弹窗不会中断生成；每篇文章通常需要几十秒。</div>
        </div>
      ) : (
        <div className="batch-progress">
          <div className="batch-progress-head">
            <div className="batch-progress-status">
              {running && <Spinner size={16} />}
              <span className="batch-progress-title">任务 #{jobId}</span>
              {job && <StatusBadge kind="job" value={job.status} />}
            </div>
            <span className="batch-progress-pct num">{progress}%</span>
          </div>
          <div className="progress">
            <div className="progress-bar" style={{ width: `${Math.max(done ? 100 : progress, running ? 4 : 0)}%` }} />
          </div>
          <div className="batch-progress-msg">{job?.message || '正在获取任务状态…'}</div>
          {done && <Alert kind="ok">批量生成已完成，文章列表已刷新。</Alert>}
          {failed && <Alert kind="danger" title="任务执行失败">{job?.message || '批量生成任务失败，请稍后重试。'}</Alert>}
          {running && pollError && <Alert kind="warn">暂时无法获取任务状态，正在自动重试…</Alert>}
          {running && <div className="choice-hint">关闭弹窗后任务仍在后台继续，可稍后刷新文章列表查看结果。</div>}
        </div>
      )}
    </Modal>
  );
}
