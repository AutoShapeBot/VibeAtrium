import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, downloadFile, IDENTITY_LABEL, ROLE_LABEL, fmtTime } from '../api';
import { useAuth } from '../auth';
import { FileButton, useUI } from '../ui';

const emptyForm = {
  username: '', password: '', displayName: '', identityType: 'staff', email: '', mobile: '',
  employeeNo: '', studentNo: '', deptId: '', title: '', grade: '', major: '', classId: '',
};

function RoleAdder({ roles, onAdd, disabled }: { roles: string[]; onAdd: (role: string) => void; disabled?: boolean }) {
  const [open, setOpen] = useState(false);
  const [v, setV] = useState('');
  const options = [
    { key: 'platform_admin', label: '平台管理员' },
    { key: 'auditor', label: '审计员' },
  ].filter((o) => !roles.includes(o.key));
  if (options.length === 0) return null;
  if (!open) {
    return (
      <button type="button" className="role-add" disabled={disabled} onClick={() => setOpen(true)}>＋ 角色</button>
    );
  }
  return (
    <select
      className="mini-select"
      aria-label="追加角色"
      value={v}
      autoFocus
      disabled={disabled}
      onBlur={() => { if (!v) setOpen(false); }}
      onChange={(e) => {
        const val = e.target.value;
        setV(val);
        if (val) { onAdd(val); setOpen(false); }
      }}
    >
      <option value="">选择角色…</option>
      {options.map((o) => <option key={o.key} value={o.key}>{o.label}</option>)}
    </select>
  );
}

function UserEditDialog({ user, depts, classes, busy, error, onClose, onSubmit }: {
  user: any;
  depts: any[];
  classes: any[];
  busy: boolean;
  error: string;
  onClose: () => void;
  onSubmit: (payload: Record<string, any>) => void;
}) {
  const isStaff = user.identityType === 'staff';
  const [displayName, setDisplayName] = useState(user.displayName || '');
  const [email, setEmail] = useState(user.email || '');
  const [mobile, setMobile] = useState(user.mobile || '');
  const [deptId, setDeptId] = useState(user.deptId || '');
  const [employeeNo, setEmployeeNo] = useState(user.employeeNo || '');
  const [title, setTitle] = useState(user.title || '');
  const [studentNo, setStudentNo] = useState(user.studentNo || '');
  const [grade, setGrade] = useState(user.grade || '');
  const [major, setMajor] = useState(user.major || '');
  const [classId, setClassId] = useState(user.classId || '');
  const [localErr, setLocalErr] = useState('');

  useEffect(() => {
    const h = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    window.addEventListener('keydown', h);
    return () => window.removeEventListener('keydown', h);
  }, [onClose]);

  const deptOptions = depts.filter((d) => d.status === 'active' || d.id === deptId);

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!displayName.trim()) { setLocalErr('姓名不能为空'); return; }
    if (!deptId) { setLocalErr('请选择所属部门 / 学院'); return; }
    const payload: Record<string, any> = { displayName: displayName.trim(), email, mobile, deptId };
    if (isStaff) {
      payload.employeeNo = employeeNo;
      payload.title = title;
    } else {
      payload.studentNo = studentNo;
      payload.grade = grade;
      payload.major = major;
      payload.classId = classId;
    }
    onSubmit(payload);
  };

  return (
    <div className="modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <form className="modal modal-wide" role="dialog" aria-modal="true" aria-labelledby="user-edit-title" onSubmit={submit}>
        <h3 id="user-edit-title" className="modal-title">编辑用户 · {user.displayName}</h3>
        <div className="modal-two">
          <label className="modal-field">
            姓名 <span className="req">*</span>
            <input value={displayName} onChange={(e) => { setDisplayName(e.target.value); setLocalErr(''); }} autoFocus required />
          </label>
          <label className="modal-field">
            登录账号 / 身份类型
            <input value={`${user.username} · ${IDENTITY_LABEL[user.identityType] || user.identityType}`} disabled />
          </label>
        </div>
        <label className="modal-field">
          所属部门 / 学院 <span className="req">*</span>
          <select value={deptId} onChange={(e) => { setDeptId(e.target.value); setLocalErr(''); }} required>
            {deptOptions.map((d) => (
              <option key={d.id} value={d.id}>{d.name}{d.status === 'disabled' ? '（已停用）' : ''}</option>
            ))}
          </select>
          <span className="hint">仅列出启用部门；停用部门仅保留为当前值。学生请选择所在学院，按学院授权应用时会覆盖学生。</span>
        </label>
        {isStaff ? (
          <div className="modal-two">
            <label className="modal-field">
              工号
              <input value={employeeNo} onChange={(e) => setEmployeeNo(e.target.value)} />
            </label>
            <label className="modal-field">
              岗位 / 职称
              <input value={title} onChange={(e) => setTitle(e.target.value)} />
            </label>
          </div>
        ) : (
          <>
            <div className="modal-two">
              <label className="modal-field">
                学号
                <input value={studentNo} onChange={(e) => setStudentNo(e.target.value)} />
              </label>
              <label className="modal-field">
                年级
                <input value={grade} onChange={(e) => setGrade(e.target.value)} placeholder="如 2024" />
              </label>
            </div>
            <label className="modal-field">
              专业
              <input value={major} onChange={(e) => setMajor(e.target.value)} />
            </label>
            <label className="modal-field">
              班级
              <select value={classId} onChange={(e) => setClassId(e.target.value)}>
                <option value="">暂不指定（清空班级归属）</option>
                {classes.map((c) => (
                  <option key={c.id} value={c.id}>{c.collegeName} · {c.grade}级 {c.major} {c.name}</option>
                ))}
              </select>
              <span className="hint">调整或清空班级后，即可在「组织与班级」中删除已无学生归属的班级。</span>
            </label>
          </>
        )}
        <div className="modal-two">
          <label className="modal-field">
            邮箱
            <input value={email} onChange={(e) => setEmail(e.target.value)} />
          </label>
          <label className="modal-field">
            手机
            <input value={mobile} onChange={(e) => setMobile(e.target.value)} />
          </label>
        </div>
        {(localErr || error) && <p className="modal-error">{localErr || error}</p>}
        <div className="modal-actions">
          <button type="button" className="btn" onClick={onClose}>取消</button>
          <button type="submit" className="btn btn-primary" disabled={busy}>{busy ? '保存中…' : '保存修改'}</button>
        </div>
      </form>
    </div>
  );
}

export default function Users() {
  const { me } = useAuth();
  const { toast, confirm, prompt } = useUI();
  const [q, setQ] = useState('');
  const [items, setItems] = useState<any[]>([]);
  const [depts, setDepts] = useState<any[]>([]);
  const [classes, setClasses] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');
  const [showCreate, setShowCreate] = useState(false);
  const [form, setForm] = useState<any>(emptyForm);
  const [roles, setRoles] = useState<string[]>([]);
  const [importRes, setImportRes] = useState<any>(null);
  const [busy, setBusy] = useState(false);
  const [editUser, setEditUser] = useState<any>(null);
  const [editErr, setEditErr] = useState('');
  const [editBusy, setEditBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setErr('');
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
    e.preventDefault();
    setBusy(true);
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
      toast('用户已创建。', 'success');
      setForm(emptyForm); setRoles([]); setShowCreate(false); load();
    } catch (e: any) { toast(e.message || '创建失败', 'error'); } finally { setBusy(false); }
  };

  const toggleStatus = async (u: any) => {
    const target = u.status === 'active' ? 'disabled' : 'active';
    const ok = await confirm({
      title: `${target === 'disabled' ? '禁用' : '启用'}用户`,
      message: target === 'disabled'
        ? `禁用「${u.displayName}」后，其现有会话与已签发的 OIDC 令牌将立即失效，且无法重新登录。`
        : `确定恢复「${u.displayName}」的正常登录？`,
      confirmText: target === 'disabled' ? '禁用' : '启用',
      danger: target === 'disabled',
    });
    if (!ok) return;
    try {
      await api(`/users/${u.id}/status`, { body: { status: target } });
      toast('状态已更新。', 'success');
      load();
    } catch (e: any) { toast(e.message || '操作失败', 'error'); }
  };

  const resetPwd = async (u: any) => {
    const pwd = await prompt({
      title: `重置「${u.displayName}」的密码`,
      message: '重置后该用户现有会话将立即失效，需要用新密码重新登录。',
      label: '新密码（至少 8 位）',
      inputType: 'password',
      placeholder: '请输入新密码',
      minLength: 8,
      confirmText: '重置密码',
    });
    if (!pwd) return;
    try {
      await api(`/users/${u.id}/password`, { body: { password: pwd } });
      toast('密码已重置，该用户现有会话已失效。', 'success');
    } catch (e: any) { toast(e.message || '重置失败', 'error'); }
  };

  const toggleRole = async (u: any, role: string) => {
    const cur: string[] = (u.roles || []).filter((r: string) => r !== 'user');
    const next = cur.includes(role) ? cur.filter((r) => r !== role) : [...cur, role];
    try {
      await api(`/users/${u.id}/roles`, { method: 'PUT', body: { roles: ['user', ...next] } });
      toast('角色已更新。', 'success');
      load();
    } catch (e: any) { toast(e.message || '角色更新失败', 'error'); }
  };

  const submitEdit = async (payload: Record<string, any>) => {
    if (!editUser) return;
    setEditBusy(true); setEditErr('');
    try {
      await api(`/users/${editUser.id}`, { method: 'PATCH', body: payload });
      toast('用户信息已更新。', 'success');
      setEditUser(null); load();
    } catch (e: any) { setEditErr(e.message || '保存失败'); } finally { setEditBusy(false); }
  };

  const doImport = async (f: File) => {
    const fd = new FormData(); fd.append('file', f);
    setImportRes(null);
    try {
      const res = await api('/users/import', { form: fd });
      setImportRes(res);
      toast(`导入完成：共 ${res.total} 行，成功 ${res.created} 行，失败 ${res.failed.length} 行。`, res.failed.length ? 'info' : 'success');
      load();
    } catch (e: any) { toast(e.message || '导入失败', 'error'); }
  };

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>用户管理</h1>
          <p className="muted">维护教职工与学生账号、角色与状态；支持 CSV / XLSX 批量导入（首次导入的密码为空时将生成随机密码，请导入后重置）。</p>
        </div>
        <div className="detail-actions">
          {me?.isAdmin && <Link className="btn" to="/help/admin-guide">管理员手册</Link>}
          {me?.isAdmin && (
            <button className="btn btn-primary" onClick={() => setShowCreate(!showCreate)}>{showCreate ? '收起表单' : '＋ 新建用户'}</button>
          )}
        </div>
      </div>
      {err && <div className="alert alert-error">{err}</div>}

      {showCreate && (
        <form className="card form form-grid" onSubmit={create}>
          <h2 className="span-2" style={{ margin: 0 }}>新建用户</h2>
          <label>登录账号 <span className="req">*</span><input value={form.username} onChange={(e) => set('username', e.target.value)} required placeholder="字母数字._-" /></label>
          <label>初始密码 <span className="req">*</span><input value={form.password} onChange={(e) => set('password', e.target.value)} required placeholder="至少 8 位" /></label>
          <label>姓名 <span className="req">*</span><input value={form.displayName} onChange={(e) => set('displayName', e.target.value)} required /></label>
          <label>身份类型
            <select value={form.identityType} onChange={(e) => set('identityType', e.target.value)}>
              <option value="staff">教职工</option><option value="undergrad">本科生</option><option value="postgrad">研究生</option>
            </select>
            <span className="hint">决定下方填写工号/岗位还是学号/年级/专业/班级；学生需选择所在学院。</span>
          </label>
          <label>所属部门 / 学院 <span className="req">*</span>
            <select value={form.deptId} onChange={(e) => set('deptId', e.target.value)} required>
              <option value="">请选择…</option>
              {depts.filter((d) => d.status === 'active').map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
            </select>
            <span className="hint">仅列出启用部门；学生请选择所在学院，按学院授权应用时会覆盖到该院学生。</span>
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
                  {classes.map((c) => <option key={c.id} value={c.id}>{c.collegeName} · {c.grade}级 {c.major} {c.name}</option>)}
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
            <span className="hint">普通用户：看板与本人应用；平台管理员：审核、应用、用户、组织与系统设置；审计员：只读查看与审计日志。最小权限原则，离岗后及时收回。</span>
          </div>
          <div className="form-actions span-2">
            <button className="btn btn-primary" type="submit" disabled={busy}>{busy ? '创建中…' : '创建用户'}</button>
            <button className="btn" type="button" onClick={() => setShowCreate(false)}>取消</button>
          </div>
        </form>
      )}

      <section className="card">
        <h2>批量导入</h2>
        <div className="action-row">
          <a className="btn btn-sm" href="#" onClick={(e) => { e.preventDefault(); downloadFile('/users/import-template?type=student'); }}>下载学生导入模板</a>
          <a className="btn btn-sm" href="#" onClick={(e) => { e.preventDefault(); downloadFile('/users/import-template?type=staff'); }}>下载教职工导入模板</a>
          <FileButton
            accept=".csv,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            onFile={doImport}
          >
            选择 CSV / XLSX 文件导入
          </FileButton>
        </div>
        <p className="hint" style={{ marginTop: 10 }}>
          支持 CSV（UTF-8 编码）与 XLSX（读取首个工作表），需含表头；列：username, display_name, identity_type, employee_no/student_no, email, dept, title, education_level, grade, major, class_name, password（可选）。学生学号必填、班级不存在时自动创建；单次最多 2,000 行、10MB。
        </p>
        {importRes && importRes.failed?.length > 0 && (
          <div className="table-wrap" style={{ marginTop: 12 }}>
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
                  <td>
                    <div className="role-chips">
                      {(u.roles || []).map((r: string) => (
                        r === 'user'
                          ? <span key={r} className="chip">普通用户</span>
                          : (
                            <span key={r} className={`chip ${r === 'platform_admin' ? 'chip-blue' : ''}`}>
                              {ROLE_LABEL[r] || r}
                              {me?.isAdmin && (
                                <button type="button" className="chip-x" title="移除该角色" aria-label={`移除${ROLE_LABEL[r] || r}角色`} onClick={() => toggleRole(u, r)}>×</button>
                              )}
                            </span>
                          )
                      ))}
                      {me?.isAdmin && <RoleAdder roles={u.roles || []} disabled={busy} onAdd={(r) => toggleRole(u, r)} />}
                    </div>
                  </td>
                  <td><span className={`badge badge-${u.status === 'active' ? 'green' : 'red'}`}>{u.status === 'active' ? '正常' : u.status === 'disabled' ? '已禁用' : u.status}</span></td>
                  <td className="muted small nowrap">{fmtTime(u.lastLoginAt)}</td>
                  <td>
                    <div className="cell-actions">
                      {me?.isAdmin && <button className="btn btn-sm" onClick={() => { setEditErr(''); setEditUser(u); }}>编辑</button>}
                      {me?.isAdmin && <button className="btn btn-sm" onClick={() => toggleStatus(u)}>{u.status === 'active' ? '禁用' : '启用'}</button>}
                      {me?.isAdmin && <button className="btn btn-sm" onClick={() => resetPwd(u)}>重置密码</button>}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {editUser && (
        <UserEditDialog
          key={editUser.id}
          user={editUser}
          depts={depts}
          classes={classes}
          busy={editBusy}
          error={editErr}
          onClose={() => setEditUser(null)}
          onSubmit={submitEdit}
        />
      )}
    </div>
  );
}
