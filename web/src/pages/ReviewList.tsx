import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, fmtTime } from '../api';
import { useAuth } from '../auth';

const ACTION_LABEL: Record<string, string> = { new: '新申请', renew: '续期', change: '变更', to_sso: '升级 SSO' };
const R_STATUS: Record<string, string> = { pending: '待审核', approved: '已通过', rejected: '已驳回' };

export default function ReviewList() {
  const { me } = useAuth();
  const [tab, setTab] = useState<'pending' | 'all'>('pending');
  const [items, setItems] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');

  useEffect(() => {
    setLoading(true);
    setErr('');
    const q = tab === 'pending' ? '?status=pending&pageSize=100' : '?pageSize=100';
    api('/admin/reviews' + q).then((r) => setItems(r.items)).catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, [tab]);

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>申请审核</h1>
          <p className="muted">应用上线、续期、升级 SSO 均需审核；通过时可为仅登记应用调整有效期。</p>
        </div>
        {me?.isAdmin && <Link className="btn" to="/help/admin-guide">审核指引</Link>}
      </div>
      <div className="tabs">
        <button className={tab === 'pending' ? 'active' : ''} onClick={() => setTab('pending')}>待审核</button>
        <button className={tab === 'all' ? 'active' : ''} onClick={() => setTab('all')}>全部记录</button>
      </div>
      {err && <div className="alert alert-error">{err}</div>}
      {loading ? <div className="loading">加载中…</div> : items.length === 0 ? (
        <div className="empty-state"><h3>暂无记录</h3><p>当前没有{tab === 'pending' ? '待审核的申请' : '审核记录'}。</p></div>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>应用</th><th>类型</th><th>状态</th><th>申请人</th><th>提交时间</th><th>审核人 / 时间</th><th></th></tr></thead>
            <tbody>
              {items.map((r) => (
                <tr key={r.id}>
                  <td><strong>{r.appName}</strong><div className="muted small">{r.appSlug}</div></td>
                  <td>{ACTION_LABEL[r.actionType] || r.actionType}</td>
                  <td><span className={`badge badge-${r.status === 'pending' ? 'blue' : r.status === 'approved' ? 'green' : 'red'}`}>{R_STATUS[r.status] || r.status}</span></td>
                  <td>{r.submittedByName}</td>
                  <td className="muted small">{fmtTime(r.submittedAt)}</td>
                  <td className="muted small">{r.reviewerName ? `${r.reviewerName} · ${fmtTime(r.decidedAt)}` : '—'}</td>
                  <td><Link className="btn btn-sm" to={`/admin/reviews/${r.id}`}>{r.status === 'pending' ? '审核' : '查看'}</Link></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
