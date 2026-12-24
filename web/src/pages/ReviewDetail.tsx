import React, { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api, downloadFile, AUTH_MODE_LABEL, STATUS_LABEL, fmtTime } from '../api';
import { useAuth } from '../auth';
import { useUI } from '../ui';

const ACTION_LABEL: Record<string, string> = { new: '新申请', renew: '续期', change: '变更', to_sso: '升级 SSO' };
const R_STATUS: Record<string, string> = { pending: '待审核', approved: '已通过', rejected: '已驳回' };

export default function ReviewDetail() {
  const { id } = useParams();
  const { me } = useAuth();
  const { toast, confirm } = useUI();
  const [rv, setRv] = useState<any>(null);
  const [err, setErr] = useState('');
  const [comment, setComment] = useState('');
  const [expires, setExpires] = useState('');
  const [busy, setBusy] = useState(false);
  const [cred, setCred] = useState<{ clientId: string; clientSecret: string } | null>(null);

  const load = useCallback(() => api(`/admin/reviews/${id}`).then(setRv).catch((e) => setErr(e.message)), [id]);
  useEffect(() => { load(); }, [load]);

  if (err && !rv) return <div className="empty-state"><h3>无法查看</h3><p>{err}</p></div>;
  if (!rv) return <div className="loading">加载中…</div>;

  const snap = typeof rv.snapshot === 'string' ? JSON.parse(rv.snapshot) : (rv.snapshot || {});
  const app = snap.app || {};
  const diffs: { field: string; label: string; old: string; new: string }[] = snap.diffs || [];
  const isListedAction = (rv.actionType === 'new' && app.authMode === 'listed') || rv.actionType === 'renew';
  const canDecide = me?.isAdmin && rv.status === 'pending';

  const decide = async (decision: 'approve' | 'reject') => {
    setErr('');
    if (decision === 'approve') {
      const generatesCred = (rv.actionType === 'new' && app.authMode === 'sso') || rv.actionType === 'to_sso';
      const ok = await confirm({
        title: '通过本次申请',
        message: `确认通过「${rv.appName}」的${ACTION_LABEL[rv.actionType] || rv.actionType}申请？`
          + (generatesCred ? '通过后将生成应用客户端凭证，密钥仅显示一次。' : '通过后应用状态将立即更新。'),
        confirmText: '通过申请',
      });
      if (!ok) return;
    }
    setBusy(true);
    try {
      const body: any = { decision, comment };
      if (decision === 'approve' && isListedAction && expires) {
        body.listedExpiresAt = new Date(expires + 'T23:59:59').toISOString();
      }
      const res = await api(`/admin/reviews/${id}/decision`, { body });
      if (res.clientSecret) setCred({ clientId: res.clientId, clientSecret: res.clientSecret });
      toast(decision === 'approve' ? '已通过，应用状态已更新。' : '已驳回，申请人可修改后重新提交。', 'success');
      await load();
    } catch (e: any) {
      toast(e.message || '操作失败', 'error');
    } finally { setBusy(false); }
  };

  return (
    <div>
      <div className="crumbs"><Link to="/admin/reviews">申请审核</Link> / {rv.appName}</div>
      <div className="page-head">
        <div>
          <h1>{rv.appName} <span className="muted small">/{rv.appSlug}</span></h1>
          <div className="app-tags" style={{ marginTop: 8 }}>
            <span className="badge badge-blue">{ACTION_LABEL[rv.actionType] || rv.actionType}</span>
            <span className={`badge badge-${rv.status === 'pending' ? 'blue' : rv.status === 'approved' ? 'green' : 'red'}`}>{R_STATUS[rv.status]}</span>
            <span className="chip">{AUTH_MODE_LABEL[app.authMode] || app.authMode}</span>
            <span className="chip">模板版本 v{rv.templateVersion || '1.0'}</span>
          </div>
        </div>
        <div className="detail-actions">
          {me?.isAdmin && <Link className="btn" to="/help/admin-guide">管理员手册</Link>}
          <Link className="btn" to="/admin/apps">应用管理</Link>
        </div>
      </div>

      {err && <div className="alert alert-error">{err}</div>}
      {cred && (
        <div className="alert alert-warn">
          <strong>客户端凭证已生成（密钥仅显示一次，请转交负责人妥善保存）：</strong>
          <div className="mono">Client ID: {cred.clientId}</div>
          <div className="mono break">Client Secret: {cred.clientSecret}</div>
        </div>
      )}

      <div className="split">
        <div className="stack">
          <section className="card">
            <h2>申请快照</h2>
            {rv.actionType === 'change' && diffs.length > 0 && (
              <>
                <h4>本次变更内容（{diffs.length} 项）</h4>
                <div className="table-wrap">
                  <table className="table table-sm">
                    <thead><tr><th>字段</th><th>变更前</th><th>变更后</th></tr></thead>
                    <tbody>
                      {diffs.map((d) => (
                        <tr key={d.field}>
                          <td>{d.label}</td>
                          <td className="break">{d.old}</td>
                          <td className="break"><strong>{d.new}</strong></td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </>
            )}
            <dl className="info-list">
              <div><dt>应用名称</dt><dd>{app.name}</dd></div>
              <div><dt>简介</dt><dd>{app.summary || '—'}</dd></div>
              <div><dt>归属部门</dt><dd>{app.deptName || '—'}</dd></div>
              <div><dt>入口 URL</dt><dd className="break">{app.entryUrl}</dd></div>
              <div><dt>接入方式</dt><dd>{AUTH_MODE_LABEL[app.authMode] || app.authMode}</dd></div>
              <div><dt>分类 / 标签</dt><dd>{[app.category, ...(app.tags || [])].filter(Boolean).join(' · ') || '—'}</dd></div>
              <div><dt>负责人</dt><dd>{(app.owners || []).map((o: any) => `${o.displayName}（${o.username}）`).join('、') || '—'}</dd></div>
              <div><dt>环境</dt><dd>{app.environment === 'test' ? '测试' : '生产'}</dd></div>
              <div><dt>详细说明</dt><dd className="pre">{app.description || '—'}</dd></div>
              {app.authMode === 'listed' && rv.actionType === 'new' && (
                <div><dt>仅登记知悉</dt><dd>{snap.listedAcknowledged ? '申请人已勾选知悉临时出口说明' : '未勾选'}</dd></div>
              )}
            </dl>
            {((rv.actionType === 'new' && app.authMode === 'sso') || rv.actionType === 'to_sso') && (
              <>
                <h4>SSO 回调地址</h4>
                <ul className="plain-list">
                  {(snap.redirectUris || []).map((u: string) => <li key={u} className="mono break">{u}</li>)}
                  {(snap.logoutUris || []).length > 0 && <li className="muted">登出回调：{(snap.logoutUris || []).join('、')}</li>}
                </ul>
              </>
            )}
            <h4>申请信息</h4>
            <dl className="info-list">
              <div><dt>提交人</dt><dd>{rv.submittedByName}</dd></div>
              <div><dt>提交时间</dt><dd>{fmtTime(rv.submittedAt)}</dd></div>
              {rv.reviewerName && <div><dt>审核人</dt><dd>{rv.reviewerName} · {fmtTime(rv.decidedAt)}</dd></div>}
              {rv.decisionComment && <div><dt>审核意见</dt><dd>{rv.decisionComment}</dd></div>}
            </dl>
          </section>

          <section className="card">
            <h2>凭据附件（{rv.attachments?.length || 0}）</h2>
            {rv.attachments?.length === 0 && <p className="muted">申请人未上传附件。</p>}
            <ul className="file-list">
              {(rv.attachments || []).map((f: any) => (
                <li key={f.id}>
                  <a className="link" href="#" onClick={(e) => { e.preventDefault(); downloadFile(`/attachments/${f.id}/download`); }}>{f.fileName}</a>
                  <span className="muted small">{(f.sizeBytes / 1024).toFixed(1)} KB · 上传于 {fmtTime(f.createdAt)} · {f.uploadedByName}</span>
                </li>
              ))}
            </ul>
          </section>
        </div>

        <div className="stack">
          <section className="card">
            <h2>审核决定</h2>
            {rv.status !== 'pending' ? (
              <p className="muted">该申请已{rv.status === 'approved' ? '通过' : '驳回'}，处理人：{rv.reviewerName || '—'}。</p>
            ) : !me?.isAdmin ? (
              <p className="muted">当前账号为只读（审计员），不能进行审核操作。</p>
            ) : (
              <>
                <label>审核意见（驳回时必填；通过时可填写线下会签等审批依据）
                  <textarea rows={4} value={comment} onChange={(e) => setComment(e.target.value)} placeholder="例如：已收到签字盖章申请表，两级会签齐全" />
                </label>
                {isListedAction && (
                  <label>仅登记有效期至（可选，默认自通过日起按系统设置天数）
                    <input type="date" value={expires} onChange={(e) => setExpires(e.target.value)} />
                  </label>
                )}
                {rv.actionType === 'new' && app.authMode === 'sso' && (
                  <p className="hint">通过后将自动生成应用客户端凭证（Client ID / Secret，密钥仅显示一次）。</p>
                )}
                {rv.actionType === 'to_sso' && <p className="hint">通过后应用接入方式将切换为 SSO，临时有效期取消，并生成客户端凭证。</p>}
                <div className="form-actions">
                  <button className="btn btn-primary" disabled={busy} onClick={() => decide('approve')}>通过</button>
                  <button className="btn btn-danger" disabled={busy || !comment.trim()} onClick={() => decide('reject')}>驳回</button>
                </div>
                {!comment.trim() && <p className="hint">驳回需填写原因，按钮才可用。</p>}
              </>
            )}
          </section>
          <section className="card">
            <h2>当前应用状态</h2>
            <dl className="info-list">
              <div><dt>当前状态</dt><dd>{STATUS_LABEL[app.status] || app.status}</dd></div>
              <div><dt>可见范围</dt><dd>在「应用管理」中查看与调整</dd></div>
            </dl>
          </section>
        </div>
      </div>
    </div>
  );
}
