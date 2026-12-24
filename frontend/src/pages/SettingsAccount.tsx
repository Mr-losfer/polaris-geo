import { useState } from 'react';
import type { FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { Alert } from '../components/Alert';
import { Badge } from '../components/Badge';
import { Button } from '../components/Button';
import { Card } from '../components/Card';
import { Field, Input } from '../components/Field';
import { Icon } from '../components/Icon';
import { PageHeader } from '../components/PageHeader';
import { api } from '../lib/api';
import { useAuth } from '../lib/auth';
import { formatDateTime } from '../lib/format';
import { useDocumentTitle } from '../lib/hooks';
import { useToast } from '../lib/toast';

export function SettingsAccount() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const toast = useToast();
  const [oldPassword, setOldPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  useDocumentTitle('账号安全');

  const handleChangePassword = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    if (!oldPassword) {
      setError('请输入当前密码');
      return;
    }
    if (!newPassword) {
      setError('请输入新密码');
      return;
    }
    if (newPassword.length < 8) {
      setError('新密码至少需要 8 位字符');
      return;
    }
    if (newPassword !== confirmPassword) {
      setError('两次输入的新密码不一致');
      return;
    }
    setSubmitting(true);
    try {
      await api.auth.changePassword(oldPassword, newPassword);
      toast.success('密码已修改，下次登录请使用新密码');
      setOldPassword('');
      setNewPassword('');
      setConfirmPassword('');
    } catch (err) {
      setError(err instanceof Error ? err.message : '修改密码失败，请重试');
    } finally {
      setSubmitting(false);
    }
  };

  const handleLogout = () => {
    logout();
    navigate('/login', { replace: true });
  };

  return (
    <div>
      <PageHeader title="账号安全" description="管理登录账号、修改密码与退出当前会话。" />
      <div className="settings-single">
        <Card title="账号信息">
          <div className="account-profile">
            <span className="account-avatar-lg">{(user?.username || 'A').slice(0, 1).toUpperCase()}</span>
            <div className="account-profile-info">
              <div className="account-profile-name">
                {user?.username || '管理员'}
                <Badge tone="neutral">{user?.role === 'admin' ? '管理员' : user?.role || '成员'}</Badge>
              </div>
              <div className="account-profile-meta">
                用户编号 #{user?.id ?? '—'} · 创建于 {formatDateTime(user?.created_at)}
              </div>
            </div>
          </div>
        </Card>

        <Card title="修改密码" subtitle="修改后当前登录状态保持有效，下次登录请使用新密码。">
          <form className="stack-form" onSubmit={handleChangePassword} noValidate>
            {error && <Alert kind="danger">{error}</Alert>}
            <Field label="当前密码" htmlFor="account-old">
              <Input
                id="account-old"
                type="password"
                value={oldPassword}
                onChange={(e) => setOldPassword(e.target.value)}
                autoComplete="current-password"
                placeholder="请输入当前密码"
              />
            </Field>
            <div className="field-row">
              <Field label="新密码" htmlFor="account-new" hint="至少 8 位字符，建议混合字母、数字与符号。">
                <Input
                  id="account-new"
                  type="password"
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  autoComplete="new-password"
                  placeholder="请输入新密码"
                />
              </Field>
              <Field label="确认新密码" htmlFor="account-confirm">
                <Input
                  id="account-confirm"
                  type="password"
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  autoComplete="new-password"
                  placeholder="再次输入新密码"
                />
              </Field>
            </div>
            <div className="form-footer form-footer--plain">
              <Button variant="primary" type="submit" icon={<Icon name="check" size={16} />} loading={submitting}>
                更新密码
              </Button>
            </div>
          </form>
        </Card>

        <Card title="退出登录" subtitle="退出后需要重新输入用户名与密码，已发布内容与数据不受影响。">
          <div className="logout-row">
            <div className="logout-text">
              <div className="switch-title">退出当前账号</div>
              <div className="switch-desc">登录状态保存在本机浏览器中，公共设备上使用完毕后请及时退出。</div>
            </div>
            <Button variant="danger" icon={<Icon name="logout" size={16} />} onClick={handleLogout}>
              退出登录
            </Button>
          </div>
        </Card>
      </div>
    </div>
  );
}
