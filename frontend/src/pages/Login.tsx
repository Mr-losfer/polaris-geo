import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { Navigate, useLocation } from 'react-router-dom';
import { Alert } from '../components/Alert';
import { Button } from '../components/Button';
import { Field, Input } from '../components/Field';
import { LogoMark, Icon } from '../components/Icon';
import { api, ApiError } from '../lib/api';
import { useAuth } from '../lib/auth';
import { useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

function LoginOrbit() {
  return (
    <svg className="login-orbit" viewBox="0 0 520 520" fill="none" stroke="currentColor" aria-hidden="true">
      <circle cx="260" cy="260" r="220" strokeWidth="1" opacity="0.22" />
      <circle cx="260" cy="260" r="156" strokeWidth="1" opacity="0.15" />
      <circle cx="260" cy="260" r="86" strokeWidth="1" opacity="0.22" />
      <path d="M260 24v472M24 260h472" strokeWidth="1" opacity="0.12" />
      <path d="M260 104l23 133 133 23-133 23-23 133-23-133-133-23 133-23z" strokeWidth="1.2" opacity="0.5" />
      <circle cx="260" cy="260" r="5" fill="currentColor" stroke="none" opacity="0.7" />
    </svg>
  );
}

export function Login() {
  const { user, status, statusError, booting, loginSuccess, refreshStatus } = useAuth();
  const location = useLocation();
  const toast = useToast();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [retrying, setRetrying] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const from = useMemo(() => {
    const state = location.state as { from?: string } | null;
    const target = state?.from;
    if (target && target.startsWith('/') && !target.startsWith('//')) return target;
    return '/';
  }, [location.state]);

  const setupMode = !!status && !status.initialized;
  useDocumentTitle(setupMode ? '初始化管理员' : '登录');

  const handleRetry = async () => {
    setRetrying(true);
    await refreshStatus();
    setRetrying(false);
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    const uname = username.trim();
    if (!uname) {
      setError('请输入用户名');
      return;
    }
    if (!password) {
      setError('请输入密码');
      return;
    }
    if (setupMode) {
      if (password.length < 8) {
        setError('密码至少需要 8 位字符');
        return;
      }
      if (password !== confirmPassword) {
        setError('两次输入的密码不一致');
        return;
      }
    }
    setSubmitting(true);
    try {
      if (setupMode) {
        const res = await api.auth.setup(uname, password);
        loginSuccess(res.token, res.user);
        toast.success('管理员已创建，欢迎使用 Polaris GEO');
      } else {
        const res = await api.auth.login(uname, password);
        loginSuccess(res.token, res.user);
        toast.success(`欢迎回来，${res.user.username}`);
      }
    } catch (err) {
      if (setupMode && err instanceof ApiError && err.status === 409) {
        await refreshStatus();
        setPassword('');
        setConfirmPassword('');
        setNotice('系统已完成初始化，请直接登录。');
      } else {
        setError(err instanceof Error ? err.message : '操作失败，请稍后重试');
      }
    } finally {
      setSubmitting(false);
    }
  };

  if (booting) {
    return (
      <div className="boot-screen">
        <LogoMark size={40} className="boot-logo" />
        <span className="spinner boot-spinner" style={{ width: 18, height: 18 }} />
      </div>
    );
  }

  if (user) return <Navigate to={from} replace />;

  return (
    <div className="login-page">
      <section className="login-brand">
        <div className="login-brand-top">
          <div className="login-logo">
            <LogoMark size={30} />
            <span className="login-logo-word">Polaris</span>
            <span className="login-logo-tag">GEO</span>
          </div>
          <span className="login-brand-mobile-note">让品牌成为 AI 搜索的北极星</span>
        </div>

        <div className="login-brand-mid">
          <div className="login-eyebrow">Generative Engine Optimization</div>
          <h1>
            让品牌成为
            <br />
            AI 搜索的北极星
          </h1>
          <p className="login-lede">
            从关键词洞察到结构化内容，从 AI 引擎引用到可归因的访问数据，一套面向生成式搜索的增长系统。
          </p>
          <div className="login-points">
            <div className="login-point">
              <span className="login-point-num">01</span>
              <div>
                <strong>GEO 内容引擎</strong>
                <span>结论前置、问题式结构、FAQ 与 JSON-LD，一次生成即可发布。</span>
              </div>
            </div>
            <div className="login-point">
              <span className="login-point-num">02</span>
              <div>
                <strong>AI 来源识别与归因</strong>
                <span>识别 ChatGPT、Perplexity、豆包、Kimi 等引擎带来的访问与转化。</span>
              </div>
            </div>
            <div className="login-point">
              <span className="login-point-num">03</span>
              <div>
                <strong>可收录地址与智能跳转</strong>
                <span>301 / 302 跳转、UTM 追加与点击统计，统一管理站内外流量入口。</span>
              </div>
            </div>
          </div>
        </div>

        <div className="login-brand-foot">
          <span>自托管 · 单二进制交付</span>
          <span>{status?.version ? `版本 ${status.version}` : 'Polaris GEO'}</span>
        </div>
        <LoginOrbit />
      </section>

      <section className="login-panel">
        <div className="login-card">
          {!status ? (
            <div className="login-status-error">
              <div className="login-form-head">
                <div className="login-form-eyebrow">连接失败</div>
                <h2>暂时无法连接服务</h2>
                <p>{statusError || '未能获取系统状态，请确认服务已启动后重试。'}</p>
              </div>
              <Button variant="primary" size="lg" block loading={retrying} onClick={handleRetry} icon={<Icon name="refresh" size={16} />}>
                重新连接
              </Button>
            </div>
          ) : (
            <>
              <div className="login-form-head">
                <div className="login-form-eyebrow">{setupMode ? '首次使用' : '控制台登录'}</div>
                <h2>{setupMode ? '初始化管理员账号' : '欢迎回来'}</h2>
                <p>
                  {setupMode
                    ? '当前系统尚未初始化。创建管理员账号后，即可开始配置站点与 AI 模型。'
                    : '使用管理员账号登录，管理内容、关键词与流量数据。'}
                </p>
              </div>
              {notice && <Alert kind="info" className="login-alert">{notice}</Alert>}
              {error && <Alert kind="danger" className="login-alert">{error}</Alert>}
              <form className="login-form" onSubmit={handleSubmit} noValidate>
                <Field label="用户名" htmlFor="login-username">
                  <Input
                    id="login-username"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    autoComplete="username"
                    placeholder="请输入用户名"
                    autoFocus
                  />
                </Field>
                <Field label="密码" htmlFor="login-password">
                  <Input
                    id="login-password"
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    autoComplete={setupMode ? 'new-password' : 'current-password'}
                    placeholder={setupMode ? '至少 8 位字符' : '请输入密码'}
                  />
                </Field>
                {setupMode && (
                  <Field label="确认密码" htmlFor="login-confirm">
                    <Input
                      id="login-confirm"
                      type="password"
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      autoComplete="new-password"
                      placeholder="再次输入密码"
                    />
                  </Field>
                )}
                <Button type="submit" variant="primary" size="lg" block loading={submitting}>
                  {setupMode ? '创建管理员并进入' : '登录'}
                </Button>
              </form>
              <div className="login-form-foot">
                {setupMode
                  ? '密码将使用 bcrypt 加密存储，请妥善保管管理员凭据。'
                  : '登录状态有效期 7 天；连续多次失败将暂时限制登录。'}
              </div>
            </>
          )}
        </div>
      </section>
    </div>
  );
}
