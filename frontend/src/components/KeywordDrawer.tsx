import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import { api, ApiError } from '../lib/api';
import type { Keyword } from '../lib/types-data';
import { INTENT_LABELS } from '../lib/labels';
import { useToast } from '../lib/toast';
import { Alert } from './Alert';
import { Button } from './Button';
import { Drawer } from './Drawer';
import { Field, Input, Select, SwitchRow } from './Field';

interface KeywordDrawerProps {
  open: boolean;
  editing: Keyword | null;
  onClose: () => void;
  onSaved: () => void;
}

const INTENT_OPTIONS = ['informational', 'commercial', 'transactional', 'brand'];

export function KeywordDrawer({ open, editing, onClose, onSaved }: KeywordDrawerProps) {
  const toast = useToast();
  const [keyword, setKeyword] = useState('');
  const [intent, setIntent] = useState('informational');
  const [priority, setPriority] = useState(50);
  const [targetUrl, setTargetUrl] = useState('');
  const [locale, setLocale] = useState('zh-CN');
  const [status, setStatus] = useState('active');
  const [formError, setFormError] = useState('');
  const [keywordError, setKeywordError] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    setFormError('');
    setKeywordError('');
    setSaving(false);
    if (editing) {
      setKeyword(editing.keyword || '');
      setIntent(editing.intent || 'informational');
      setPriority(Number.isFinite(Number(editing.priority)) ? Number(editing.priority) : 50);
      setTargetUrl(editing.target_url || '');
      setLocale(editing.locale || 'zh-CN');
      setStatus(editing.status || 'active');
    } else {
      setKeyword('');
      setIntent('informational');
      setPriority(50);
      setTargetUrl('');
      setLocale('zh-CN');
      setStatus('active');
    }
  }, [open, editing]);

  const handleSubmit = async (e?: FormEvent) => {
    e?.preventDefault();
    const kw = keyword.trim();
    if (!kw) {
      setKeywordError('请输入关键词');
      return;
    }
    if (!Number.isFinite(priority) || priority < 0 || priority > 100) {
      setFormError('优先级需在 0 到 100 之间');
      return;
    }
    setSaving(true);
    setFormError('');
    setKeywordError('');
    const payload = {
      keyword: kw,
      intent,
      target_url: targetUrl.trim(),
      priority: Math.round(priority),
      locale: locale.trim() || 'zh-CN',
      status,
    };
    try {
      if (editing) {
        await api.keywords.update(editing.id, payload);
        toast.success('关键词已更新');
      } else {
        await api.keywords.create(payload);
        toast.success('关键词已添加');
      }
      onSaved();
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setKeywordError('该关键词已存在，请更换或直接编辑已有词条');
      } else {
        setFormError(err instanceof Error ? err.message : '保存失败，请重试');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={editing ? '编辑关键词' : '新增关键词'}
      description={editing ? '调整关键词的意图、优先级与目标地址。' : '添加一个希望被 AI 搜索与搜索引擎收录的主题词。'}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="keyword-form" loading={saving}>
            {editing ? '保存修改' : '添加关键词'}
          </Button>
        </>
      }
    >
      <form id="keyword-form" className="stack-form" onSubmit={handleSubmit} noValidate>
        {formError && <Alert kind="danger">{formError}</Alert>}
        <Field label="关键词" htmlFor="kw-keyword" required error={keywordError}>
          <Input
            id="kw-keyword"
            value={keyword}
            onChange={(e) => {
              setKeyword(e.target.value);
              if (keywordError) setKeywordError('');
            }}
            placeholder="例如：GEO 优化指南"
            invalid={!!keywordError}
            autoFocus
          />
        </Field>
        <div className="field-row">
          <Field label="搜索意图" htmlFor="kw-intent">
            <Select id="kw-intent" value={intent} onChange={(e) => setIntent(e.target.value)}>
              {INTENT_OPTIONS.map((value) => (
                <option key={value} value={value}>
                  {INTENT_LABELS[value]}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="语言地区" htmlFor="kw-locale">
            <Input id="kw-locale" value={locale} onChange={(e) => setLocale(e.target.value)} placeholder="zh-CN" />
          </Field>
        </div>
        <Field label="优先级" htmlFor="kw-priority" hint="0–100，数值越高在批量生成与选题中越靠前。">
          <div className="range-row">
            <input
              className="range"
              type="range"
              min={0}
              max={100}
              step={1}
              value={Number.isFinite(priority) ? Math.min(100, Math.max(0, priority)) : 0}
              onChange={(e) => setPriority(Number(e.target.value))}
              aria-label="优先级滑块"
            />
            <input
              id="kw-priority"
              className="input"
              type="number"
              min={0}
              max={100}
              value={Number.isFinite(priority) ? priority : 0}
              onChange={(e) => setPriority(Number(e.target.value))}
            />
          </div>
        </Field>
        <Field label="目标 URL" htmlFor="kw-target" hint="可选。该关键词文章默认引导访问的落地页。">
          <Input
            id="kw-target"
            value={targetUrl}
            onChange={(e) => setTargetUrl(e.target.value)}
            placeholder="https://example.com/landing"
          />
        </Field>
        <div className="drawer-switch">
          <SwitchRow
            title="启用关键词"
            desc="暂停后将不会参与批量生成，已生成的文章不受影响。"
            checked={status === 'active'}
            onChange={(checked) => setStatus(checked ? 'active' : 'paused')}
          />
        </div>
      </form>
    </Drawer>
  );
}
