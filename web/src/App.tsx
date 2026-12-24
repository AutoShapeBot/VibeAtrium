import React, { useEffect, useState } from 'react';
import { BrowserRouter, Navigate, Outlet, Route, Routes, Link, useLocation, useNavigate, NavLink } from 'react-router-dom';
import { AuthProvider, useAuth } from './auth';
import { UIProvider } from './ui';
import {
  IconGrid, IconStack, IconClipboard, IconCube, IconUsers, IconBuilding,
  IconSettings, IconFileText, IconLogout, IconMenu, IconX, IconBook,
} from './icons';
import Login from './pages/Login';
import Board from './pages/Board';
import AppDetail from './pages/AppDetail';
import MyApps from './pages/MyApps';
import AppForm from './pages/AppForm';
import AppChange from './pages/AppChange';
import AppManage from './pages/AppManage';
import ReviewList from './pages/ReviewList';
import ReviewDetail from './pages/ReviewDetail';
import AdminApps from './pages/AdminApps';
import Users from './pages/Users';
import Org from './pages/Org';
import Settings from './pages/Settings';
import Audit from './pages/Audit';
import Help from './pages/Help';

type NavItem = { to: string; label: string; icon: React.ReactNode; end?: boolean };

function Layout() {
  const { me, site, logout } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const [drawer, setDrawer] = useState(false);

  const isStaff = !!(me?.isAdmin || me?.isAuditor);
  const isAdmin = !!me?.isAdmin;

  useEffect(() => { setDrawer(false); }, [loc.pathname]);

  const portalItems: NavItem[] = [
    { to: '/', label: '应用看板', icon: <IconGrid />, end: true },
    { to: '/my-apps', label: '我的应用', icon: <IconStack /> },
  ];
  const manageItems: NavItem[] = isStaff ? [
    { to: '/admin/reviews', label: '申请审核', icon: <IconClipboard /> },
    { to: '/admin/apps', label: '应用管理', icon: <IconCube /> },
    { to: '/admin/users', label: '用户管理', icon: <IconUsers /> },
    { to: '/admin/org', label: '组织与班级', icon: <IconBuilding /> },
  ] : [];
  const systemItems: NavItem[] = isStaff ? [
    ...(isAdmin ? [{ to: '/admin/settings', label: '系统设置', icon: <IconSettings /> }] : []),
    { to: '/admin/audit', label: '审计日志', icon: <IconFileText /> },
  ] : [];
  const helpItems: NavItem[] = [
    { to: '/help', label: '使用手册', icon: <IconBook /> },
  ];

  const renderItems = (items: NavItem[]) => items.map((it) => (
    <NavLink
      key={it.to}
      to={it.to}
      end={it.end}
      className={({ isActive }) => `side-link${isActive ? ' active' : ''}`}
    >
      <span className="side-icon">{it.icon}</span>
      <span>{it.label}</span>
    </NavLink>
  ));

  const roleLabel = isAdmin ? '平台管理员' : me?.isAuditor ? '审计员' : '普通用户';
  const displayName = me?.user?.displayName || me?.user?.username || '未登录';
  const initial = displayName.slice(0, 1).toUpperCase();

  return (
    <div className="app-shell">
      <aside className={`sidebar${drawer ? ' open' : ''}`} aria-label="主导航">
        <div className="side-brand-row">
          <Link to="/" className="side-brand">
            {site.logo
              ? <img src={site.logo} alt="" className="brand-logo" />
              : <span className="brand-mark">VA</span>}
            <span className="side-brand-text">
              <span className="side-brand-name">{site.siteName || 'VibeAtrium'}</span>
              <span className="side-brand-sub">统一应用门户</span>
            </span>
          </Link>
          <button type="button" className="icon-btn side-close" aria-label="关闭导航" onClick={() => setDrawer(false)}>
            <IconX size={18} />
          </button>
        </div>

        <nav className="side-nav">
          <div className="nav-group">
            <div className="nav-group-title">工作台</div>
            {renderItems(portalItems)}
          </div>
          {manageItems.length > 0 && (
            <div className="nav-group">
              <div className="nav-group-title">管理{!isAdmin ? ' · 只读' : ''}</div>
              {renderItems(manageItems)}
            </div>
          )}
          {systemItems.length > 0 && (
            <div className="nav-group">
              <div className="nav-group-title">系统</div>
              {renderItems(systemItems)}
            </div>
          )}
          <div className="nav-group">
            <div className="nav-group-title">帮助</div>
            {renderItems(helpItems)}
          </div>
        </nav>

        {me && (
          <div className="side-foot">
            <div className="side-user">
              <span className="avatar" aria-hidden="true">{initial}</span>
              <span className="side-user-meta">
                <span className="side-user-name" title={displayName}>{displayName}</span>
                <span className="side-user-role">{roleLabel}{me.user?.deptName ? ` · ${me.user.deptName}` : ''}</span>
              </span>
              <button
                type="button"
                className="icon-btn"
                title="退出登录"
                aria-label="退出登录"
                onClick={async () => { await logout(); nav('/login'); }}
              >
                <IconLogout size={17} />
              </button>
            </div>
          </div>
        )}
      </aside>

      {drawer && <div className="side-scrim" onClick={() => setDrawer(false)} />}

      <div className="main-col">
        <header className="mobile-bar">
          <button type="button" className="icon-btn" aria-label="打开导航" onClick={() => setDrawer(true)}>
            <IconMenu size={20} />
          </button>
          <Link to="/" className="mobile-brand">{site.siteName || 'VibeAtrium'}</Link>
        </header>
        <main className="page">
          <Outlet />
        </main>
      </div>
    </div>
  );
}

function RequireAuth({ children, roles }: { children: React.ReactElement; roles?: string[] }) {
  const { me, loading } = useAuth();
  const loc = useLocation();
  if (loading) return <div className="loading">加载中…</div>;
  if (!me) return <Navigate to="/login" state={{ from: loc.pathname + loc.search }} replace />;
  if (roles && !roles.some((r) => me.roles.includes(r))) {
    return <div className="empty-state"><h3>无权限访问</h3><p>当前账号没有查看该页面的权限。</p></div>;
  }
  return children;
}

export default function App() {
  return (
    <UIProvider>
      <BrowserRouter>
        <AuthProvider>
          <Routes>
            <Route path="/login" element={<Login />} />
            <Route element={<RequireAuth><Layout /></RequireAuth>}>
              <Route path="/" element={<Board />} />
              <Route path="/apps/:id" element={<AppDetail />} />
              <Route path="/my-apps" element={<MyApps />} />
              <Route path="/my-apps/new" element={<AppForm />} />
              <Route path="/my-apps/:id/edit" element={<AppForm />} />
              <Route path="/my-apps/:id/change" element={<AppChange />} />
              <Route path="/my-apps/:id" element={<AppManage />} />
              <Route path="/admin/reviews" element={<RequireAuth roles={['platform_admin', 'auditor']}><ReviewList /></RequireAuth>} />
              <Route path="/admin/reviews/:id" element={<RequireAuth roles={['platform_admin', 'auditor']}><ReviewDetail /></RequireAuth>} />
              <Route path="/admin/apps" element={<RequireAuth roles={['platform_admin', 'auditor']}><AdminApps /></RequireAuth>} />
              <Route path="/admin/users" element={<RequireAuth roles={['platform_admin', 'auditor']}><Users /></RequireAuth>} />
              <Route path="/admin/org" element={<RequireAuth roles={['platform_admin', 'auditor']}><Org /></RequireAuth>} />
              <Route path="/admin/settings" element={<RequireAuth roles={['platform_admin']}><Settings /></RequireAuth>} />
              <Route path="/admin/audit" element={<RequireAuth roles={['platform_admin', 'auditor']}><Audit /></RequireAuth>} />
              <Route path="/help" element={<Help />} />
              <Route path="/help/:slug" element={<Help />} />
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </AuthProvider>
      </BrowserRouter>
    </UIProvider>
  );
}
