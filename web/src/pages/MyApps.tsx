import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, AUTH_MODE_LABEL, STATUS_LABEL, fmtTime } from '../api';

export default function MyApps() {
  const [items, setItems] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');

  const load = () => {
    setLoading(true);
    api('/apps?mine=1&pageSize=100')
      .then((r) => setItems(r.items))
      .catch((e) => setErr(e.message))
      .finally(() => setLoading(false));
  };
  useEffect(load, []);

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>我的应用</h1>
          <p className="muted">你申请或负责的接入应用。草稿与驳回项可编辑后重新提交；仅登记应用到期前可申请续期或升级 SSO。</p>
        </div>
        <div className="detail-actions">
          <Link className="btn" to="/help/app-owner-guide">负责人指引</Link>
          <Link className="btn btn-primary" to="/my-apps/new">＋ 新建应用申请</Link>
        </div>
      </div>
      {err && <div className="alert alert-error">{err}</div>}
      {loading ? <div className="loading">加载中…</div> : items.length === 0 ? (
        <div className="empty-state"><h3>还没有应用</h3><p>提交第一个接入申请，让校内同事在看板上发现它。</p><Link className="btn btn-primary" to="/my-apps/new">新建应用申请</Link></div>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>应用</th><th>接入方式</th><th>状态</th><th>有效期 / 待办</th><th>最近更新</th><th>操作</th></tr></thead>
            <tbody>
              {items.map((a) => (
                <tr key={a.id}>
                  <td>
                    <strong>{a.name}</strong>
                    <div className="muted small">{a.slug} · {a.deptName}</div>
                  </td>
                  <td>{AUTH_MODE_LABEL[a.authMode]}</td>
                  <td>
                    <span className={`badge badge-${a.status === 'published' ? 'green' : a.status === 'pending' ? 'blue' : a.status === 'expired' || a.status === 'rejected' ? 'red' : 'gray'}`}>
                      {STATUS_LABEL[a.status] || a.status}
                    </span>
                    {a.pendingReviewId && <div className="muted small">审核中</div>}
                  </td>
                  <td>
                    {a.listedExpiresAt ? (
                      <span className={a.remainingDays != null && a.remainingDays <= 14 ? 'text-danger' : ''}>
                        {fmtTime(a.listedExpiresAt)}{a.remainingDays != null ? `（剩余 ${a.remainingDays} 天）` : ''}
                      </span>
                    ) : '—'}
                  </td>
                  <td className="muted small">{fmtTime(a.updatedAt)}</td>
                  <td>
                    <div className="cell-actions">
                      <Link className="btn btn-sm" to={`/my-apps/${a.id}`}>管理</Link>
                      {(a.status === 'draft' || a.status === 'rejected') && <Link className="btn btn-sm" to={`/my-apps/${a.id}/edit`}>编辑</Link>}
                      {(a.status === 'published' || a.status === 'maintenance') && !a.pendingReviewId && <Link className="btn btn-sm" to={`/my-apps/${a.id}/change`}>申请变更</Link>}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
