import { useEffect, useState } from 'react';
import { api } from '../lib/api';
import { formatNumber } from '../lib/format';
import { useToast } from '../lib/toast';
import { Alert } from './Alert';
import { Button } from './Button';
import { Modal } from './Modal';

interface BulkImportModalProps {
  open: boolean;
  onClose: () => void;
  onDone: () => void;
}

export function BulkImportModal({ open, onClose, onDone }: BulkImportModalProps) {
  const toast = useToast();
  const [text, setText] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<{ created: number; skipped: number } | null>(null);

  useEffect(() => {
    if (!open) return;
    setText('');
    setSubmitting(false);
    setError('');
    setResult(null);
  }, [open]);

  const handleSubmit = async () => {
    if (!text.trim()) {
      setError('请输入至少一个关键词');
      return;
    }
    setSubmitting(true);
    setError('');
    try {
      const res = await api.keywords.bulk(text);
      setResult(res);
      toast.success(`导入完成：新增 ${res.created} 个，跳过 ${res.skipped} 个`);
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : '批量导入失败，请重试');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="批量导入关键词"
      description="一次添加多个关键词，适合从选题表或关键词工具中批量导入。"
      size="lg"
      footer={
        result ? (
          <Button variant="primary" onClick={onClose}>
            完成
          </Button>
        ) : (
          <>
            <Button variant="secondary" onClick={onClose} disabled={submitting}>
              取消
            </Button>
            <Button variant="primary" loading={submitting} onClick={() => void handleSubmit()}>
              导入关键词
            </Button>
          </>
        )
      }
    >
      {result ? (
        <div className="bulk-result">
          <div className="bulk-result-grid">
            <div className="bulk-stat">
              <span className="bulk-stat-label">新增</span>
              <strong className="bulk-stat-value num">{formatNumber(result.created)}</strong>
            </div>
            <div className="bulk-stat">
              <span className="bulk-stat-label">跳过</span>
              <strong className="bulk-stat-value num">{formatNumber(result.skipped)}</strong>
            </div>
          </div>
          <Alert kind="ok">导入已完成，重复或无效的关键词会自动跳过，可在列表中继续编辑。</Alert>
        </div>
      ) : (
        <div className="stack-form">
          {error && <Alert kind="danger">{error}</Alert>}
          <div className="field">
            <label className="field-label" htmlFor="bulk-keywords">
              关键词列表
            </label>
            <textarea
              id="bulk-keywords"
              className="textarea bulk-textarea"
              rows={9}
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                if (error) setError('');
              }}
              placeholder={'每行一个关键词，或使用逗号分隔，例如：\nGEO 优化指南\nAI 搜索排名\n品牌可见度监测, AI 引用追踪'}
            />
            <div className="field-hint">支持换行或逗号分隔；已存在的关键词会被自动跳过，不会报错。</div>
          </div>
        </div>
      )}
    </Modal>
  );
}
