import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, downloadFile, fmtTime } from '../api';
import { FileButton, useUI } from '../ui';

const INT_KEYS = ['listed.default_days', 'attachment.max_size_mb', 'attachment.max_count', 'login.fail_threshold', 'login.lock_minutes'];
const BOOL_KEYS = ['attachment.required.new', 'attachment.required.renew', 'attachment.required.change', 'attachment.required.to_sso'];

export default function Settings() {
  const { toast, confirm, prompt } = useUI();
  const [s, setS] = useState<Record<string, any>>({});
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');
  const [tplVersion, setTplVersion] = useState('');
  const [keys, setKeys] = useState<any[]>([]);
  const [busy, setBusy] = useState(false);

  const loadKeys = () => api('/admin/oidc/keys').then((r) => setKeys(r.items || [])).catch(() => {});

  useEffect(() => {
    api('/settings').then((v) => {
      setS(v);
      setTplVersion(v['template.version'] || '1.0');
    }).catch((e) => setErr(e.message)).finally(() => setLoading(false));
    loadKeys();
  }, []);

  const rotateKey = async () => {
    const ok = await confirm({
      title: '轮换 OIDC 签名密钥',
      message: '将生成新的签名密钥并立即用于签发新令牌；旧公钥仍保留在 JWKS 中，存量令牌在有效期内可继续验签。',
      confirmText: '轮换密钥',
    });
    if (!ok) return;
    try {
      const r = await api('/admin/oidc/keys/rotate', { method: 'POST', body: {} });
      setKeys(r.items || []);
      toast(`已生成新签名密钥 ${r.kid}，旧密钥转入验证期。`, 'success');
    } catch (e: any) { toast(e.message || '轮换失败', 'error'); }
  };

  const pruneKeys = async () => {
    const d = await prompt({
      title: '清理过期旧公钥',
      message: '将停用早于指定天数前轮换的旧公钥，停用后不再发布在 JWKS 中，使用这些公钥验签的存量令牌将失效。',
      label: '保留最近多少天内轮换的旧公钥（天）',
      defaultValue: '30',
      inputType: 'number',
      confirmText: '清理',
      validate: (v) => {
        if (!/^\d+$/.test(v)) return '请输入不小于 0 的整数天数';
        return null;
      },
    });
    if (d === null) return;
    try {
      const r = await api('/admin/oidc/keys/prune', { method: 'POST', body: { graceDays: Number(d) } });
      setKeys(r.items || []);
      toast(`已停用 ${r.removed} 个过期旧公钥。`, 'success');
    } catch (e: any) { toast(e.message || '清理失败', 'error'); }
  };

  const save = async () => {
    setBusy(true);
    const body: Record<string, any> = {};
    body['site.name'] = s['site.name'] || '';
    body['site.logo'] = s['site.logo'] || '';
    for (const k of INT_KEYS) body[k] = Number(s[k]);
    for (const k of BOOL_KEYS) body[k] = !!s[k];
    body['attachment.prompt'] = s['attachment.prompt'] || '';
    body['template.version'] = tplVersion;
    try {
      const v = await api('/settings', { method: 'PATCH', body });
      setS(v);
      toast('设置已保存并写入审计日志。', 'success');
    } catch (e: any) { toast(e.message || '保存失败', 'error'); } finally { setBusy(false); }
  };

  const uploadTemplate = async (f: File) => {
    const fd = new FormData();
    fd.append('file', f);
    fd.append('version', tplVersion || '1.0');
    try {
      await api('/settings/template', { form: fd });
      toast(`模板已更新为 v${tplVersion || '1.0'}。`, 'success');
    } catch (e: any) { toast(e.message || '模板上传失败', 'error'); }
  };

  if (loading) return <div className="loading">加载中…</div>;

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>系统设置</h1>
          <p className="muted">站点信息、仅登记有效期、附件策略、登录保护与申请表模板。变更均写入审计日志。</p>
        </div>
        <div className="detail-actions">
          <Link className="btn" to="/help/admin-guide">管理员手册</Link>
          <button className="btn btn-primary" disabled={busy} onClick={save}>{busy ? '保存中…' : '保存设置'}</button>
        </div>
      </div>
      {err && <div className="alert alert-error">{err}</div>}

      <div className="split">
        <section className="card form">
          <h2>基础与仅登记</h2>
          <label>站点名称<input value={s['site.name'] || ''} onChange={(e) => setS({ ...s, 'site.name': e.target.value })} /></label>
          <label>Logo 地址（可选）<input value={s['site.logo'] || ''} onChange={(e) => setS({ ...s, 'site.logo': e.target.value })} placeholder="留空显示默认标识" /></label>
          <label>仅登记默认有效期（天）
            <input type="number" min={1} max={365} value={s['listed.default_days'] ?? 90} onChange={(e) => setS({ ...s, 'listed.default_days': e.target.value })} />
            <span className="hint">审核通过时写入到期时间，管理员审核时可单独调整。</span>
          </label>
          <h2>登录保护</h2>
          <div className="form-grid">
            <label>失败锁定阈值（次）<input type="number" min={3} max={20} value={s['login.fail_threshold'] ?? 5} onChange={(e) => setS({ ...s, 'login.fail_threshold': e.target.value })} /></label>
            <label>锁定时长（分钟）<input type="number" min={1} max={120} value={s['login.lock_minutes'] ?? 10} onChange={(e) => setS({ ...s, 'login.lock_minutes': e.target.value })} /></label>
          </div>
          <p className="hint" style={{ marginTop: -6 }}>登录锁定阈值与时长目前由服务启动时读取的默认值生效，修改后将在后续版本支持热更新。</p>
        </section>

        <section className="card form">
          <h2>申请凭据附件</h2>
          <div className="form-grid">
            <label>单文件大小上限（MB）<input type="number" min={1} max={50} value={s['attachment.max_size_mb'] ?? 10} onChange={(e) => setS({ ...s, 'attachment.max_size_mb': e.target.value })} /></label>
            <label>待提交附件数量上限<input type="number" min={1} max={20} value={s['attachment.max_count'] ?? 5} onChange={(e) => setS({ ...s, 'attachment.max_count': e.target.value })} /></label>
          </div>
          <div>
            <span className="label">附件必填开关（按申请类型分别设置，默认关闭）</span>
            <div className="role-checks">
              {[['new', '新申请'], ['renew', '续期'], ['change', '变更'], ['to_sso', '转 SSO']].map(([k, label]) => (
                <label className="checkbox" key={k}>
                  <input type="checkbox" checked={!!s['attachment.required.' + k]} onChange={(e) => setS({ ...s, ['attachment.required.' + k]: e.target.checked })} /> {label}
                </label>
              ))}
            </div>
            <span className="hint">开启后，对应类型的申请在未上传附件时不能提交，并显示下方提示文案；建议流程稳定后再逐项开启。</span>
          </div>
          <label>未上传附件时的提示文案
            <textarea rows={2} value={s['attachment.prompt'] || ''} onChange={(e) => setS({ ...s, 'attachment.prompt': e.target.value })} />
          </label>
          <h2>申请表模板</h2>
          <label>模板版本号<input value={tplVersion} onChange={(e) => setTplVersion(e.target.value)} /></label>
          <div className="action-row">
            <a className="btn btn-sm" href="#" onClick={(e) => { e.preventDefault(); downloadFile('/settings/template'); }}>下载当前模板（v{s['template.version'] || '1.0'}）</a>
            <FileButton accept=".docx" onFile={uploadTemplate}>上传新版模板（.docx）</FileButton>
          </div>
          <p className="hint" style={{ marginTop: -6 }}>上传前请先填写版本号。新申请记录会保存提交时的模板版本。</p>
        </section>
      </div>

      <section className="card">
        <h2>OIDC 签名密钥</h2>
        <p className="muted small">签发 ID Token 使用 RS256 非对称密钥；公钥发布在 <span className="mono">/.well-known/openid-configuration</span> 指向的 <span className="mono">jwks_uri</span>。轮换后新密钥立即生效，旧公钥保留一段时间供各应用验签存量令牌，验证期结束后可清理停用。</p>
        <div className="action-row">
          <button className="btn" onClick={rotateKey}>轮换签名密钥</button>
          <button className="btn btn-sm" onClick={pruneKeys}>清理过期旧公钥</button>
        </div>
        <div className="table-wrap" style={{ marginTop: 14 }}>
          <table className="table table-sm">
            <thead><tr><th>KID</th><th>算法</th><th>状态</th><th>创建时间</th><th>停止签发于</th></tr></thead>
            <tbody>
              {keys.map((k) => (
                <tr key={k.kid}>
                  <td className="mono">{k.kid}</td>
                  <td>{k.alg}</td>
                  <td>
                    {k.current ? <span className="badge badge-green">当前签名密钥</span> : k.retiredAt ? <span className="badge badge-amber">已轮换 · 仅验证</span> : <span className="badge badge-gray">备用</span>}
                  </td>
                  <td className="muted small">{fmtTime(k.createdAt)}</td>
                  <td className="muted small">{fmtTime(k.retiredAt)}</td>
                </tr>
              ))}
              {keys.length === 0 && <tr><td colSpan={5} className="muted">暂无密钥信息</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
