import React, { useCallback, useEffect, useState } from 'react';
import { api, fmtTime } from '../api';

const ACTION_HINTS: Record<string, string> = {
  'login.succeeded': '登录成功', 'login.failed': '登录失败', logout: '登出',
  'user.created': '创建用户', 'user.updated': '更新用户', 'user.status_changed': '变更用户状态', 'user.password_reset': '重置密码', 'user.roles_updated': '变更角色', 'users.imported': '批量导入用户',
  'department.created': '新增部门', 'department.updated': '更新部门', 'department.deleted': '删除部门',
  'class_group.created': '新增班级', 'class_group.updated': '更新班级', 'class_group.deleted': '删除班级',
  'app.created': '创建应用', 'app.submitted': '提交申请', 'app.review_approve': '审核通过', 'app.review_reject': '审核驳回', 'app.status_changed': '应用状态变更', 'app.listed_expired': '仅登记到期下线', 'app.credentials_reset': '重置凭证', 'app.callbacks_updated': '更新回调', 'app.grants_updated': '更新可见范围', 'app.attachment_uploaded': '上传附件',
  'settings.updated': '更新系统设置', 'settings.template_updated': '更新申请表模板',
  'oidc.authorize': 'OIDC 授权成功', 'oidc.authorize_denied': 'OIDC 授权被拒绝', 'oidc.signing_key_rotated': '轮换签名密钥', 'oidc.signing_keys_pruned': '清理过期旧公钥',
};

export default function Audit() {
  const [action, setAction] = useState('');
  const [targetType, setTargetType] = useState('');
  const [items, setItems] = useState<any[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');

  const load = useCallback(async () => {
    setLoading(true); setErr('');
    try {
      const p = new URLSearchParams({ pageSize: '100' });
      if (action) p.set('action', action);
      if (targetType) p.set('targetType', targetType);
      const r = await api('/audit-logs?' + p.toString());
      setItems(r.items); setTotal(r.page.total);
    } catch (e: any) { setErr(e.message); } finally { setLoading(false); }
  }, [action, targetType]);

  useEffect(() => { const t = setTimeout(load, 250); return () => clearTimeout(t); }, [load]);

  return (
    <div>
      <div className="page-head"><div><h1>审计日志</h1><p className="muted">只追加、不可修改；记录操作人、时间、对象、变更摘要、IP 与 trace_id。共 {total} 条。</p></div></div>
      {err && <div className="alert alert-error">{err}</div>}
      <div className="toolbar">
        <select value={action} onChange={(e) => setAction(e.target.value)}>
          <option value="">全部动作</option>
          {Object.keys(ACTION_HINTS).map((k) => <option key={k} value={k}>{ACTION_HINTS[k]}（{k}）</option>)}
        </select>
        <select value={targetType} onChange={(e) => setTargetType(e.target.value)}>
          <option value="">全部对象类型</option>
          <option value="application">应用</option><option value="user">用户</option><option value="department">部门</option><option value="class_group">班级</option><option value="settings">设置</option><option value="session">会话</option>
        </select>
      </div>
      {loading ? <div className="loading">加载中…</div> : (
        <div className="table-wrap">
          <table className="table table-sm">
            <thead><tr><th>时间</th><th>操作人</th><th>动作</th><th>对象</th><th>详情</th><th>IP</th><th>Trace</th></tr></thead>
            <tbody>
              {items.map((l) => (
                <tr key={l.id}>
                  <td className="small nowrap">{fmtTime(l.ts)}</td>
                  <td className="small">{l.actorType === 'system' ? '系统' : l.actorType === 'anonymous' ? '匿名' : (l.actorId || '—').slice(0, 8)}</td>
                  <td className="small"><span className="audit-action">{ACTION_HINTS[l.action] || l.action}</span><div className="muted mono" style={{ fontSize: 11 }}>{l.action}</div></td>
                  <td className="small">{l.targetType || '—'}{l.targetId ? <div className="muted mono" style={{ fontSize: 11 }}>{l.targetId.slice(0, 18)}</div> : null}</td>
                  <td className="small" style={{ maxWidth: 260 }}><code className="detail-json">{JSON.stringify(l.detail)}</code></td>
                  <td className="small muted">{l.ip || '—'}</td>
                  <td className="small mono muted">{l.traceId ? l.traceId.slice(0, 8) : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
