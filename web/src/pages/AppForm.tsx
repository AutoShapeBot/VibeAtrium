import React, { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api } from '../api';

export default function AppForm() {
  const { id } = useParams();
  const nav = useNavigate();
  const isEdit = !!id;
  const [depts, setDepts] = useState<any[]>([]);
  const [form, setForm] = useState<any>({
    slug: '', name: '', summary: '', icon: '', entryUrl: '', deptId: '', authMode: 'listed',
    category: '', tags: '', environment: 'prod', contact: '', description: '',
  });
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api('/departments').then((r) => setDepts(r.items)).catch(() => {});
    if (isEdit) {
      api(`/apps/${id}`).then((r) => {
        const a = r.app;
        setForm({
          slug: a.slug, name: a.name, summary: a.summary || '', icon: a.icon || '', entryUrl: a.entryUrl,
          deptId: a.deptId, authMode: a.authMode, category: a.category || '', tags: (a.tags || []).join(','),
          environment: a.environment || 'prod', contact: a.contact || '', description: a.description || '',
        });
      }).catch((e) => setErr(e.message));
    }
  }, [id, isEdit]);

  const set = (k: string, v: any) => setForm((f: any) => ({ ...f, [k]: v }));
  // 选单只列出启用部门；编辑时保留当前已停用部门，避免历史数据被强制改选
  const deptOptions = depts.filter((d) => d.status === 'active' || d.id === form.deptId);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr('');
    setBusy(true);
    const body = {
      ...form,
      icon: form.icon,
      tags: form.tags.split(/[,，\s]+/).map((t: string) => t.trim()).filter(Boolean),
    };
    try {
      if (isEdit) {
        const { slug, ...rest } = body;
        await api(`/apps/${id}`, { method: 'PATCH', body: rest });
        nav(`/my-apps/${id}`);
      } else {
        const app = await api('/apps', { method: 'POST', body });
        nav(`/my-apps/${app.id}`);
      }
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="crumbs"><Link to="/my-apps">我的应用</Link> / {isEdit ? '编辑应用' : '新建应用申请'}</div>
      <div className="page-head">
        <div>
          <h1>{isEdit ? '编辑应用信息' : '新建应用申请'}</h1>
          <p className="muted">填写应用元数据并保存草稿；之后在应用管理页上传凭据附件并提交审核。</p>
        </div>
        <Link className="btn" to="/help/app-owner-guide">应用负责人指引</Link>
      </div>
      {err && <div className="alert alert-error">{err}</div>}
      <form className="card form form-grid" onSubmit={submit}>
        <label>应用名称 <span className="req">*</span>
          <input value={form.name} onChange={(e) => set('name', e.target.value)} required placeholder="如：课程展示页" />
        </label>
        <label>唯一标识 slug <span className="req">*</span>
          <input value={form.slug} onChange={(e) => set('slug', e.target.value)} required disabled={isEdit} pattern="[a-z0-9][a-z0-9-]{1,40}" placeholder="如：course-showcase" />
          <span className="hint">小写字母、数字、中划线，创建后不可修改</span>
        </label>
        <label className="span-2">一句话简介
          <input value={form.summary} onChange={(e) => set('summary', e.target.value)} placeholder="看板卡片上展示的一句话" />
        </label>
        <label>归属部门 / 学院 <span className="req">*</span>
          <select value={form.deptId} onChange={(e) => set('deptId', e.target.value)} required>
            <option value="">请选择…</option>
            {deptOptions.map((d) => <option key={d.id} value={d.id}>{d.name}{d.status === 'disabled' ? '（已停用）' : ''}</option>)}
          </select>
        </label>
        <label>接入方式 <span className="req">*</span>
          <select value={form.authMode} onChange={(e) => set('authMode', e.target.value)}>
            <option value="listed">仅登记（临时入口，默认 90 天有效）</option>
            <option value="sso">统一登录（SSO / OIDC）</option>
          </select>
          <span className="hint">仅登记无需改造，但到期需续期、用户需在应用内二次登录；SSO 需按接入指引改造，一次登录通行、长期有效。<Link className="link" to="/help/integration-guide">查看接入指引</Link></span>
        </label>
        <label className="span-2">访问入口 URL <span className="req">*</span>
          <input value={form.entryUrl} onChange={(e) => set('entryUrl', e.target.value)} required placeholder="https://...（校内地址）" />
        </label>
        <label>分类
          <input value={form.category} onChange={(e) => set('category', e.target.value)} placeholder="如：教学、科研、办公" />
        </label>
        <label>标签（逗号分隔）
          <input value={form.tags} onChange={(e) => set('tags', e.target.value)} placeholder="如：课程,展示" />
        </label>
        <label>环境
          <select value={form.environment} onChange={(e) => set('environment', e.target.value)}>
            <option value="prod">生产</option><option value="test">测试</option>
          </select>
          <span className="hint">仅用于标识应用环境，测试与生产应用都会出现在看板中。</span>
        </label>
        <label>负责人联系方式
          <input value={form.contact} onChange={(e) => set('contact', e.target.value)} placeholder="手机 / 邮箱 / 办公室" />
        </label>
        <label>图标地址（可选）
          <input value={form.icon} onChange={(e) => set('icon', e.target.value)} placeholder="留空则显示名称首字" />
        </label>
        <label className="span-2">详细说明
          <textarea rows={4} value={form.description} onChange={(e) => set('description', e.target.value)} placeholder="这个系统做什么、面向谁、使用注意事项等" />
        </label>
        <div className="form-actions span-2">
          <button type="submit" className="btn btn-primary" disabled={busy}>{busy ? '保存中…' : '保存草稿'}</button>
          <Link className="btn" to="/my-apps">取消</Link>
        </div>
      </form>
    </div>
  );
}
