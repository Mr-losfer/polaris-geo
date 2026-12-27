import { useCallback, useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import { Alert } from '../components/Alert';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Empty } from '../components/Empty';
import { Field, Input, Select, SwitchRow } from '../components/Field';
import { Icon } from '../components/Icon';
import { PageHeader } from '../components/PageHeader';
import { Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import type { SiteSettings } from '../lib/types';
import { useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

const LANGUAGE_OPTIONS: { value: string; label: string }[] = [
  { value: 'zh-CN', label: '简体中文（zh-CN）' },
  { value: 'zh-TW', label: '繁体中文（zh-TW）' },
  { value: 'en-US', label: 'English（en-US）' },
  { value: 'ja-JP', label: '日本語（ja-JP）' },
  { value: 'ko-KR', label: '한국어（ko-KR）' },
];

const TIMEZONE_OPTIONS: { value: string; label: string }[] = [
  { value: 'Asia/Shanghai', label: '北京时间（UTC+8）' },
  { value: 'Asia/Hong_Kong', label: '香港（UTC+8）' },
  { value: 'Asia/Taipei', label: '台北（UTC+8）' },
  { value: 'Asia/Singapore', label: '新加坡（UTC+8）' },
  { value: 'Asia/Tokyo', label: '东京（UTC+9）' },
  { value: 'Asia/Seoul', label: '首尔（UTC+9）' },
  { value: 'Asia/Kolkata', label: '印度（UTC+5:30）' },
  { value: 'UTC', label: '协调世界时（UTC）' },
  { value: 'Europe/London', label: '伦敦（UTC+0）' },
  { value: 'Europe/Berlin', label: '柏林（UTC+1）' },
  { value: 'America/New_York', label: '纽约（UTC-5）' },
  { value: 'America/Chicago', label: '芝加哥（UTC-6）' },
  { value: 'America/Los_Angeles', label: '洛杉矶（UTC-8）' },
  { value: 'Australia/Sydney', label: '悉尼（UTC+11）' },
];

export function SettingsSite() {
  const toast = useToast();
  const [settings, setSettings] = useState<SiteSettings | null>(null);
  const [form, setForm] = useState<SiteSettings | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  useDocumentTitle('站点与品牌');

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const data = await api.settings.getSite();
      setSettings(data);
      setForm(data);
      setFormError('');
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : '站点设置加载失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const update = <K extends keyof SiteSettings>(key: K, value: SiteSettings[K]) => {
    setForm((prev) => (prev ? { ...prev, [key]: value } : prev));
    if (formError) setFormError('');
  };

  const dirty = !!form && !!settings && JSON.stringify(form) !== JSON.stringify(settings);

  const handleSave = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!form) return;
    const siteName = form.site_name.trim();
    const siteUrl = form.site_url.trim();
    if (!siteName) {
      setFormError('站点名称不能为空');
      return;
    }
    if (siteUrl && !/^https?:\/\//i.test(siteUrl)) {
      setFormError('站点 URL 需以 http:// 或 https:// 开头');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      const payload: SiteSettings = {
        ...form,
        site_name: siteName,
        site_url: siteUrl.replace(/\/+$/, ''),
        site_description: form.site_description.trim(),
        brand_name: form.brand_name.trim(),
        brand_aliases: form.brand_aliases.trim(),
        default_cta: form.default_cta.trim(),
        default_language: form.default_language.trim() || 'zh-CN',
        default_author: form.default_author.trim(),
        default_tone: form.default_tone.trim(),
        timezone: form.timezone || 'Asia/Shanghai',
        bing_site_auth: form.bing_site_auth ?? '',
      };
      await api.settings.putSite(payload);
      toast.success('站点设置已保存');
      try {
        const fresh = await api.settings.getSite();
        setSettings(fresh);
        setForm(fresh);
      } catch {
        setSettings(payload);
        setForm(payload);
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : '保存失败，请重试';
      setFormError(message);
      toast.error(message);
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div>
        <PageHeader title="站点与品牌" description="配置站点基础信息与品牌口径，用于公开页、结构化数据与 AI 生成。" />
        <div className="settings-single">
          <div className="card settings-skel">
            <Skeleton width={120} height={14} />
            {[0, 1, 2].map((i) => (
              <div className="settings-skel-field" key={i}>
                <Skeleton width={90} height={12} />
                <Skeleton height={36} radius={8} />
              </div>
            ))}
          </div>
        </div>
      </div>
    );
  }

  if (loadError && !form) {
    return (
      <div>
        <PageHeader title="站点与品牌" description="配置站点基础信息与品牌口径，用于公开页、结构化数据与 AI 生成。" />
        <div className="card">
          <Empty
            title="站点设置加载失败"
            description={loadError}
            action={
              <Button variant="primary" icon={<Icon name="refresh" size={16} />} onClick={() => void load()}>
                重新加载
              </Button>
            }
          />
        </div>
      </div>
    );
  }

  if (!form) return null;

  const languageOptions = LANGUAGE_OPTIONS.some((o) => o.value === form.default_language)
    ? LANGUAGE_OPTIONS
    : [...LANGUAGE_OPTIONS, { value: form.default_language, label: form.default_language }];
  const timezoneOptions = TIMEZONE_OPTIONS.some((o) => o.value === form.timezone)
    ? TIMEZONE_OPTIONS
    : [...TIMEZONE_OPTIONS, { value: form.timezone, label: form.timezone }];

  return (
    <div>
      <PageHeader
        title="站点与品牌"
        description="配置站点基础信息与品牌口径，用于公开页、结构化数据与 AI 生成。"
        actions={
          <Button variant="primary" icon={<Icon name="check" size={16} />} loading={saving} onClick={() => void handleSave()}>
            保存配置
          </Button>
        }
      />
      <form className="settings-single" onSubmit={handleSave} noValidate>
        {formError && <Alert kind="danger">{formError}</Alert>}

        <Card title="站点信息" subtitle="用于公开页 meta、canonical、sitemap 与 llms.txt">
          <div className="stack-form">
            <div className="field-row">
              <Field label="站点名称" htmlFor="site-name" required>
                <Input
                  id="site-name"
                  value={form.site_name}
                  onChange={(e) => update('site_name', e.target.value)}
                  placeholder="例如：Polaris GEO"
                />
              </Field>
              <Field
                label="站点 URL"
                htmlFor="site-url"
                hint="用于生成 canonical、sitemap 与公开文章链接，例如 https://geo.example.com，不要以 / 结尾。"
              >
                <Input
                  id="site-url"
                  value={form.site_url}
                  onChange={(e) => update('site_url', e.target.value)}
                  placeholder="https://geo.example.com"
                />
              </Field>
            </div>
            <Field label="站点描述" htmlFor="site-desc" hint="用于首页 meta description、社交分享与 llms.txt 的站点介绍。">
              <textarea
                id="site-desc"
                className="textarea"
                rows={3}
                value={form.site_description}
                onChange={(e) => update('site_description', e.target.value)}
                placeholder="用一两句话说明品牌与站点提供什么价值。"
              />
            </Field>
            <div className="field-row">
              <Field label="默认语言" htmlFor="site-lang">
                <Select id="site-lang" value={form.default_language} onChange={(e) => update('default_language', e.target.value)}>
                  {languageOptions.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="时区" htmlFor="site-tz" hint="影响后台时间展示与统计的按日聚合。">
                <Select id="site-tz" value={form.timezone} onChange={(e) => update('timezone', e.target.value)}>
                  {timezoneOptions.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
          </div>
        </Card>

        <Card title="品牌与内容默认值" subtitle="生成文章与公开页 CTA 时使用的默认口径">
          <div className="stack-form">
            <div className="field-row">
              <Field label="品牌名称" htmlFor="site-brand">
                <Input
                  id="site-brand"
                  value={form.brand_name}
                  onChange={(e) => update('brand_name', e.target.value)}
                  placeholder="例如：Polaris GEO"
                />
              </Field>
              <Field label="品牌别名" htmlFor="site-aliases" hint="多个别名用逗号分隔，例如：北极星, Polaris GEO。">
                <Input
                  id="site-aliases"
                  value={form.brand_aliases}
                  onChange={(e) => update('brand_aliases', e.target.value)}
                  placeholder="北极星, Polaris"
                />
              </Field>
            </div>
            <div className="field-row">
              <Field label="默认 CTA" htmlFor="site-cta" hint="显示在公开文章页底部的行动按钮文案。">
                <Input
                  id="site-cta"
                  value={form.default_cta}
                  onChange={(e) => update('default_cta', e.target.value)}
                  placeholder="例如：预约产品演示"
                />
              </Field>
              <Field label="默认作者" htmlFor="site-author">
                <Input
                  id="site-author"
                  value={form.default_author}
                  onChange={(e) => update('default_author', e.target.value)}
                  placeholder="例如：Polaris 增长团队"
                />
              </Field>
            </div>
            <Field label="默认语气" htmlFor="site-tone" hint="生成文章时的默认语气，可在单次生成时覆盖。">
              <Input
                id="site-tone"
                value={form.default_tone}
                onChange={(e) => update('default_tone', e.target.value)}
                placeholder="专业、克制、可验证"
              />
            </Field>
          </div>
        </Card>

        <Card title="搜索引擎验证" subtitle="用于托管 Bing Webmaster Tools 的站长验证文件">
          <Field
            label="Bing 站长验证 XML（BingSiteAuth.xml）"
            htmlFor="site-bing-auth"
            hint="从 Bing Webmaster Tools 获取的验证文件内容原文粘贴于此，保存后自动托管在 /BingSiteAuth.xml；留空则关闭。"
          >
            <textarea
              id="site-bing-auth"
              className="textarea textarea--mono"
              rows={6}
              value={form.bing_site_auth ?? ''}
              onChange={(e) => update('bing_site_auth', e.target.value)}
              placeholder="粘贴 BingSiteAuth.xml 的完整内容"
              spellCheck={false}
              autoCapitalize="off"
              autoCorrect="off"
            />
          </Field>
        </Card>

        <Card title="访问追踪" subtitle="控制公开文章页的访问统计">
          <SwitchRow
            title="启用访问追踪"
            desc="启用后，公开文章页会嵌入 /t.js 追踪脚本，记录浏览量、来源分类与 AI 引擎访问；关闭后将不再收集新的访问数据。"
            checked={form.tracking_enabled}
            onChange={(checked) => update('tracking_enabled', checked)}
          />
        </Card>

        <div className="form-footer form-footer--card">
          <span className="form-footer-note">{dirty ? '有未保存的修改' : '所有更改已保存'}</span>
          <div className="form-footer-actions">
            <Button
              variant="secondary"
              disabled={!dirty || saving}
              onClick={() => {
                if (settings) setForm(settings);
                setFormError('');
              }}
            >
              撤销修改
            </Button>
            <Button variant="primary" type="submit" icon={<Icon name="check" size={16} />} loading={saving}>
              保存配置
            </Button>
          </div>
        </div>
      </form>
    </div>
  );
}
