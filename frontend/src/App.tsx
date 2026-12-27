import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom';
import { LogoMark } from './components/Icon';
import { Layout } from './components/Layout';
import { AuthProvider, useAuth } from './lib/auth';
import { ToastProvider } from './lib/toast';
import { Analytics } from './pages/Analytics';
import { ArticleDetail } from './pages/ArticleDetail';
import { Articles } from './pages/Articles';
import { Dashboard } from './pages/Dashboard';
import { Keywords } from './pages/Keywords';
import { Links } from './pages/Links';
import { Login } from './pages/Login';
import { NotFound } from './pages/NotFound';
import { SettingsAccount } from './pages/SettingsAccount';
import { SettingsAI } from './pages/SettingsAI';
import { SettingsSite } from './pages/SettingsSite';
import { SettingsUpdate } from './pages/SettingsUpdate';
import { Submissions } from './pages/Submissions';

function BootScreen() {
  return (
    <div className="boot-screen">
      <LogoMark size={40} className="boot-logo" />
      <span className="spinner boot-spinner" style={{ width: 18, height: 18 }} />
    </div>
  );
}

function RequireAuth() {
  const { user, booting } = useAuth();
  const location = useLocation();
  if (booting) return <BootScreen />;
  if (!user) {
    return <Navigate to="/login" replace state={{ from: `${location.pathname}${location.search}` }} />;
  }
  return <Outlet />;
}

function LoginRoute() {
  return <Login />;
}

export default function App() {
  return (
    <BrowserRouter basename="/admin">
      <ToastProvider>
        <AuthProvider>
          <Routes>
            <Route path="/login" element={<LoginRoute />} />
            <Route element={<RequireAuth />}>
              <Route element={<Layout />}>
                <Route path="/" element={<Dashboard />} />
                <Route path="/articles" element={<Articles />} />
                <Route path="/articles/:id" element={<ArticleDetail />} />
                <Route path="/keywords" element={<Keywords />} />
                <Route path="/links" element={<Links />} />
                <Route path="/analytics" element={<Analytics />} />
                <Route path="/submissions" element={<Submissions />} />
                <Route path="/settings" element={<Navigate to="/settings/ai" replace />} />
                <Route path="/settings/ai" element={<SettingsAI />} />
                <Route path="/settings/site" element={<SettingsSite />} />
                <Route path="/settings/update" element={<SettingsUpdate />} />
                <Route path="/settings/account" element={<SettingsAccount />} />
              </Route>
            </Route>
            <Route element={<RequireAuth />}>
              <Route path="*" element={<NotFound />} />
            </Route>
          </Routes>
        </AuthProvider>
      </ToastProvider>
    </BrowserRouter>
  );
}
