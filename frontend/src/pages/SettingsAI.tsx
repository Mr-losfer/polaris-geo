import { useCallback, useEffect, useState } from 'react';
import { Alert } from '../components/Alert';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Empty } from '../components/Empty';
import { Field, Input, Select, SwitchRow } from '../components/Field';
import { Icon } from '../components/Icon';
import { PageHeader } from '../components/PageHeader';
import { Skeleton } from '../components/Spinner';
import { api } from '../lib/api';
import type { AIConfig, AITestResult } from '../lib/types';
import { formatNumber } from '../lib/format';
import { useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

interface AIForm {
  enabled: boolean;
  base_url: string;
  model: string;
  temperature: string;
  max_tokens: string;
  system_prompt: string;
}

const EMPTY_FORM: AIForm = {
  enabled: true,
  base_url: '',
  model: '',
  temperature: '0.7',
  max_tokens: '16384',
  system_prompt: '',
};

const PROMPT_PLACEHOLDERS = ['{{keyword}}', '{{title}}', '{{brand}}', '{{site_name}}', '{{angle}}', '{{tone}}', '{{length}}', '{{cta}}'];

const SERVICE_EXAMPLES: { name: string; url: string }[] = [
  { name: 'OpenAI', url: 'https://api.openai.com/v1' },
  { name: 'DeepSeek', url: 'https://api.deepseek.com/v1' },
  { name: 'Kimi', url: 'https://api.moonshot.cn/v1' },
  { name: 'OpenRouter', url: 'https://openrouter.ai/api/v1' },
  { name: 'Ollama 本地', url: 'http://localhost:11434/v1' },
];

export function SettingsAI() {
  const toast = useToast();
  const [config, setConfig] = useState<AIConfig | null>(null);
  const [form, setForm] = useState<AIForm>(EMPTY_FORM);
  const [apiKey, setApiKey] = useState('');
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [pullingModels, setPullingModels] = useState(false);
  const [models, setModels] = useState<string[]>([]);
  const [modelsError, setModelsError] = useState('');
  const [selectedModel, setSelectedModel] = useState('');
  const [testResult, setTestResult] = useState<AITestResult | null>(null);
  const [testError, setTestError] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  useDocumentTitle('AI 配置');

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      const cfg = await api.settings.getAI();
      setConfig(cfg);
      setForm({
        enabled: !!cfg.enabled,
        base_url: cfg.base_url || '',
        model: cfg.model || '',
        temperature: String(cfg.temperature ?? 0.7),
        max_tokens: String(cfg.max_tokens ?? 16384),
        system_prompt: cfg.system_prompt || '',
      });
      setApiKey('');
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : 'AI 配置加载失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const update = <K extends keyof AIForm>(key: K, value: AIForm[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
    if (errors[key]) setErrors((prev) => ({ ...prev, [key]: '' }));
  };

  const handleSave = async () => {
    const nextErrors: Record<string, string> = {};
    const baseUrl = form.base_url.trim();
    const model = form.model.trim();
    const temperature = Number(form.temperature);
    const maxTokens = Number(form.max_tokens);
    if (form.enabled && !baseUrl) nextErrors.base_url = '请填写 API Base URL';
    if (form.enabled && !model) nextErrors.model = '请填写模型名称';
    if (!Number.isFinite(temperature) || temperature < 0 || temperature > 2) {
      nextErrors.temperature = 'Temperature 需在 0 到 2 之间';
    }
    if (!Number.isFinite(maxTokens) || maxTokens < 1 || !Number.isInteger(maxTokens)) {
      nextErrors.max_tokens = 'Max Tokens 需为正整数';
    }
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) {
      toast.error('请先修正表单中标出的问题');
      return;
    }
    setSaving(true);
    try {
      await api.settings.putAI({
        base_url: baseUrl,
        api_key: apiKey,
        model,
        temperature,
        max_tokens: maxTokens,
        system_prompt: form.system_prompt,
        enabled: form.enabled,
      });
      toast.success('AI 配置已保存');
      try {
        const fresh = await api.settings.getAI();
        setConfig(fresh);
        setApiKey('');
        setForm({
          enabled: !!fresh.enabled,
          base_url: fresh.base_url || '',
          model: fresh.model || '',
          temperature: String(fresh.temperature ?? 0.7),
          max_tokens: String(fresh.max_tokens ?? 16384),
          system_prompt: fresh.system_prompt || '',
        });
        setSelectedModel('');
      } catch {
        /* 忽略回读失败 */
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '保存失败，请重试');
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async () => {
    setTesting(true);
    setTestResult(null);
    setTestError('');
    try {
      const res = await api.ai.test({
        base_url: form.base_url.trim() || undefined,
        api_key: apiKey || undefined,
        model: form.model.trim() || undefined,
      });
      setTestResult(res);
      if (res.ok) toast.success('连接成功');
      else toast.error(res.message || '连接失败');
    } catch (err) {
      const message = err instanceof Error ? err.message : '连接测试失败';
      setTestError(message);
      toast.error(message);
    } finally {
      setTesting(false);
    }
  };

  const handlePullModels = async () => {
    setPullingModels(true);
    setModelsError('');
    try {
      const res = await api.ai.models();
      const list = Array.isArray(res.models) ? res.models : [];
      setModels(list);
      setSelectedModel('');
      if (list.length === 0) {
        setModelsError('上游未返回可用模型，请手动填写模型名称。');
      } else {
        toast.success(`已获取 ${list.length} 个可用模型`);
      }
    } catch (err) {
      setModels([]);
      const message = err instanceof Error ? err.message : '拉取模型列表失败';
      setModelsError(`${message}。请检查 Base URL 与 API Key，或手动填写模型名称。`);
    } finally {
      setPullingModels(false);
    }
  };

  const resetPrompt = () => {
    update('system_prompt', '');
    toast.info('已清空系统提示词，保存后将使用内置 GEO 模板');
  };


  if (loading) {
    return (
      <div>
        <PageHeader title="AI 配置" description="连接 OpenAI 兼容协议的模型服务，驱动 GEO 文章的生成与结构化输出。" />
        <div className="settings-layout">
          <div className="card settings-skel">
            <Skeleton width={120} height={14} />
            {[0, 1, 2, 3].map((i) => (
              <div className="settings-skel-field" key={i}>
                <Skeleton width={90} height={12} />
                <Skeleton height={36} radius={8} />
              </div>
            ))}
          </div>
          <div className="card settings-skel">
            <Skeleton width={100} height={14} />
            <Skeleton height={140} radius={8} />
          </div>
        </div>
      </div>
    );
  }

  if (loadError && !config) {
    return (
      <div>
        <PageHeader title="AI 配置" description="连接 OpenAI 兼容协议的模型服务，驱动 GEO 文章的生成与结构化输出。" />
        <div className="card">
          <Empty
            title="AI 配置加载失败"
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

  return (
    <div>
      <PageHeader
        title="AI 配置"
        description="连接 OpenAI 兼容协议的模型服务，驱动 GEO 文章的生成与结构化输出。"
        actions={
          <Button variant="primary" icon={<Icon name="check" size={16} />} loading={saving} onClick={() => void handleSave()}>
            保存配置
          </Button>
        }
      />
      <div className="settings-layout">
        <div className="settings-main">
          <Card title="模型接入" subtitle="支持任意 OpenAI 兼容协议的模型服务">
            <div className="stack-form">
              <div className="form-switch-block">
                <SwitchRow
                  title="启用 AI 生成"
                  desc="关闭后文章生成与测试连接将不可用，已发布内容不受影响。"
                  checked={form.enabled}
                  onChange={(checked) => update('enabled', checked)}
                />
              </div>
              <Field label="API Base URL" htmlFor="ai-base-url" required error={errors.base_url} hint="填写到 /v1 即可，平台会自动规整地址；例如 https://api.openai.com/v1。">
                <Input
                  id="ai-base-url"
                  value={form.base_url}
                  onChange={(e) => update('base_url', e.target.value)}
                  placeholder="https://api.openai.com/v1"
                  invalid={!!errors.base_url}
                  autoComplete="off"
                />
              </Field>
              <Field
                label="API Key"
                htmlFor="ai-api-key"
                hint="出于安全考虑不回显明文；留空保存时不会修改已保存的密钥。"
              >
                <Input
                  id="ai-api-key"
                  type="password"
                  value={apiKey}
                  onChange={(e) => setApiKey(e.target.value)}
                  placeholder={config?.has_key ? `已保存：${config.api_key}` : 'sk-…（尚未配置）'}
                  autoComplete="new-password"
                />
              </Field>
              <Field
                label="模型"
                htmlFor="ai-model"
                required
                error={errors.model || modelsError || undefined}
                hint="可直接填写模型名称，或先保存配置后拉取上游模型列表。常用：gpt-4o-mini、deepseek-chat、qwen-plus。"
              >
                <div className="input-group">
                  <Input
                    id="ai-model"
                    value={form.model}
                    onChange={(e) => {
                      setSelectedModel('');
                      setModelsError('');
                      update('model', e.target.value);
                    }}
                    placeholder="例如：gpt-4o-mini"
                    invalid={!!errors.model}
                    autoComplete="off"
                  />
                  <Button
                    variant="secondary"
                    loading={pullingModels}
                    onClick={() => void handlePullModels()}
                    icon={<Icon name="refresh" size={15} />}
                  >
                    拉取模型列表
                  </Button>
                </div>
                {models.length > 0 && (
                  <Select
                    value={selectedModel}
                    onChange={(e) => {
                      const value = e.target.value;
                      setSelectedModel(value);
                      if (value) update('model', value);
                    }}
                    aria-label="从已拉取的模型中选择"
                  >
                    <option value="">从列表选择模型（已获取 {models.length} 个）</option>
                    {models.map((name) => (
                      <option key={name} value={name}>
                        {name}
                      </option>
                    ))}
                  </Select>
                )}
              </Field>
              <div className="field-row">
                <Field label="Temperature" htmlFor="ai-temperature" error={errors.temperature} hint="越高越发散，建议 0.5–0.8，范围 0–2。">
                  <div className="range-row">
                    <input
                      className="range"
                      type="range"
                      min={0}
                      max={2}
                      step={0.1}
                      value={Number.isFinite(Number(form.temperature)) ? Math.min(2, Math.max(0, Number(form.temperature))) : 0.7}
                      onChange={(e) => update('temperature', e.target.value)}
                      aria-label="Temperature 滑块"
                    />
                    <input
                      id="ai-temperature"
                      className="input"
                      type="number"
                      min={0}
                      max={2}
                      step={0.1}
                      value={form.temperature}
                      onChange={(e) => update('temperature', e.target.value)}
                    />
                  </div>
                </Field>
                <Field label="Max Tokens" htmlFor="ai-max-tokens" error={errors.max_tokens} hint="单次生成的最大输出 token 数，默认 16384；推理型模型建议 16384 或更高，避免思考过程耗尽额度。">
                  <Input
                    id="ai-max-tokens"
                    type="number"
                    min={256}
                    max={32768}
                    step={256}
                    value={form.max_tokens}
                    onChange={(e) => update('max_tokens', e.target.value)}
                    invalid={!!errors.max_tokens}
                  />
                </Field>
              </div>
              <Field
                label="系统提示词"
                htmlFor="ai-system-prompt"
                extra={
                  <Button size="sm" variant="ghost" onClick={resetPrompt} disabled={!form.system_prompt}>
                    恢复默认
                  </Button>
                }
                hint="留空时使用内置 GEO 提示词模板（包含结论前置、问题式小标题、FAQ 与 JSON-LD 约束）。"
              >
                <textarea
                  id="ai-system-prompt"
                  className="textarea textarea--mono ai-prompt-input"
                  rows={9}
                  value={form.system_prompt}
                  onChange={(e) => update('system_prompt', e.target.value)}
                  placeholder={'留空使用内置 GEO 模板（推荐）。\n可在此补充品牌口径、禁用词或行业约束。'}
                />
                <div className="placeholder-chips">
                  <span className="placeholder-chips-label">支持占位符</span>
                  {PROMPT_PLACEHOLDERS.map((item) => (
                    <code className="code-inline" key={item}>
                      {item}
                    </code>
                  ))}
                </div>
              </Field>

              <div className="form-footer">
                <span className="form-footer-note">保存后立即生效；配置密钥将加密存储。</span>
                <Button variant="primary" icon={<Icon name="check" size={16} />} loading={saving} onClick={() => void handleSave()}>
                  保存配置
                </Button>
              </div>
            </div>
          </Card>
        </div>

        <aside className="settings-side">
          <Card title="连接测试" subtitle="使用当前填写的配置发起一次轻量请求">
            <div className="test-panel">
              <Button variant="secondary" block loading={testing} icon={<Icon name="ai" size={16} />} onClick={() => void handleTest()}>
                测试连接
              </Button>
              <div className="test-panel-hint">未修改密钥时，将使用已保存的 API Key 进行测试。</div>
              {testError && <Alert kind="danger">{testError}</Alert>}
              {testResult && (
                <div className={`test-result ${testResult.ok ? 'test-result--ok' : 'test-result--danger'}`}>
                  <div className="test-result-head">
                    <span className="test-result-dot" />
                    <strong>{testResult.ok ? '连接成功' : '连接失败'}</strong>
                  </div>
                  {testResult.ok && (
                    <div className="test-result-metrics">
                      <span>
                        延迟 <b className="num">{formatNumber(testResult.latency_ms)} ms</b>
                      </span>
                      <span>
                        可用模型 <b className="num">{formatNumber(testResult.models?.length || 0)} 个</b>
                      </span>
                    </div>
                  )}
                  {testResult.message && <div className="test-result-msg">{testResult.message}</div>}
                </div>
              )}
            </div>
          </Card>

          <Card title="兼容服务与填写示例" subtitle="任何 OpenAI 兼容协议的模型服务均可接入">
            <div className="tips-body">
          <p className="tips-text">
              支持 OpenAI、DeepSeek、通义千问（DashScope 兼容模式）、Kimi、智谱 GLM、OpenRouter、Ollama 本地部署等服务，填写服务商提供的 Base URL、API Key 与模型名称即可。
            </p>
            <div className="tips-list">
              {SERVICE_EXAMPLES.map((item) => (
                <div className="tips-row" key={item.name}>
                  <span className="tips-name">{item.name}</span>
                  <code className="tips-url mono">{item.url}</code>
                </div>
              ))}
            </div>
            <div className="tips-note">示例地址仅供参考，请以服务商最新文档为准。API Key 使用 AES-256-GCM 加密存储，保存后不会再以明文返回。</div>
          </div>
          </Card>
        </aside>
      </div>
    </div>
  );
}
