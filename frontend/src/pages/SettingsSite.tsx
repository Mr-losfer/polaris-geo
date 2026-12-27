import { useCallback, useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { Alert } from '../components/Alert';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Confirm } from '../components/Confirm';
import { CopyButton } from '../components/CopyButton';
import { Empty } from '../components/Empty';
import { Field, Input, Select, SwitchRow } from '../components/Field';
import { Icon } from '../components/Icon';
import { PageHeader } from '../components/PageHeader';
import { Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import { formatBytes, formatDateTime } from '../lib/format';
import type { SiteSettings, VerifyFile } from '../lib/types';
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

const COMMON_VERIFY_FILES = [
  'BingSiteAuth.xml',
  'google<code>.html',
  'baidu_verify_*.html',
  'sogou_verify_*.html',
  'so_verify_*.txt',
  '360_verify_*.html',
];

function normalizeSiteSettings(data: SiteSettings): SiteSettings {
  return {
    ...data,
    bing_site_auth: data.bing_site_auth ?? '',
    verify_meta: data.verify_meta ?? '',
    verify_metas: data.verify_metas ?? [],
  };
}

export function SettingsSite() {
  const toast = useToast();
  const [settings, setSettings] = useState<SiteSettings | null>(null);
  const [form, setForm] = useState<SiteSettings | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [verifyFiles, setVerifyFiles] = useState<VerifyFile[]>([]);
  const [filesLoading, setFilesLoading] = useState(true);
  const [filesError, setFilesError] = useState<string | null>(null);
  const [pendingFiles, setPendingFiles] = useState<File[]>([]);
  const [uploading, setUploading] = useState(false);
  const [uploadStatus, setUploadStatus] = useState('');
  const [manualName, setManualName] = useState('');
  const [manualContent, setManualContent] = useState('');
  const [manualAdding, setManualAdding] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<VerifyFile | null>(null);
  const [deletingName, setDeletingName] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  useDocumentTitle('站点与品牌');

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const data = normalizeSiteSettings(await api.settings.getSite());
      setSettings(data);
      setForm(data);
      setFormError('');
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : '站点设置加载失败');
    } finally {
      setLoading(false);
    }
  }, []);

  const loadVerifyFiles = useCallback(async (opts?: { silent?: boolean }) => {
    if (!opts?.silent) setFilesLoading(true);
    setFilesError(null);
    try {
      const res = await api.siteVerifyFiles.list();
      setVerifyFiles(res.items ?? []);
    } catch (err) {
      setFilesError(err instanceof Error ? err.message : '验证文件列表加载失败');
    } finally {
      if (!opts?.silent) setFilesLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    void loadVerifyFiles();
  }, [load, loadVerifyFiles]);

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
        verify_meta: form.verify_meta ?? '',
      };
      delete payload.verify_metas;
      await api.settings.putSite(payload);
      toast.success('站点设置已保存');
      try {
        const fresh = normalizeSiteSettings(await api.settings.getSite());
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

  const handleUpload = async () => {
    if (!pendingFiles.length || uploading) return;
    const files = pendingFiles;
    setUploading(true);
    let ok = 0;
    const failed: string[] = [];
    for (let i = 0; i < files.length; i += 1) {
      const file = files[i];
      setUploadStatus(`正在上传 ${i + 1}/${files.length}：${file.name}`);
      try {
        const content = await file.text();
        if (!content.trim()) {
          failed.push(`${file.name}（内容为空）`);
          continue;
        }
        await api.siteVerifyFiles.create({ name: file.name, content });
        ok += 1;
      } catch (err) {
        failed.push(`${file.name}：${err instanceof Error ? err.message : '上传失败'}`);
      }
    }
    setUploading(false);
    setUploadStatus('');
    setPendingFiles([]);
    if (fileInputRef.current) fileInputRef.current.value = '';
    if (ok > 0) {
      await loadVerifyFiles({ silent: true });
      if (failed.length === 0) {
        toast.success(`已上传 ${ok} 个验证文件`);
      } else {
        toast.error(`成功 ${ok} 个，失败 ${failed.length} 个：${failed.slice(0, 2).join('；')}`);
      }
    } else {
      toast.error(failed.length ? failed.slice(0, 2).join('；') : '验证文件上传失败');
    }
  };

  const handleManualAdd = async () => {
    if (manualAdding) return;
    const name = manualName.trim();
    if (!name) {
      toast.error('请输入验证文件名');
      return;
    }
    if (!manualContent.trim()) {
      toast.error('请输入验证文件内容');
      return;
    }
    setManualAdding(true);
    try {
      await api.siteVerifyFiles.create({ name, content: manualContent });
      toast.success(`已添加 ${name}`);
      setManualName('');
      setManualContent('');
      await loadVerifyFiles({ silent: true });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '添加验证文件失败');
    } finally {
      setManualAdding(false);
    }
  };

  const handleDelete = async () => {
    if (!pendingDelete || deletingName) return;
    const target = pendingDelete;
    setDeletingName(target.name);
    try {
      await api.siteVerifyFiles.remove(target.name);
      toast.success(`已删除 ${target.name}`);
      setPendingDelete(null);
      await loadVerifyFiles({ silent: true });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '删除验证文件失败');
    } finally {
      setDeletingName(null);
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
  const verifyMetas = form.verify_metas ?? [];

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

        <Card title="搜索引擎验证" subtitle="配置站长验证标签并托管验证文件，用于 Google、Bing、百度等搜索资源平台验证">
          <div className="verify-stack">
            <section className="verify-section">
              <div className="verify-section-head">
                <h3 className="verify-section-title">HTML 标签验证</h3>
                <span className="verify-section-hint">保存后自动注入首页与文章页</span>
              </div>
              <Field
                label="验证 meta 标签"
                htmlFor="site-verify-meta"
                hint={
                  <>
                    一行一个完整标签，保存后自动注入首页与文章页 <code className="code-inline">&lt;head&gt;</code>，支持百度、Bing、Google、360、搜狗、神马、头条、Yandex 等平台；含{' '}
                    <code className="code-inline">http-equiv</code>、<code className="code-inline">charset</code>、
                    <code className="code-inline">property</code> 的行会被忽略。
                  </>
                }
              >
                <textarea
                  id="site-verify-meta"
                  className="textarea textarea--mono verify-meta-input"
                  rows={5}
                  value={form.verify_meta ?? ''}
                  onChange={(e) => update('verify_meta', e.target.value)}
                  placeholder={'<meta name="google-site-verification" content="xxxx">\n<meta name="msvalidate.01" content="xxxx">\n<meta name="baidu-site-verification" content="xxxx">'}
                  spellCheck={false}
                  autoCapitalize="off"
                  autoCorrect="off"
                />
              </Field>
              <div className="verify-meta-panel">
                <div className="verify-meta-head">
                  <span className="verify-meta-label">当前已生效标签</span>
                  <span className="verify-meta-count">已识别 {verifyMetas.length} 条</span>
                </div>
                {verifyMetas.length > 0 ? (
                  <ul className="verify-meta-list">
                    {verifyMetas.map((item) => (
                      <li className="verify-meta-item" key={item.name} title={`${item.name} = ${item.content}`}>
                        <code className="verify-meta-name">{item.name}</code>
                        <span className="verify-meta-content">{item.content}</span>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <div className="verify-meta-empty">暂无已生效的验证标签，填写并保存后在此显示。</div>
                )}
              </div>
            </section>

            <section className="verify-section">
              <div className="verify-section-head">
                <h3 className="verify-section-title">验证文件上传</h3>
                <span className="verify-section-hint">自动托管在站点根路径</span>
              </div>
              <Field
                label="选择验证文件"
                htmlFor="site-verify-files"
                hint="支持 .html、.htm、.xml、.txt，单个文件不超过 64 KB；同名文件重复上传将覆盖原文件。"
              >
                <div className="verify-upload-row">
                  <input
                    ref={fileInputRef}
                    id="site-verify-files"
                    type="file"
                    className="verify-file-input"
                    multiple
                    accept=".html,.htm,.xml,.txt"
                    disabled={uploading}
                    onChange={(e) => setPendingFiles(Array.from(e.target.files ?? []))}
                  />
                  <Button
                    variant="secondary"
                    icon={<Icon name="plus" size={16} />}
                    loading={uploading}
                    disabled={!pendingFiles.length}
                    onClick={() => void handleUpload()}
                  >
                    上传
                  </Button>
                </div>
              </Field>
              {pendingFiles.length > 0 && !uploading && (
                <div className="verify-upload-selected">
                  已选择 {pendingFiles.length} 个文件：{pendingFiles.map((f) => f.name).join('、')}
                </div>
              )}
              {uploadStatus && (
                <div className="verify-upload-status" role="status">
                  {uploadStatus}
                </div>
              )}
              <div className="verify-file-names">
                <span className="verify-file-names-label">常见文件名</span>
                {COMMON_VERIFY_FILES.map((name) => (
                  <code className="code-inline" key={name}>
                    {name}
                  </code>
                ))}
              </div>
              <details className="form-details verify-manual">
                <summary>
                  <span>手动添加验证文件（备用）</span>
                  <Icon name="chevron" size={15} className="details-chevron" />
                </summary>
                <div className="form-details-body">
                  <Field
                    label="验证文件名"
                    htmlFor="verify-manual-name"
                    hint="仅允许字母、数字、点、下划线和连字符，扩展名限 .html / .htm / .xml / .txt。"
                  >
                    <Input
                      id="verify-manual-name"
                      value={manualName}
                      onChange={(e) => setManualName(e.target.value)}
                      placeholder="例如：google1234567890.html"
                      spellCheck={false}
                      autoCapitalize="off"
                      autoCorrect="off"
                    />
                  </Field>
                  <Field label="验证文件内容" htmlFor="verify-manual-content">
                    <textarea
                      id="verify-manual-content"
                      className="textarea textarea--mono"
                      rows={4}
                      value={manualContent}
                      onChange={(e) => setManualContent(e.target.value)}
                      placeholder="粘贴验证文件的完整文本内容"
                      spellCheck={false}
                      autoCapitalize="off"
                      autoCorrect="off"
                    />
                  </Field>
                  <div className="verify-manual-actions">
                    <Button
                      variant="secondary"
                      icon={<Icon name="plus" size={16} />}
                      loading={manualAdding}
                      onClick={() => void handleManualAdd()}
                    >
                      添加文件
                    </Button>
                  </div>
                </div>
              </details>
            </section>

            <section className="verify-section">
              <div className="verify-section-head">
                <h3 className="verify-section-title">已上传验证文件</h3>
                <span className="verify-section-hint">
                  {filesError ? '加载失败' : filesLoading ? '加载中…' : `共 ${verifyFiles.length} 个`}
                </span>
              </div>
              {filesError ? (
                <Alert
                  kind="danger"
                  actions={
                    <Button variant="secondary" icon={<Icon name="refresh" size={15} />} onClick={() => void loadVerifyFiles()}>
                      重试
                    </Button>
                  }
                >
                  验证文件列表加载失败：{filesError}
                </Alert>
              ) : filesLoading ? (
                <div className="verify-files-skeleton">
                  {[0, 1].map((i) => (
                    <div className="verify-file-skel" key={i}>
                      <Skeleton width={180} height={14} />
                      <Skeleton width="72%" height={12} />
                      <Skeleton width={120} height={11} />
                    </div>
                  ))}
                </div>
              ) : verifyFiles.length === 0 ? (
                <Empty
                  compact
                  title="暂无验证文件"
                  description="上传 BingSiteAuth.xml、google<code>.html 等验证文件后，会在此列出访问地址与更新时间。"
                />
              ) : (
                <ul className="verify-file-list">
                  {verifyFiles.map((file) => (
                    <li className="verify-file-item" key={file.name}>
                      <div className="verify-file-main">
                        <div className="verify-file-name-row">
                          <code className="mono verify-file-name" title={file.name}>
                            {file.name}
                          </code>
                          <span className="verify-file-size">{formatBytes(file.size)}</span>
                        </div>
                        <div className="verify-file-url-row">
                          <a
                            className="mono verify-file-url"
                            href={file.url}
                            target="_blank"
                            rel="noopener noreferrer"
                            title={file.url}
                          >
                            {file.url}
                          </a>
                          <CopyButton text={file.url} label="复制验证文件地址" toastMessage="验证文件地址已复制" />
                        </div>
                        <div className="verify-file-meta">
                          <span>更新于 {formatDateTime(file.updated_at)}</span>
                          <span>{file.content_type}</span>
                        </div>
                      </div>
                      <Button
                        variant="ghost-danger"
                        icon={<Icon name="trash" size={15} />}
                        disabled={deletingName === file.name}
                        onClick={() => setPendingDelete(file)}
                        aria-label={`删除 ${file.name}`}
                      >
                        删除
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className="verify-section">
              <div className="verify-section-head">
                <h3 className="verify-section-title">BingSiteAuth.xml 手动配置</h3>
                <span className="verify-section-hint">优先于上传的同名文件</span>
              </div>
              <Field
                label="Bing 站长验证 XML（BingSiteAuth.xml）"
                htmlFor="site-bing-auth"
                hint={
                  <>
                    从 Bing Webmaster Tools 获取的验证文件内容原文粘贴于此，保存后自动托管在{' '}
                    <code className="code-inline">/BingSiteAuth.xml</code>；留空则关闭。与上传的{' '}
                    <code className="code-inline">BingSiteAuth.xml</code> 同时存在时，此处优先。
                  </>
                }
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
            </section>
          </div>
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

      <Confirm
        open={!!pendingDelete}
        title="删除验证文件"
        confirmText="确认删除"
        danger
        loading={!!deletingName}
        message={
          pendingDelete
            ? `将删除验证文件 ${pendingDelete.name}，删除后对应访问地址会返回 404，已提交的站长验证可能失效。`
            : ''
        }
        onCancel={() => {
          if (!deletingName) setPendingDelete(null);
        }}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
}
