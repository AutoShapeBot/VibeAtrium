import React, { useCallback, useEffect, useState } from 'react';
import { api, downloadFile, IDENTITY_LABEL, ROLE_LABEL, fmtTime } from '../api';
import { useAuth } from '../auth';

const emptyForm = {
  username: '', password: '', displayName: '', identityType: 'staff', email: '', mobile: '',
  employeeNo: '', studentNo: '', deptId: '', title: '', grade: '', major: '', classId: '',
};

export default function Users() {
  const { me } = useAuth();
  const [q, setQ] = useState('');
  const [items, setItems] = useState<any[]>([]);
  const [depts, setDepts] = useState<any[]>([]);
  const [classes, setClasses] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');
  const [msg, setMsg] = useState('');
  const [showCreate, setShowCreate] = useState(false);
  const [form, setForm] = useState<any>(emptyForm);
  const [roles, setRoles] = useState<string[]>([]);
  const [importRes, setImportRes] = useState<any>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const r = await api(`/users?pageSize=100&q=${encodeURIComponent(q)}`);
      setItems(r.items);
    } catch (e: any) { setErr(e.message); } finally { setLoading(false); }
  }, [q]);

  useEffect(() => { const t = setTimeout(load, 250); return () => clearTimeout(t); }, [load]);
  useEffect(() => {
    api('/departments').then((r) => setDepts(r.items)).catch(() => {});
    api('/class-groups').then((r) => setClasses(r.items)).catch(() => {});
  }, []);

  const set = (k: string, v: any) => setForm((f: any) => ({ ...f, [k]: v }));

  const create = async (e: React.FormEvent) => {
    e.preventDefault(); setErr(''); setMsg('');
    try {
      await api('/users', {
        body: {
          ...form,
          classId: form.classId || null,
          employeeNo: form.identityType === 'staff' ? form.employeeNo : '',
          studentNo: form.identityType !== 'staff' ? form.studentNo : '',
          roles,
        },
      });
      setMsg('用户已创建。'); setForm(emptyForm); setRoles([]); setShowCreate(false); load();
    } catch (e: any) { setErr(e.message); }
  };

  const toggleStatus = async (u: any) => {
    const target = u.status === 'active' ? 'disabled' : 'active';
    if (!confirm(`确定${target === 'disabled' ? '禁用' : '启用'}「${u.displayName}」？`)) return;
    setErr(''); setMsg('');
    try { await api(`/users/${u.id}/status`, { body: { status: target } }); setMsg('状态已更新。'); load(); } catch (e: any) { setErr(e.message); }
  };

  const resetPwd = async (u: any) => {
    const pwd = prompt(`为「${u.displayName}」设置新密码（至少 8 位）：`);
    if (!pwd) return;
    try { await api(`/users/${u.id}/password`, { body: { password: pwd } }); setMsg('密码已重置，该用户现有会话已失效。'); } catch (e: any) { setErr(e.message); }
  };

  const toggleRole = async (u: any, role: string) => {
    const cur: string[] = (u.roles || []).filter((r: string) => r !== 'user');
    const next = cur.includes(role) ? cur.filter((r) => r !== role) : [...cur, role];
    setErr(''); setMsg('');
    try { await api(`/users/${u.id}/roles`, { method: 'PUT', body: { roles: ['user', ...next] } }); setMsg('角色已更新。'); load(); } catch (e: any) { setErr(e.message); }
  };

  const doImport = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    if (!f) return;
    const fd = new FormData(); fd.append('file', f);
    setErr(''); setMsg(''); setImportRes(null);
    try {
      const res = await api('/users/import', { form: fd });
      setImportRes(res); setMsg(`导入完成：共 ${res.total} 行，成功 ${res.created} 行，失败 ${res.failed.length} 行。`); load();
    } catch (e: any) { setErr(e.message); }
    e.target.value = '';
  };

  const studentClasses = classes;

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>用户管理</h1>
          <p className="muted">维护教职工与学生账号、角色与状态；支持 CSV / XLSX 批量导入（首次导入的密码为空时将生成随机密码，请导入后重置）。</p>
        </div>
        <div className="detail-actions">
          {me?.isAdmin && <button className="btn btn-primary" onClick={() => setShowCreate(!showCreate)}>{showCreate ? '收起表单' : '＋ 新建用户'}</button>}
        </div>
      </div>
      {err && <div className="alert alert-error">{err}</div>}
      {msg && <div className="alert alert-ok">{msg}</div>}

      {showCreate && (
        <form className="card form form-grid" onSubmit={create}>
          <h2 className="span-2">新建用户</h2>
          <label>登录账号 <span className="req">*</span><input value={form.username} onChange={(e) => set('username', e.target.value)} required placeholder="字母数字._-" /></label>
          <label>初始密码 <span className="req">*</span><input value={form.password} onChange={(e) => set('password', e.target.value)} required placeholder="至少 8 位" /></label>
          <label>姓名 <span className="req">*</span><input value={form.displayName} onChange={(e) => set('displayName', e.target.value)} required /></label>
          <label>身份类型
            <select value={form.identityType} onChange={(e) => set('identityType', e.target.value)}>
              <option value="staff">教职工</option><option value="undergrad">本科生</option><option value="postgrad">研究生</option>
            </select>
          </label>
          <label>所属部门 / 学院 <span className="req">*</span>
            <select value={form.deptId} onChange={(e) => set('deptId', e.target.value)} required>
              <option value="">请选择…</option>
              {depts.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
            </select>
          </label>
          {form.identityType === 'staff' ? (
            <>
              <label>工号<input value={form.employeeNo} onChange={(e) => set('employeeNo', e.target.value)} /></label>
              <label>岗位 / 职称<input value={form.title} onChange={(e) => set('title', e.target.value)} /></label>
            </>
          ) : (
            <>
              <label>学号<input value={form.studentNo} onChange={(e) => set('studentNo', e.target.value)} /></label>
              <label>年级<input value={form.grade} onChange={(e) => set('grade', e.target.value)} placeholder="如 2024" /></label>
              <label>专业<input value={form.major} onChange={(e) => set('major', e.target.value)} /></label>
              <label>班级
                <select value={form.classId} onChange={(e) => set('classId', e.target.value)}>
                  <option value="">暂不指定</option>
                  {studentClasses.map((c) => <option key={c.id} value={c.id}>{c.collegeName} · {c.grade}级 {c.major} {c.name}</option>)}
                </select>
              </label>
            </>
          )}
          <label>邮箱<input value={form.email} onChange={(e) => set('email', e.target.value)} /></label>
          <label>手机<input value={form.mobile} onChange={(e) => set('mobile', e.target.value)} /></label>
          <div className="span-2">
            <span className="label">平台角色</span>
            <div className="role-checks">
              <label className="checkbox"><input type="checkbox" checked disabled /> 普通用户（默认）</label>
              <label className="checkbox"><input type="checkbox" checked={roles.includes('platform_admin')} onChange={(e) => setRoles(e.target.checked ? [...roles, 'platform_admin'] : roles.filter((r) => r !== 'platform_admin'))} /> 平台管理员</label>
              <label className="checkbox"><input type="checkbox" checked={roles.includes('auditor')} onChange={(e) => setRoles(e.target.checked ? [...roles, 'auditor'] : roles.filter((r) => r !== 'auditor'))} /> 审计员</label>
            </div>
          </div>
          <div className="form-actions span-2"><button className="btn btn-primary" type="submit">创建用户</button><button className="btn" type="button" onClick={() => setShowCreate(false)}>取消</button></div>
        </form>
      )}

      <section className="card">
        <h2>批量导入</h2>
        <div className="action-row">
          <a className="btn btn-sm" href="#" onClick={(e) => { e.preventDefault(); downloadFile('/users/import-template?type=student'); }}>下载学生导入模板</a>
          <a className="btn btn-sm" href="#" onClick={(e) => { e.preventDefault(); downloadFile('/users/import-template?type=staff'); }}>下载教职工导入模板</a>
          <label className="btn btn-sm" style={{ cursor: 'pointer' }}>
            选择 CSV / XLSX 文件导入
            <input type="file" accept=".csv,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" style={{ display: 'none' }} onChange={doImport} />
          </label>
        </div>
        <p className="muted small">支持 CSV（UTF-8 编码）与 XLSX（读取首个工作表），需含表头；列：username, display_name, identity_type, employee_no/student_no, email, dept, title, education_level, grade, major, class_name, password（可选）。学生学号必填、班级不存在时自动创建；单次最多 2,000 行、10MB。</p>
        {importRes && importRes.failed?.length > 0 && (
          <div className="table-wrap">
            <table className="table table-sm">
              <thead><tr><th>行号</th><th>标识</th><th>失败原因</th></tr></thead>
              <tbody>{importRes.failed.map((f: any, i: number) => <tr key={i}><td>{f.row}</td><td>{f.identifier || '—'}</td><td>{f.message}</td></tr>)}</tbody>
            </table>
          </div>
        )}
      </section>

      <div className="toolbar">
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="搜索账号 / 姓名 / 工号 / 学号" />
      </div>
      {loading ? <div className="loading">加载中…</div> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>用户</th><th>身份</th><th>部门 / 班级</th><th>角色</th><th>状态</th><th>最近登录</th><th>操作</th></tr></thead>
            <tbody>
              {items.map((u) => (
                <tr key={u.id}>
                  <td><strong>{u.displayName}</strong><div className="muted small">{u.username}{u.employeeNo ? ` · 工号 ${u.employeeNo}` : ''}{u.studentNo ? ` · 学号 ${u.studentNo}` : ''}</div></td>
                  <td>{IDENTITY_LABEL[u.identityType] || u.identityType}{(u.grade || u.major || u.className) ? <div className="muted small">{[u.grade ? u.grade + '级' : '', u.major, u.className].filter(Boolean).join(' · ')}</div> : null}</td>
                  <td>{u.deptName}</td>
                  <td>{(u.roles || []).map((r: string) => (
                    <button key={r} className={`chip chip-role ${me?.isAdmin && r !== 'user' ? 'clickable' : ''}`} title={me?.isAdmin && r !== 'user' ? '点击移除该角色' : ''}
                      onClick={() => me?.isAdmin && r !== 'user' && toggleRole(u, r)}>{ROLE_LABEL[r] || r}</button>
                  ))}
                    {me?.isAdmin && !(u.roles || []).includes('platform_admin') && <button className="btn btn-ghost btn-sm" onClick={() => toggleRole(u, 'platform_admin')}>+管理员</button>}
                    {me?.isAdmin && !(u.roles || []).includes('auditor') && <button className="btn btn-ghost btn-sm" onClick={() => toggleRole(u, 'auditor')}>+审计员</button>}
                  </td>
                  <td><span className={`badge badge-${u.status === 'active' ? 'green' : 'red'}`}>{u.status === 'active' ? '正常' : u.status === 'disabled' ? '已禁用' : u.status}</span></td>
                  <td className="muted small">{fmtTime(u.lastLoginAt)}</td>
                  <td className="actions">
                    {me?.isAdmin && <button className="btn btn-sm" onClick={() => toggleStatus(u)}>{u.status === 'active' ? '禁用' : '启用'}</button>}
                    {me?.isAdmin && <button className="btn btn-sm" onClick={() => resetPwd(u)}>重置密码</button>}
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
