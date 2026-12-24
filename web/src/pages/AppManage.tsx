import React, { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api, downloadFile, AUTH_MODE_LABEL, STATUS_LABEL, fmtTime } from '../api';
import { FileButton, useUI } from '../ui';

function lines(s: string): string[] {
  return s.split(/\n+/).map((x) => x.trim()).filter(Boolean);
}

export default function AppManage() {
  const { id } = useParams();
  const { toast, confirm } = useUI();
  const [app, setApp] = useState<any>(null);
  const [atts, setAtts] = useState<any[]>([]);
  const [loadErr, setLoadErr] = useState('');
  const [panel, setPanel] = useState<'none' | 'new' | 'to_sso'>('none');
  const [ack, setAck] = useState(false);
  const [redirectText, setRedirectText] = useState('');
  const [logoutText, setLogoutText] = useState('');
  const [secret, setSecret] = useState<{ clientId: string; clientSecret: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [credInfo, setCredInfo] = useState<{ clientId: string; redirectUris: string[] } | null>(null);

  const load = useCallback(async () => {
    try {
      const r = await api(`/apps/${id}`);
      setApp(r.app);
      if (!redirectText && r.app.redirectUris?.length) setRedirectText(r.app.redirectUris.join('\n'));
      const a = await api(`/apps/${id}/attachments`);
      setAtts(a.items);
      try {
        const c = await api(`/apps/${id}/credentials`);
        setCredInfo(c);
        if (r.app.redirectUris?.length && !redirectText) setRedirectText(r.app.redirectUris.join('\n'));
      } catch { /* 仅登记应用没有客户端凭证 */ }
    } catch (e: any) { setLoadErr(e.message); }
  }, [id]);

  useEffect(() => { load(); }, [load]);

  const run = async (fn: () => Promise<any>, okMsg: string) => {
    setBusy(true);
    try {
      const res = await fn();
      if (okMsg) toast(okMsg, 'success');
      await load();
      return res;
    } catch (e: any) {
      toast(e.message || '操作失败', 'error');
      return undefined;
    } finally { setBusy(false); }
  };

  if (loadErr && !app) return <div className="empty-state"><h3>无法访问</h3><p>{loadErr}</p></div>;
  if (!app) return <div className="loading">加载中…</div>;

  const submit = (actionType: string, extra: any = {}) =>
    run(() => api(`/apps/${id}/submit`, { body: { actionType, ...extra } }), '已提交审核，请等待管理员处理。');

  const doSubmitNew = async () => {
    if (app.authMode === 'listed') {
      const res = await submit('new', { listedAcknowledged: ack });
      if (res !== undefined) setPanel('none');
    } else {
      const res = await submit('new', { redirectUris: lines(redirectText), logoutUris: lines(logoutText) });
      if (res !== undefined) setPanel('none');
    }
  };

  const doToSso = async () => {
    const res = await submit('to_sso', { redirectUris: lines(redirectText), logoutUris: lines(logoutText) });
    if (res !== undefined) setPanel('none');
  };

  const uploadFile = async (f: File) => {
    const fd = new FormData();
    fd.append('file', f);
    await run(() => api(`/apps/${id}/attachments`, { form: fd }), '附件已上传。');
  };

  const resetCred = async () => {
    const ok = await confirm({
      title: '重置 Client Secret',
      message: '重置后旧密钥立即失效，仍在使用旧密钥的应用将无法刷新令牌，需要更新配置。',
      confirmText: '重置密钥',
      danger: true,
    });
    if (!ok) return;
    await run(async () => {
      const res = await api(`/apps/${id}/credentials/reset`, { method: 'POST', body: {} });
      setSecret(res);
      return res;
    }, '密钥已重置，请立即复制保存（仅显示一次）。');
  };

  const saveCallbacks = () => run(async () => {
    await api(`/apps/${id}/callbacks`, { method: 'PUT', body: { redirectUris: lines(redirectText), logoutUris: lines(logoutText) } });
  }, '回调地址已保存。');

  const editable = app.status === 'draft' || app.status === 'rejected';
  const isListed = app.authMode === 'listed';

  return (
    <div>
      <div className="crumbs"><Link to="/my-apps">我的应用</Link> / {app.name}</div>
      <div className="page-head">
        <div>
          <h1>{app.name} <span className="muted small">/{app.slug}</span></h1>
          <div className="app-tags" style={{ marginTop: 8 }}>
            <span className={`badge badge-${app.authMode === 'sso' ? 'green' : 'amber'}`}>{AUTH_MODE_LABEL[app.authMode]}</span>
            <span className="chip">{STATUS_LABEL[app.status] || app.status}</span>
            {app.listedExpiresAt && <span className="chip">有效期至 {fmtTime(app.listedExpiresAt)}（剩余 {app.remainingDays} 天）</span>}
            {app.pendingReviewId && <span className="badge badge-blue">审核中</span>}
          </div>
        </div>
        <div className="detail-actions">
          {editable && <Link className="btn" to={`/my-apps/${id}/edit`}>编辑信息</Link>}
          <Link className="btn" to={`/apps/${id}`}>查看看板详情</Link>
          <Link className="btn" to="/help/app-owner-guide">负责人指引</Link>
        </div>
      </div>

      {app.status === 'rejected' && <div className="alert alert-warn">申请已被驳回：请根据审核意见修改后重新提交。</div>}
      {app.status === 'expired' && <div className="alert alert-warn">临时入口已过期并已从看板下线。请申请续期或升级为 SSO 接入。</div>}
      {app.status === 'pending' && <div className="alert alert-info">申请已提交，等待管理员审核。审核结果会在此页更新。</div>}
      {app.pendingReviewId && app.status !== 'pending' && <div className="alert alert-info">已有申请正在审核中（续期 / 升级 SSO / 变更），请等待管理员处理。</div>}

      <div className="split">
        <div className="stack">
          <section className="card">
            <h2>下一步操作</h2>
            {editable && (
              <div className="action-block">
                <div className="action-row">
                  <button className="btn btn-primary" disabled={busy} onClick={() => { setAck(false); setPanel(panel === 'new' ? 'none' : 'new'); }}>
                    提交审核（{isListed ? '仅登记' : 'SSO'}）
                  </button>
                </div>
                <p className="hint">提交后状态变为待审核，由信息部门管理员审核。</p>
              </div>
            )}
            {isListed && (app.status === 'published' || app.status === 'expired') && !app.pendingReviewId && (
              <div className="action-block">
                <div className="action-row">
                  <button className="btn btn-primary" disabled={busy} onClick={() => submit('renew')}>申请续期</button>
                  <button className="btn" disabled={busy} onClick={() => setPanel(panel === 'to_sso' ? 'none' : 'to_sso')}>升级为 SSO</button>
                  <Link className="btn" to={`/my-apps/${id}/change`}>申请变更</Link>
                </div>
                <p className="hint">续期需重新审核；升级为 SSO 后不再受临时有效期限制，一次改造长期有效。</p>
              </div>
            )}
            {!isListed && (app.status === 'published' || app.status === 'maintenance') && !app.pendingReviewId && (
              <div className="action-block">
                <div className="action-row">
                  <Link className="btn" to={`/my-apps/${id}/change`}>申请变更</Link>
                </div>
                <p className="hint">修改名称、入口 URL、简介、部门等信息需提交变更审核。</p>
              </div>
            )}
            {app.status === 'maintenance' && <p className="muted">应用处于维护中，由管理员恢复上线。</p>}
            {app.status === 'offline' && <p className="muted">应用已下线，如需恢复请联系管理员。</p>}
            {app.status === 'archived' && <p className="muted">应用已归档，不可再操作。</p>}
            {app.status === 'published' && !isListed && <p className="muted">SSO 应用已发布。如需更新回调地址，请在右侧「凭证与回调」中修改。</p>}

            {panel === 'new' && isListed && (
              <div className="panel">
                <h3>仅登记 · 临时入口说明</h3>
                <ul className="notice-list">
                  <li>仅登记只提供跳转入口：用户进入后仍需在应用内单独登录，平台无法代管其账号。</li>
                  <li>临时入口默认有效期 90 天（管理员审核时可调整），到期后强制下线并从看板隐藏，再次使用需重新申请审核。</li>
                  <li>用户被禁用时，平台无法联动应用内的登录态。</li>
                  <li>推荐改造成 OIDC / SSO 接入，一次改造长期有效，后续不再需要续期。</li>
                </ul>
                <p style={{ margin: 0 }}>
                  <a className="link" href="#" onClick={(e) => { e.preventDefault(); downloadFile('/settings/template'); }}>下载《VibeAtrium 应用接入申请表》模板</a>
                  <span className="muted"> · </span>
                  <Link className="link" to={`/apps/${id}`}>查看接入说明</Link>
                </p>
                <label className="checkbox"><input type="checkbox" checked={ack} onChange={(e) => setAck(e.target.checked)} /> 我已知悉以上说明，仍以「仅登记」方式提交</label>
                <div className="form-actions">
                  <button className="btn btn-primary" disabled={!ack || busy} onClick={doSubmitNew}>知悉并提交</button>
                  <button className="btn" onClick={() => setPanel('none')}>取消</button>
                </div>
              </div>
            )}
            {panel === 'new' && !isListed && (
              <div className="panel">
                <h3>SSO 接入 · 回调地址</h3>
                <p className="muted small" style={{ margin: 0 }}>回调地址必须与应用实际使用的地址完全一致；接入方式与示例见 <Link className="link" to="/help/integration-guide">应用接入指引</Link>。</p>
                <label>登录回调地址（每行一个，必须与白名单完全一致）
                  <textarea rows={3} value={redirectText} onChange={(e) => setRedirectText(e.target.value)} placeholder="https://app.example.edu.cn/oauth2/callback" />
                </label>
                <label>登出回调地址（可选，每行一个）
                  <textarea rows={2} value={logoutText} onChange={(e) => setLogoutText(e.target.value)} />
                </label>
                <div className="form-actions">
                  <button className="btn btn-primary" disabled={busy} onClick={doSubmitNew}>提交审核</button>
                  <button className="btn" onClick={() => setPanel('none')}>取消</button>
                </div>
              </div>
            )}
            {panel === 'to_sso' && (
              <div className="panel">
                <h3>升级为 SSO 接入</h3>
                <p className="muted small" style={{ margin: 0 }}>审核通过后将生成客户端凭证并取消临时有效期；应用需按 OIDC 规范完成接入改造，详见 <Link className="link" to="/help/integration-guide">应用接入与开发指引</Link>。</p>
                <label>登录回调地址（每行一个）
                  <textarea rows={3} value={redirectText} onChange={(e) => setRedirectText(e.target.value)} placeholder="https://app.example.edu.cn/oauth2/callback" />
                </label>
                <label>登出回调地址（可选，每行一个）
                  <textarea rows={2} value={logoutText} onChange={(e) => setLogoutText(e.target.value)} />
                </label>
                <div className="form-actions">
                  <button className="btn btn-primary" disabled={busy} onClick={doToSso}>提交升级申请</button>
                  <button className="btn" onClick={() => setPanel('none')}>取消</button>
                </div>
              </div>
            )}
          </section>

          <section className="card">
            <h2>申请凭据附件</h2>
            <p className="muted small">上传完成线下两级会签并签字盖章的《应用接入申请表》扫描件（PDF / JPG / PNG；数量与大小上限以系统设置为准，默认最多 5 个、单文件 10MB）。</p>
            <div className="action-row">
              <a className="btn btn-sm" href="#" onClick={(e) => { e.preventDefault(); downloadFile('/settings/template'); }}>下载申请表模板</a>
              <FileButton
                accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png"
                disabled={busy}
                onFile={uploadFile}
              >
                上传附件
              </FileButton>
            </div>
            {atts.length === 0 ? <p className="muted" style={{ marginTop: 10, marginBottom: 0 }}>暂无附件</p> : (
              <ul className="file-list">
                {atts.map((f) => (
                  <li key={f.id}>
                    <a className="link" href="#" onClick={(e) => { e.preventDefault(); downloadFile(`/attachments/${f.id}/download`); }}>{f.fileName}</a>
                    <span className="muted small">{(f.sizeBytes / 1024).toFixed(1)} KB · {fmtTime(f.createdAt)}{f.reviewId ? ' · 已随申请提交' : ' · 待提交'}</span>
                    {!f.reviewId && <button className="btn btn-ghost btn-sm" disabled={busy} onClick={() => run(() => api(`/apps/${id}/attachments/${f.id}`, { method: 'DELETE' }), '附件已删除。')}>删除</button>}
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>

        <div className="stack">
          <section className="card">
            <h2>应用信息</h2>
            <dl className="info-list">
              <div><dt>归属部门</dt><dd>{app.deptName}</dd></div>
              <div><dt>入口 URL</dt><dd className="break">{app.entryUrl}</dd></div>
              <div><dt>分类 / 标签</dt><dd>{[app.category, ...(app.tags || [])].filter(Boolean).join(' · ') || '—'}</dd></div>
              <div><dt>负责人</dt><dd>{app.owners?.map((o: any) => o.displayName).join('、')}</dd></div>
              <div><dt>创建时间</dt><dd>{fmtTime(app.createdAt)}</dd></div>
            </dl>
          </section>

          {!isListed && (
            <section className="card">
              <h2>凭证与回调 <Link className="link small" to="/help/integration-guide" style={{ fontWeight: 500, marginLeft: 6 }}>接入与开发指引</Link></h2>
              <dl className="info-list">
                <div><dt>Client ID</dt><dd className="mono">{credInfo?.clientId || app.clientId || '审核通过后生成'}</dd></div>
                <div><dt>Issuer</dt><dd className="mono">{location.origin}</dd></div>
              </dl>
              {secret && (
                <div className="alert alert-warn" style={{ marginTop: 12 }}>
                  <strong>请立即保存 Client Secret（仅显示一次）：</strong>
                  <div className="mono break">{secret.clientSecret}</div>
                  <div className="small">Client ID: {secret.clientId}</div>
                </div>
              )}
              <label>登录回调地址（每行一个）
                <textarea rows={3} value={redirectText} onChange={(e) => setRedirectText(e.target.value)} />
                <span className="hint">必须与应用实际回调地址完全一致（协议、域名、端口、路径、末尾斜杠）；保存后立即生效并写入审计，审核中的变更申请不含回调地址。</span>
              </label>
              <label>登出回调地址（可选，每行一个）
                <textarea rows={2} value={logoutText} onChange={(e) => setLogoutText(e.target.value)} />
                <span className="hint">仅在调用 /oauth2/logout 时需要；未登记的地址不会被跳转。</span>
              </label>
              <div className="form-actions">
                <button className="btn" disabled={busy} onClick={saveCallbacks}>保存回调地址</button>
                <button className="btn btn-danger-ghost" disabled={busy} onClick={resetCred}>重置 Client Secret</button>
              </div>
            </section>
          )}
        </div>
      </div>
    </div>
  );
}
