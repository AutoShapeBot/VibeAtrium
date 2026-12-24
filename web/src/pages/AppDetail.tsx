import React, { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api, AUTH_MODE_LABEL, STATUS_LABEL, fmtTime } from '../api';
import { useAuth } from '../auth';
import { useUI } from '../ui';

export default function AppDetail() {
  const { id } = useParams();
  const nav = useNavigate();
  const { me } = useAuth();
  const { toast } = useUI();
  const [app, setApp] = useState<any>(null);
  const [err, setErr] = useState('');

  useEffect(() => {
    api(`/portal/apps/${id}`).then(setApp).catch((e) => setErr(e.message));
  }, [id]);

  if (err) return <div className="empty-state"><h3>无法查看</h3><p>{err}</p><button className="btn" onClick={() => nav('/')}>返回看板</button></div>;
  if (!app) return <div className="loading">加载中…</div>;
  const isOwner = me?.isAdmin || app.owners?.some((o: any) => o.userId === me?.user?.id);

  const launch = async () => {
    try {
      const res = await api<{ redirectUrl: string }>(`/portal/apps/${app.id}/launch`);
      window.open(res.redirectUrl, '_blank', 'noopener,noreferrer');
    } catch (e: any) { toast(e.message || '无法进入应用', 'error'); }
  };

  return (
    <div>
      <div className="crumbs"><Link to="/">应用看板</Link> / {app.name}</div>
      <div className="detail-card">
        <div className="detail-head">
          <div className="app-icon lg">{app.icon ? <img src={app.icon} alt="" /> : app.name.slice(0, 1)}</div>
          <div style={{ flex: 1 }}>
            <h1>{app.name}</h1>
            <p className="muted">{app.summary || '暂无简介'}</p>
            <div className="app-tags">
              <span className={`badge badge-${app.authMode === 'sso' ? 'green' : 'amber'}`}>{AUTH_MODE_LABEL[app.authMode]}</span>
              <span className="chip">{STATUS_LABEL[app.status] || app.status}</span>
              {app.category && <span className="chip">{app.category}</span>}
              {(app.tags || []).map((t: string) => <span className="chip" key={t}>#{t}</span>)}
            </div>
          </div>
          <div className="detail-actions">
            {(app.status === 'published' || app.status === 'maintenance') && (
              <button className="btn btn-primary" onClick={launch}>进入应用 ↗</button>
            )}
            {isOwner && <Link className="btn" to={`/my-apps/${app.id}`}>管理</Link>}
          </div>
        </div>
        <div className="detail-body">
          <h4>应用说明</h4>
          <p className="pre">{app.description || '负责人尚未填写详细说明。'}</p>
          <dl className="info-grid">
            <div><dt>归属部门</dt><dd>{app.deptName}</dd></div>
            <div><dt>负责人</dt><dd>{app.owners?.map((o: any) => o.displayName).join('、') || '—'}</dd></div>
            <div><dt>入口地址</dt><dd className="break">{app.entryUrl}</dd></div>
            {app.contact && <div><dt>联系方式</dt><dd>{app.contact}</dd></div>}
            {app.authMode === 'listed' && app.listedExpiresAt && (
              <div><dt>临时有效期至</dt><dd>{fmtTime(app.listedExpiresAt)}{app.remainingDays != null ? `（剩余 ${app.remainingDays} 天）` : ''}</dd></div>
            )}
          </dl>
        </div>
      </div>
    </div>
  );
}
