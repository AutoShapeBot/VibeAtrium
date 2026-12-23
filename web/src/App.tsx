import React from 'react';
import { BrowserRouter, Navigate, Outlet, Route, Routes, Link, useLocation, useNavigate, NavLink } from 'react-router-dom';
import { AuthProvider, useAuth } from './auth';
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

function Layout() {
  const { me, site, logout } = useAuth();
  const nav = useNavigate();
  const isStaff = me?.isAdmin || me?.isAuditor;
  return (
    <div className="app-shell">
      <header className="topbar">
        <Link to="/" className="brand">
          {site.logo ? <img src={site.logo} alt="" className="brand-logo" /> : <span className="brand-mark">VA</span>}
          <span className="brand-name">{site.siteName || 'VibeAtrium'}</span>
        </Link>
        <nav className="nav">
          <NavLink to="/" end>看板</NavLink>
          <NavLink to="/my-apps">我的应用</NavLink>
          {isStaff && <NavLink to="/admin/reviews">审核</NavLink>}
          {isStaff && <NavLink to="/admin/apps">应用管理</NavLink>}
          {isStaff && <NavLink to="/admin/users">用户</NavLink>}
          {isStaff && <NavLink to="/admin/org">组织</NavLink>}
          {me?.isAdmin && <NavLink to="/admin/settings">设置</NavLink>}
          {isStaff && <NavLink to="/admin/audit">审计</NavLink>}
        </nav>
        <div className="topbar-right">
          {me && (
            <>
              <span className="user-chip" title={me.user.deptName}>
                {me.user.displayName}
                {me.isAdmin && <em>管理员</em>}
                {!me.isAdmin && me.isAuditor && <em>审计员</em>}
              </span>
              <button className="btn btn-ghost btn-sm" onClick={async () => { await logout(); nav('/login'); }}>退出</button>
            </>
          )}
        </div>
      </header>
      <main className="container">
        <Outlet />
      </main>
      <footer className="footer">VibeAtrium · 内部自建应用统一门户</footer>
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
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </AuthProvider>
    </BrowserRouter>
  );
}
