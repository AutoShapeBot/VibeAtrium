import React, { useEffect, useState } from 'react';
import { api, downloadFile } from '../api';

const INT_KEYS = ['listed.default_days', 'attachment.max_size_mb', 'attachment.max_count', 'login.fail_threshold', 'login.lock_minutes'];
const BOOL_KEYS = ['attachment.required.new', 'attachment.required.renew', 'attachment.required.change', 'attachment.required.to_sso'];

export default function Settings() {
  const [s, setS] = useState<Record<string, any>>({});
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');
  const [msg, setMsg] = useState('');
  const [tplVersion, setTplVersion] = useState('');

  useEffect(() => {
    api('/settings').then((v) => {
      setS(v);
      setTplVersion(v['template.version'] || '1.0');
    }).catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, []);

  const save = async () => {
    setErr(''); setMsg('');
    const body: Record<string, any> = {};
    body['site.name'] = s['site.name'] || '';
    body['site.logo'] = s['site.logo'] || '';
    for (const k of INT_KEYS) body[k] = Number(s[k]);
    for (const k of BOOL_KEYS) body[k] = !!s[k];
    body['attachment.prompt'] = s['attachment.prompt'] || '';
    body['template.version'] = tplVersion;
    try {
      const v = await api('/settings', { method: 'PATCH', body });
      setS(v); setMsg('设置已保存并写入审计日志。');
    } catch (e: any) { setErr(e.message); }
  };

  const uploadTemplate = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    if (!f) return;
    const fd = new FormData();
    fd.append('file', f);
    fd.append('version', tplVersion || '1.0');
    setErr(''); setMsg('');
    try {
      await api('/settings/template', { form: fd });
      setMsg(`模板已更新为 v${tplVersion}。`);
    } catch (e: any) { setErr(e.message); }
    e.target.value = '';
  };

  if (loading) return <div className="loading">加载中…</div>;

  return (
    <div>
      <div className="page-head"><div><h1>系统设置</h1><p className="muted">站点信息、仅登记有效期、附件策略、登录保护与申请表模板。变更均写入审计日志。</p></div></div>
      {err && <div className="alert alert-error">{err}</div>}
      {msg && <div className="alert alert-ok">{msg}</div>}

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
          <p className="hint">登录锁定阈值与时长目前由服务启动时读取的默认值生效，修改后将在后续版本支持热更新。</p>
        </section>

        <section className="card form">
          <h2>申请凭据附件</h2>
          <div className="form-grid">
            <label>单文件大小上限（MB）<input type="number" min={1} max={50} value={s['attachment.max_size_mb'] ?? 10} onChange={(e) => setS({ ...s, 'attachment.max_size_mb': e.target.value })} /></label>
            <label>待提交附件数量上限<input type="number" min={1} max={20} value={s['attachment.max_count'] ?? 5} onChange={(e) => setS({ ...s, 'attachment.max_count': e.target.value })} /></label>
          </div>
          <span className="label">附件必填开关（按申请类型分别设置，默认关闭）</span>
          <div className="role-checks">
            {[['new', '新申请'], ['renew', '续期'], ['change', '变更'], ['to_sso', '转 SSO']].map(([k, label]) => (
              <label className="checkbox" key={k}>
                <input type="checkbox" checked={!!s['attachment.required.' + k]} onChange={(e) => setS({ ...s, ['attachment.required.' + k]: e.target.checked })} /> {label}
              </label>
            ))}
          </div>
          <label>未上传附件时的提示文案
            <textarea rows={2} value={s['attachment.prompt'] || ''} onChange={(e) => setS({ ...s, 'attachment.prompt': e.target.value })} />
          </label>
          <h2>申请表模板</h2>
          <div className="action-row">
            <a className="btn btn-sm" href="#" onClick={(e) => { e.preventDefault(); downloadFile('/settings/template'); }}>下载当前模板（v{s['template.version'] || '1.0'}）</a>
          </div>
          <label>模板版本号<input value={tplVersion} onChange={(e) => setTplVersion(e.target.value)} /></label>
          <label className="btn btn-sm" style={{ cursor: 'pointer', alignSelf: 'flex-start' }}>
            上传新版模板（.docx）
            <input type="file" accept=".docx" style={{ display: 'none' }} onChange={uploadTemplate} />
          </label>
          <p className="hint">上传前请先填写版本号。新申请记录会保存提交时的模板版本。</p>
          <div className="form-actions"><button className="btn btn-primary" onClick={save}>保存设置</button></div>
        </section>
      </div>
    </div>
  );
}
