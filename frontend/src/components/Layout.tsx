import { useEffect, useState } from 'react';
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useAuth } from '../lib/auth';
import { applyTheme, getInitialTheme } from '../lib/theme';
import type { Theme } from '../lib/theme';
import { Icon, LogoMark } from './Icon';
import type { IconName } from './Icon';

interface NavItem {
  to: string;
  label: string;
  icon: IconName;
  end?: boolean;
}

interface NavGroup {
  label: string;
  items: NavItem[];
}

const NAV_GROUPS: NavGroup[] = [
  {
    label: '工作台',
    items: [
      { to: '/', label: '概览', icon: 'dashboard', end: true },
      { to: '/analytics', label: '流量分析', icon: 'chart' },
    ],
  },
  {
    label: '增长',
    items: [
      { to: '/articles', label: '文章管理', icon: 'article' },
      { to: '/keywords', label: '关键词库', icon: 'keyword' },
      { to: '/links', label: '跳转链接', icon: 'link' },
      { to: '/submissions', label: '收录提交', icon: 'external' },
    ],
  },
  {
    label: '系统',
    items: [
      { to: '/settings/ai', label: 'AI 配置', icon: 'ai' },
      { to: '/settings/site', label: '站点与品牌', icon: 'site' },
      { to: '/settings/update', label: '版本与更新', icon: 'update' },
    ],
  },
];

export function Layout() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [theme, setTheme] = useState<Theme>(getInitialTheme);

  useEffect(() => {
    setMobileOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    if (!mobileOpen) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMobileOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => {
      document.body.style.overflow = previous;
      window.removeEventListener('keydown', onKey);
    };
  }, [mobileOpen]);

  const switchTheme = (next: Theme) => {
    setTheme(next);
    applyTheme(next);
  };

  const handleLogout = () => {
    logout();
    navigate('/login', { replace: true });
  };

  const initial = (user?.username || 'A').slice(0, 1).toUpperCase();
  const roleLabel = user?.role === 'admin' ? '管理员' : user?.role || '成员';

  return (
    <div className="app-shell">
      <aside className={`sidebar ${mobileOpen ? 'is-open' : ''}`} aria-label="主导航">
        <Link to="/" className="sidebar-brand">
          <LogoMark size={26} />
          <span className="brand-word">Polaris</span>
          <span className="brand-tag">GEO</span>
        </Link>

        <nav className="sidebar-nav">
          {NAV_GROUPS.map((group) => (
            <div className="nav-group" key={group.label}>
              <div className="nav-group-label">{group.label}</div>
              <div className="nav-items">
                {group.items.map((item) => (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    end={item.end}
                    className={({ isActive }) => `nav-item ${isActive ? 'is-active' : ''}`}
                  >
                    <Icon name={item.icon} size={18} />
                    <span>{item.label}</span>
                  </NavLink>
                ))}
              </div>
            </div>
          ))}
        </nav>
        <div className="sidebar-foot">
          <div className="theme-row">
            <span className="theme-label">外观</span>
            <div className="theme-switch" role="group" aria-label="主题切换">
              <button
                type="button"
                className={theme === 'light' ? 'is-active' : ''}
                onClick={() => switchTheme('light')}
                aria-label="浅色主题"
                aria-pressed={theme === 'light'}
              >
                <Icon name="sun" size={15} />
              </button>
              <button
                type="button"
                className={theme === 'dark' ? 'is-active' : ''}
                onClick={() => switchTheme('dark')}
                aria-label="深色主题"
                aria-pressed={theme === 'dark'}
              >
                <Icon name="moon" size={15} />
              </button>
            </div>
          </div>
          <div className="sidebar-account">
            <Link to="/settings/account" className="account-link" title="账号设置">
              <span className="avatar">{initial}</span>
              <span className="account-text">
                <span className="account-name">{user?.username || '管理员'}</span>
                <span className="account-role">{roleLabel}</span>
              </span>
            </Link>
            <button type="button" className="sidebar-logout" onClick={handleLogout} aria-label="退出登录" title="退出登录">
              <Icon name="logout" size={17} />
            </button>
          </div>
        </div>
      </aside>

      {mobileOpen && <div className="sidebar-overlay" onClick={() => setMobileOpen(false)} aria-hidden="true" />}

      <div className="main">
        <header className="topbar">
          <button type="button" className="topbar-menu" onClick={() => setMobileOpen(true)} aria-label="打开导航">
            <Icon name="menu" size={20} />
          </button>
          <Link to="/" className="topbar-brand">
            <LogoMark size={23} />
            <span>Polaris</span>
            <span className="brand-tag">GEO</span>
          </Link>
          <Link to="/settings/account" className="topbar-avatar" aria-label="账号设置">
            {initial}
          </Link>
        </header>
        <main className="content">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
