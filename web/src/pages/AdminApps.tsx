import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, AUTH_MODE_LABEL, STATUS_LABEL, fmtTime } from '../api';
import { useAuth } from '../auth';
import { useUI } from '../ui';

type Grant = { subjectType: string; subjectId: string | null };

export default function AdminApps() {
  const { me } = useAuth();
  const { toast, confirm } = useUI();
  const isAdmin = me?.isAdmin;
  const [q, setQ] = useState('');
  const [status, setStatus] = useState('');
  const [expiring, setExpiring] = useState(false);
  const [items, setItems] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');

  // grants editor
  const [gApp, setGApp] = useState<any>(null);
  const [grants, setGrants] = useState<Grant[]>([]);
  const [depts, setDepts] = useState<any[]>([]);
  const [users, setUsers] = useState<any[]>([]);
  const [addDept, setAddDept] = useState('');
  const [addUser, setAddUser] = useState('');
  const [gErr, setGErr] = useState('');

  const load = useCallback(async () => {
    setLoading(true); setErr('');
    try {
      const p = new URLSearchParams();
      if (q) p.set('q', q);
      if (status) p.set('status', status);
      if (expiring) p.set('expiringDays', '14');
      p.set('pageSize', '100');
      const r = await api('/admin/apps?' + p.toString());
      setItems(r.items);
    } catch (e: any) { setErr(e.message); } finally { setLoading(false); }
  }, [q, status, expiring]);

  useEffect(() => { const t = setTimeout(load, 250); return () => clearTimeout(t); }, [load]);

  const changeStatus = async (a: any, target: string) => {
    const targetLabel = STATUS_LABEL[target] || target;
    const ok = await confirm({
      title: `变更应用状态为「${targetLabel}」`,
      message: `确定将「${a.name}」的状态变更为「${targetLabel}」？该操作会立即生效并写入审计日志。`,
      confirmText: `设为${targetLabel}`,
      danger: target === 'offline' || target === 'archived',
    });
    if (!ok) return;
    try {
      await api(`/admin/apps/${a.id}/status`, { body: { status: target, reason: '管理员操作' } });
      toast(`「${a.name}」已变更为「${targetLabel}」。`, 'success');
      load();
    } catch (e: any) { toast(e.message || '状态变更失败', 'error'); }
  };

  const openGrants = async (a: any) => {
    setGApp(a); setGErr(''); setAddDept(''); setAddUser('');
    try {
      const r = await api(`/admin/apps/${a.id}/grants`);
      setGrants(r.items.map((g: any) => ({ subjectType: g.subjectType, subjectId: g.subjectId })));
      if (depts.length === 0) api('/departments').then((d) => setDepts(d.items));
      if (users.length === 0) api('/users?pageSize=100').then((u) => setUsers(u.items));
    } catch (e: any) { setGErr(e.message); }
  };

  const grantName = (g: Grant) => {
    if (g.subjectType === 'all') return '全员';
    if (g.subjectType === 'department') return '部门：' + (depts.find((d) => d.id === g.subjectId)?.name || g.subjectId);
    return '用户：' + (users.find((u) => u.id === g.subjectId)?.displayName || g.subjectId);
  };

  const saveGrants = async () => {
    if (!gApp) return;
    setGErr('');
    try {
      const r = await api(`/admin/apps/${gApp.id}/grants`, { method: 'PUT', body: { grants } });
      setGrants(r.items.map((g: any) => ({ subjectType: g.subjectType, subjectId: g.subjectId })));
      toast(`「${gApp.name}」的可见范围已更新。`, 'success');
    } catch (e: any) { setGErr(e.message); }
  };

  const hasAll = grants.some((g) => g.subjectType === 'all');

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>应用管理</h1>
          <p className="muted">管理全部已登记应用：状态流转、可见范围（全员 / 部门含子部门 / 指定用户）。</p>
        </div>
        {isAdmin && <Link className="btn" to="/help/admin-guide">管理员手册</Link>}
      </div>
      {err && <div className="alert alert-error">{err}</div>}

      <div className="toolbar">
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="搜索名称 / slug / 简介" />
        <select value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="">全部状态</option>
          {Object.keys(STATUS_LABEL).map((s) => <option key={s} value={s}>{STATUS_LABEL[s]}</option>)}
        </select>
        <label className="checkbox"><input type="checkbox" checked={expiring} onChange={(e) => setExpiring(e.target.checked)} /> 仅看 14 天内到期</label>
      </div>

      {loading ? <div className="loading">加载中…</div> : items.length === 0 ? <div className="empty-state"><h3>没有符合条件的应用</h3></div> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>应用</th><th>接入方式</th><th>状态</th><th>有效期</th><th>归属部门</th><th>操作</th></tr></thead>
            <tbody>
              {items.map((a) => (
                <tr key={a.id}>
                  <td><Link className="link" to={`/apps/${a.id}`}><strong>{a.name}</strong></Link><div className="muted small">{a.slug}</div></td>
                  <td><span className={`badge badge-${a.authMode === 'sso' ? 'green' : 'amber'}`}>{AUTH_MODE_LABEL[a.authMode]}</span></td>
                  <td>
                    <span className={`badge badge-${a.status === 'published' ? 'green' : a.status === 'pending' ? 'blue' : a.status === 'expired' || a.status === 'rejected' ? 'red' : 'gray'}`}>{STATUS_LABEL[a.status] || a.status}</span>
                    {a.pendingReviewId && <div className="muted small">有待处理审核</div>}
                  </td>
                  <td className="small">{a.listedExpiresAt ? <span className={a.remainingDays != null && a.remainingDays <= 14 ? 'text-danger' : ''}>{fmtTime(a.listedExpiresAt)}（{a.remainingDays} 天）</span> : '—'}</td>
                  <td>{a.deptName}</td>
                  <td>
                    <div className="cell-actions">
                      {isAdmin && a.status === 'published' && <button className="btn btn-sm" onClick={() => changeStatus(a, 'maintenance')}>维护</button>}
                      {isAdmin && (a.status === 'published' || a.status === 'maintenance') && <button className="btn btn-sm" onClick={() => changeStatus(a, 'offline')}>下线</button>}
                      {isAdmin && (a.status === 'maintenance' || a.status === 'offline') && <button className="btn btn-sm" onClick={() => changeStatus(a, 'published')}>恢复上线</button>}
                      {isAdmin && a.status !== 'archived' && a.status !== 'pending' && <button className="btn btn-sm" onClick={() => changeStatus(a, 'archived')}>归档</button>}
                      {isAdmin && <button className="btn btn-sm" onClick={() => openGrants(a)}>可见范围</button>}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {gApp && (
        <section className="card grants-panel">
          <div className="section-title">
            <h2>可见范围 · {gApp.name}</h2>
            <button className="btn btn-sm" onClick={() => setGApp(null)}>关闭</button>
          </div>
          <p className="muted small">多个条件取并集：命中任意一条即可见。授权给部门时自动包含其下级部门；学生按所在学院被覆盖。</p>
          {gErr && <div className="alert alert-error">{gErr}</div>}
          <div className="grant-list">
            {grants.length === 0 && <span className="muted">暂无授权项（将默认不可见，保存时若无任何项会回退为全员）</span>}
            {grants.map((g, i) => (
              <span className="chip chip-lg" key={i}>
                {grantName(g)}
                <button className="chip-x" onClick={() => setGrants(grants.filter((_, j) => j !== i))}>×</button>
              </span>
            ))}
          </div>
          <div className="toolbar">
            <button className="btn btn-sm" disabled={hasAll} onClick={() => setGrants([{ subjectType: 'all', subjectId: null }])}>设为全员可见</button>
            <select value={addDept} onChange={(e) => setAddDept(e.target.value)} disabled={hasAll}>
              <option value="">选择部门/学院…</option>
              {depts.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
            </select>
            <button className="btn btn-sm" disabled={hasAll || !addDept} onClick={() => { setGrants([...grants, { subjectType: 'department', subjectId: addDept }]); setAddDept(''); }}>添加部门</button>
            <select value={addUser} onChange={(e) => setAddUser(e.target.value)} disabled={hasAll}>
              <option value="">选择指定用户…</option>
              {users.map((u) => <option key={u.id} value={u.id}>{u.displayName}（{u.identityType === 'staff' ? '教职工' : u.identityType === 'undergrad' ? '本科生' : '研究生'}）</option>)}
            </select>
            <button className="btn btn-sm" disabled={hasAll || !addUser} onClick={() => { setGrants([...grants, { subjectType: 'user', subjectId: addUser }]); setAddUser(''); }}>添加用户</button>
          </div>
          <div className="form-actions">
            <button className="btn btn-primary" onClick={saveGrants}>保存可见范围</button>
          </div>
        </section>
      )}
    </div>
  );
}
