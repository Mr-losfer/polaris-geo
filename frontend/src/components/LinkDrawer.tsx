import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import { api, ApiError } from '../lib/api';
import type { LinkItem } from '../lib/types-data';
import { fromDateTimeLocal, toDateTimeLocal } from '../lib/format';
import { useToast } from '../lib/toast';
import { Alert } from './Alert';
import { Button } from './Button';
import { Drawer } from './Drawer';
import { Field, Input, Select, SwitchRow } from './Field';
import { Icon } from './Icon';

interface LinkDrawerProps {
  open: boolean;
  editing: LinkItem | null;
  onClose: () => void;
  onSaved: () => void;
}

export function LinkDrawer({ open, editing, onClose, onSaved }: LinkDrawerProps) {
  const toast = useToast();
  const [slug, setSlug] = useState('');
  const [targetUrl, setTargetUrl] = useState('');
  const [title, setTitle] = useState('');
  const [redirectType, setRedirectType] = useState('302');
  const [utmSource, setUtmSource] = useState('');
  const [utmMedium, setUtmMedium] = useState('');
  const [utmCampaign, setUtmCampaign] = useState('');
  const [expiresAt, setExpiresAt] = useState('');
  const [status, setStatus] = useState('active');
  const [formError, setFormError] = useState('');
  const [slugError, setSlugError] = useState('');
  const [urlError, setUrlError] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    setFormError('');
    setSlugError('');
    setUrlError('');
    setSaving(false);
    if (editing) {
      setSlug(editing.slug || '');
      setTargetUrl(editing.target_url || '');
      setTitle(editing.title || '');
      setRedirectType(String(editing.redirect_type || 302));
      setUtmSource(editing.utm_source || '');
      setUtmMedium(editing.utm_medium || '');
      setUtmCampaign(editing.utm_campaign || '');
      setExpiresAt(toDateTimeLocal(editing.expires_at));
      setStatus(editing.status || 'active');
    } else {
      setSlug('');
      setTargetUrl('');
      setTitle('');
      setRedirectType('302');
      setUtmSource('');
      setUtmMedium('');
      setUtmCampaign('');
      setExpiresAt('');
      setStatus('active');
    }
  }, [open, editing]);

  const handleSubmit = async (e?: FormEvent) => {
    e?.preventDefault();
    setFormError('');
    setSlugError('');
    setUrlError('');
    const target = targetUrl.trim();
    if (!target) {
      setUrlError('请输入目标地址');
      return;
    }
    if (!/^https?:\/\//i.test(target)) {
      setUrlError('请输入以 http:// 或 https:// 开头的完整地址');
      return;
    }
    const slugValue = slug.trim();
    if (editing && !slugValue) {
      setSlugError('短链路径不能为空');
      return;
    }
    if (slugValue && !/^[A-Za-z0-9_-]+$/.test(slugValue)) {
      setSlugError('仅支持字母、数字、短横线与下划线');
      return;
    }
    const expires = expiresAt ? fromDateTimeLocal(expiresAt) : null;
    if (expiresAt && !expires) {
      setFormError('过期时间格式不正确，请重新选择');
      return;
    }
    setSaving(true);
    try {
      const payload = {
        slug: slugValue,
        target_url: target,
        title: title.trim(),
        redirect_type: Number(redirectType),
        utm_source: utmSource.trim(),
        utm_medium: utmMedium.trim(),
        utm_campaign: utmCampaign.trim(),
        expires_at: expires,
        status,
      };
      if (editing) {
        await api.links.update(editing.id, payload);
        toast.success('链接已更新');
      } else {
        await api.links.create(payload);
        toast.success('链接已创建');
      }
      onSaved();
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setSlugError('该短链路径已被占用，请更换一个 slug');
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
      title={editing ? '编辑跳转链接' : '新增跳转链接'}
      description={editing ? '修改短链路径、目标地址或跳转策略。' : '创建一个可追踪的 /go 短链，用于文章内链或外部投放。'}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="link-form" loading={saving}>
            {editing ? '保存修改' : '创建链接'}
          </Button>
        </>
      }
    >
      <form id="link-form" className="stack-form" onSubmit={handleSubmit} noValidate>
        {formError && <Alert kind="danger">{formError}</Alert>}
        <Field
          label="短链路径"
          htmlFor="link-slug"
          error={slugError}
          hint={editing ? '修改后旧路径将立即失效。' : '留空时自动生成 6 位字母数字短链。'}
        >
          <div className="input-prefix">
            <span className="input-prefix-text mono">/go/</span>
            <Input
              id="link-slug"
              className="input--mono"
              value={slug}
              onChange={(e) => {
                setSlug(e.target.value.replace(/\s/g, ''));
                if (slugError) setSlugError('');
              }}
              placeholder={editing ? 'short-link' : '留空自动生成'}
              invalid={!!slugError}
              autoComplete="off"
            />
          </div>
        </Field>
        <Field label="目标地址" htmlFor="link-target" required error={urlError}>
          <Input
            id="link-target"
            value={targetUrl}
            onChange={(e) => {
              setTargetUrl(e.target.value);
              if (urlError) setUrlError('');
            }}
            placeholder="https://example.com/landing"
            invalid={!!urlError}
          />
        </Field>
        <Field label="标题（可选）" htmlFor="link-title" hint="仅用于后台识别与统计，不展示给访客。">
          <Input id="link-title" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="例如：发布会落地页" />
        </Field>
        <Field
          label="跳转类型"
          htmlFor="link-redirect"
          hint={
            redirectType === '301'
              ? '301 永久重定向，有利于 SEO 权重传递，浏览器会长期缓存。'
              : '302 临时跳转，适合广告投放与活动链接，便于随时调整目标。'
          }
        >
          <Select id="link-redirect" value={redirectType} onChange={(e) => setRedirectType(e.target.value)}>
            <option value="302">302 临时跳转</option>
            <option value="301">301 永久重定向</option>
          </Select>
        </Field>

        <details className="form-details">
          <summary>
            <span>高级设置（UTM 参数与过期时间）</span>
            <Icon name="chevron" size={15} className="details-chevron" />
          </summary>
          <div className="form-details-body">
            <Field label="utm_source" htmlFor="link-utm-source">
              <Input id="link-utm-source" value={utmSource} onChange={(e) => setUtmSource(e.target.value)} placeholder="例如：wechat" />
            </Field>
            <Field label="utm_medium" htmlFor="link-utm-medium">
              <Input id="link-utm-medium" value={utmMedium} onChange={(e) => setUtmMedium(e.target.value)} placeholder="例如：article" />
            </Field>
            <Field label="utm_campaign" htmlFor="link-utm-campaign">
              <Input id="link-utm-campaign" value={utmCampaign} onChange={(e) => setUtmCampaign(e.target.value)} placeholder="例如：launch-2026" />
            </Field>
            <Field label="过期时间（可选）" htmlFor="link-expires" hint="留空表示永不过期；过期后跳转将返回 404 页面。">
              <Input id="link-expires" type="datetime-local" value={expiresAt} onChange={(e) => setExpiresAt(e.target.value)} />
            </Field>
          </div>
        </details>

        <div className="drawer-switch">
          <SwitchRow
            title="启用链接"
            desc="停用后访问短链将不再跳转，但历史点击数据会保留。"
            checked={status === 'active'}
            onChange={(checked) => setStatus(checked ? 'active' : 'disabled')}
          />
        </div>
      </form>
    </Drawer>
  );
}
