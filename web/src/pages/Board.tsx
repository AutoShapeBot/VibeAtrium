import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, STATUS_LABEL } from '../api';
import { useAuth } from '../auth';
import { useUI } from '../ui';

type App = {
  id: string; slug: string; name: string; summary: string; icon: string; category: string;
  authMode: string; status: string; tags: string[]; owners: any[]; listedExpiresAt?: string;
  remainingDays?: number;
};

function AppCard({ app, me, onLaunch }: { app: App; me: any; onLaunch: (a: App) => void }) {
  const isOwner = me?.isAdmin || app.owners?.some((o) => o.userId === me?.user?.id);
  const expired = app.status === 'expired';
  const open = () => onLaunch(app);
  return (
    <div
      className={`app-card ${app.authMode === 'listed' ? 'listed' : ''}`}
      role="button"
      tabIndex={0}
      onClick={open}
      onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(); } }}
      aria-label={`进入应用 ${app.name}`}
    >
      <div className="app-card-head">
        <div className="app-icon">{app.icon ? <img src={app.icon} alt="" /> : app.name.slice(0, 1)}</div>
        <div className="app-title">
          <h3>{app.name}</h3>
          <div className="app-tags">
            {app.category && <span className="chip">{app.category}</span>}
            {app.authMode === 'listed' && <span className="chip chip-amber">临时入口</span>}
            {app.status === 'maintenance' && <span className="chip chip-blue">维护中</span>}
            {expired && <span className="chip chip-red">已过期</span>}
          </div>
        </div>
      </div>
      <p className="app-summary">{app.summary || '暂无简介'}</p>
      <div className="app-card-foot" onClick={(e) => e.stopPropagation()}>
        <span className="muted">
          {app.authMode === 'listed' && app.remainingDays != null && (
            isOwner ? <span className={app.remainingDays <= 14 ? 'text-danger' : 'text-warn'}>剩余 {app.remainingDays} 天 · </span> : null
          )}
          {app.owners?.[0]?.displayName || '未指定负责人'}
        </span>
        <Link className="link" to={`/apps/${app.id}`} onClick={(e) => e.stopPropagation()}>详情 →</Link>
      </div>
    </div>
  );
}

export default function Board() {
  const { me } = useAuth();
  const { toast } = useUI();
  const [q, setQ] = useState('');
  const [board, setBoard] = useState<{ sso: App[]; listed: App[]; total: number }>({ sso: [], listed: [], total: 0 });
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');

  const load = useCallback(async (query: string) => {
    setLoading(true);
    setErr('');
    try {
      const b = await api(`/portal/apps?q=${encodeURIComponent(query)}`);
      setBoard(b);
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    const t = setTimeout(() => load(q), 250);
    return () => clearTimeout(t);
  }, [q, load]);

  const launch = async (a: App) => {
    try {
      const res = await api<{ redirectUrl: string }>(`/portal/apps/${a.id}/launch`);
      window.open(res.redirectUrl, '_blank', 'noopener,noreferrer');
    } catch (e: any) {
      toast(e.message || '无法进入应用', 'error');
      load(q);
    }
  };

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>应用看板</h1>
          <p className="muted">共 {board.total} 个可访问的应用；点击卡片直接进入。</p>
        </div>
        <div className="head-tools">
          <Link className="btn btn-sm" to="/help/user-guide">使用指南</Link>
          <div className="search-box">
            <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="搜索应用名称、描述、标签…" aria-label="搜索应用" />
          </div>
        </div>
      </div>
      {err && <div className="alert alert-error">{err}</div>}
      {loading ? <div className="loading">加载中…</div> : (
        <>
          {board.sso.length > 0 && (
            <section className="board-section">
              <div className="section-title">
                <h2>统一登录</h2>
                <span className="badge badge-green">SSO · 一次登录即可通行</span>
              </div>
              <div className="card-grid">
                {board.sso.map((a) => <AppCard key={a.id} app={a} me={me} onLaunch={launch} />)}
              </div>
            </section>
          )}
          {board.listed.length > 0 && (
            <section className="board-section">
              <div className="section-title">
                <h2>仅登记（临时入口）</h2>
                <span className="badge badge-amber">临时入口需二次登录，默认 90 天到期后下线</span>
              </div>
              <div className="card-grid">
                {board.listed.map((a) => <AppCard key={a.id} app={a} me={me} onLaunch={launch} />)}
              </div>
            </section>
          )}
          {board.sso.length === 0 && board.listed.length === 0 && (
            <div className="empty-state">
              <h3>还没有可访问的应用</h3>
              <p>你可以在「我的应用」中提交第一个自建系统接入申请。</p>
              <Link className="btn btn-primary" to="/my-apps/new">提交应用申请</Link>
            </div>
          )}
        </>
      )}
    </div>
  );
}
