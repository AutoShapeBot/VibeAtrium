import React, { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api, STATUS_LABEL } from '../api';

export default function AppChange() {
  const { id } = useParams();
  const nav = useNavigate();
  const [depts, setDepts] = useState<any[]>([]);
  const [app, setApp] = useState<any>(null);
  const [form, setForm] = useState<any>({
    name: '', summary: '', icon: '', entryUrl: '', deptId: '',
    category: '', tags: '', environment: 'prod', contact: '', description: '',
  });
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api('/departments').then((r) => setDepts(r.items)).catch(() => {});
    api(`/apps/${id}`).then((r) => {
      const a = r.app;
      setApp(a);
      setForm({
        name: a.name, summary: a.summary || '', icon: a.icon || '', entryUrl: a.entryUrl,
        deptId: a.deptId, category: a.category || '', tags: (a.tags || []).join(','),
        environment: a.environment || 'prod', contact: a.contact || '', description: a.description || '',
      });
    }).catch((e) => setErr(e.message));
  }, [id]);

  const set = (k: string, v: any) => setForm((f: any) => ({ ...f, [k]: v }));
  // 只列出启用部门；若当前归属部门已停用，保留原选项避免被迫改动
  const deptOptions = depts.filter((d) => d.status === 'active' || d.id === form.deptId);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr('');
    setBusy(true);
    try {
      await api(`/apps/${id}/submit`, {
        method: 'POST',
        body: {
          actionType: 'change',
          changes: {
            ...form,
            tags: form.tags.split(/[,，\s]+/).map((t: string) => t.trim()).filter(Boolean),
          },
        },
      });
      nav(`/my-apps/${id}`);
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  };

  if (!app) {
    return (
      <div>
        <div className="crumbs"><Link to="/my-apps">我的应用</Link> / 申请变更</div>
        {err ? <div className="alert alert-error">{err}</div> : <div className="loading">加载中…</div>}
      </div>
    );
  }

  return (
    <div>
      <div className="crumbs"><Link to="/my-apps">我的应用</Link> / <Link to={`/my-apps/${id}`}>{app.name}</Link> / 申请变更</div>
      <div className="page-head">
        <div>
          <h1>申请变更</h1>
          <p className="muted">
            应用当前状态：{STATUS_LABEL[app.status] || app.status}。提交后由管理员审核，通过后新配置生效；审核期间应用保持在线，按原配置展示。
          </p>
        </div>
        <div className="detail-actions">
          <Link className="btn" to="/help/app-owner-guide">负责人指引</Link>
        </div>
      </div>
      {err && <div className="alert alert-error">{err}</div>}
      <div className="alert alert-info">
        需要补充签字盖章的凭据附件时，请先回到 <Link className="link" to={`/my-apps/${id}`}>应用管理页</Link> 上传，再提交本变更申请。接入方式变更（升级 SSO）不在此页办理。
      </div>
      <form className="card form form-grid" onSubmit={submit}>
        <label>应用名称 <span className="req">*</span>
          <input value={form.name} onChange={(e) => set('name', e.target.value)} required />
        </label>
        <label>唯一标识 slug
          <input value={app.slug} disabled />
          <span className="hint">创建后不可修改</span>
        </label>
        <label className="span-2">一句话简介
          <input value={form.summary} onChange={(e) => set('summary', e.target.value)} />
        </label>
        <label>归属部门 / 学院 <span className="req">*</span>
          <select value={form.deptId} onChange={(e) => set('deptId', e.target.value)} required>
            {deptOptions.map((d) => <option key={d.id} value={d.id}>{d.name}{d.status === 'disabled' ? '（已停用）' : ''}</option>)}
          </select>
        </label>
        <label>接入方式
          <input value={app.authMode === 'sso' ? '统一登录（SSO / OIDC）' : '仅登记（临时入口）'} disabled />
          <span className="hint">如需切换接入方式请使用「升级为 SSO」流程</span>
        </label>
        <label className="span-2">访问入口 URL <span className="req">*</span>
          <input value={form.entryUrl} onChange={(e) => set('entryUrl', e.target.value)} required />
        </label>
        <label>分类
          <input value={form.category} onChange={(e) => set('category', e.target.value)} />
        </label>
        <label>标签（逗号分隔）
          <input value={form.tags} onChange={(e) => set('tags', e.target.value)} />
        </label>
        <label>环境
          <select value={form.environment} onChange={(e) => set('environment', e.target.value)}>
            <option value="prod">生产</option><option value="test">测试</option>
          </select>
        </label>
        <label>负责人联系方式
          <input value={form.contact} onChange={(e) => set('contact', e.target.value)} />
        </label>
        <label>图标地址（可选）
          <input value={form.icon} onChange={(e) => set('icon', e.target.value)} />
        </label>
        <label className="span-2">详细说明
          <textarea rows={4} value={form.description} onChange={(e) => set('description', e.target.value)} />
        </label>
        <div className="form-actions span-2">
          <button type="submit" className="btn btn-primary" disabled={busy}>{busy ? '提交中…' : '提交变更申请'}</button>
          <Link className="btn" to={`/my-apps/${id}`}>取消</Link>
        </div>
      </form>
    </div>
  );
}
