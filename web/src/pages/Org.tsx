import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api';
import { useAuth } from '../auth';
import { useUI } from '../ui';

function orderDepts(list: any[]): any[] {
  const byParent: Record<string, any[]> = {};
  const ids = new Set(list.map((d) => d.id));
  for (const d of list) {
    const p = d.parentId && ids.has(d.parentId) ? d.parentId : '__root__';
    (byParent[p] = byParent[p] || []).push(d);
  }
  const out: any[] = [];
  const walk = (pid: string, depth: number) => {
    const arr = (byParent[pid] || []).slice().sort((a, b) => (a.sort - b.sort) || a.name.localeCompare(b.name, 'zh'));
    for (const d of arr) { out.push({ ...d, depth }); walk(d.id, depth + 1); }
  };
  walk('__root__', 0);
  return out;
}

function descendantIds(list: any[], id: string): Set<string> {
  const out = new Set<string>();
  const walk = (pid: string) => {
    for (const d of list) {
      if (d.parentId === pid && !out.has(d.id)) {
        out.add(d.id);
        walk(d.id);
      }
    }
  };
  walk(id);
  return out;
}

type DeptDialogState = { mode: 'create' | 'edit'; dept?: any };
type ClassDialogState = { mode: 'create' | 'edit'; cls?: any };

function DeptDialog({ state, ordered, busy, error, onClose, onSubmit }: {
  state: DeptDialogState;
  ordered: any[];
  busy: boolean;
  error: string;
  onClose: () => void;
  onSubmit: (payload: { name: string; parentId: string; code: string; sort: number }) => void;
}) {
  const d = state.dept;
  const [name, setName] = useState(d?.name || '');
  const [parentId, setParentId] = useState(d?.parentId || '');
  const [code, setCode] = useState(d?.code || '');
  const [sort, setSort] = useState(String(d?.sort ?? 0));
  const [localErr, setLocalErr] = useState('');

  useEffect(() => {
    const h = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    window.addEventListener('keydown', h);
    return () => window.removeEventListener('keydown', h);
  }, [onClose]);

  const blocked = useMemo(() => (state.mode === 'edit' && d ? descendantIds(ordered, d.id) : new Set<string>()), [ordered, state.mode, d]);
  const parentOptions = ordered.filter((o) => o.id !== d?.id && !blocked.has(o.id) && (o.status === 'active' || o.id === parentId));

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const nm = name.trim();
    if (!nm) { setLocalErr('名称不能为空'); return; }
    if (!/^-?\d+$/.test(sort.trim())) { setLocalErr('排序需为整数（如 0、10、20）'); return; }
    onSubmit({ name: nm, parentId, code: code.trim(), sort: Number(sort.trim()) });
  };

  return (
    <div className="modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <form className="modal modal-wide" role="dialog" aria-modal="true" aria-labelledby="dept-dialog-title" onSubmit={submit}>
        <h3 id="dept-dialog-title" className="modal-title">{state.mode === 'edit' ? `编辑部门 · ${d?.name}` : '新增部门 / 学院'}</h3>
        <label className="modal-field">
          名称 <span className="req">*</span>
          <input value={name} onChange={(e) => { setName(e.target.value); setLocalErr(''); }} placeholder="如：计算机学院 / 教务处 / 软件工程系" autoFocus required />
          {state.mode === 'edit' && <span className="hint">直接改名即可，已关联的用户、应用、授权会自动跟随，无需删除重建。</span>}
        </label>
        <label className="modal-field">
          上级部门
          <select value={parentId} onChange={(e) => setParentId(e.target.value)}>
            <option value="">（顶级，无上级）</option>
            {parentOptions.map((o) => (
              <option key={o.id} value={o.id}>{'　'.repeat(o.depth)}{o.name}{o.status === 'disabled' ? '（已停用）' : ''}</option>
            ))}
          </select>
          <span className="hint">用于树形归属与部门级授权覆盖；不能选择自己或自己的下级。</span>
        </label>
        <label className="modal-field">
          编码（可选）
          <input value={code} onChange={(e) => setCode(e.target.value)} placeholder="如 CS / MATH-DEPT，留空即可" maxLength={40} />
          <span className="hint">1–40 位字母、数字、点、下划线或中划线，全校唯一。用于外部系统稳定引用；当前可留空，后续平台接入大模型后将按名称/上级自动提供编码建议。</span>
        </label>
        <label className="modal-field">
          排序
          <input type="number" value={sort} onChange={(e) => setSort(e.target.value)} step={1} />
          <span className="hint">同一上级下的展示顺序，数字越小越靠前（默认 0）；只影响显示，不影响权限。</span>
        </label>
        {(localErr || error) && <p className="modal-error">{localErr || error}</p>}
        <div className="modal-actions">
          <button type="button" className="btn" onClick={onClose}>取消</button>
          <button type="submit" className="btn btn-primary" disabled={busy}>{busy ? '保存中…' : (state.mode === 'edit' ? '保存修改' : '新增部门')}</button>
        </div>
      </form>
    </div>
  );
}

function ClassDialog({ state, ordered, busy, error, onClose, onSubmit }: {
  state: ClassDialogState;
  ordered: any[];
  busy: boolean;
  error: string;
  onClose: () => void;
  onSubmit: (payload: { collegeDeptId: string; major: string; grade: string; name: string; educationLevel: string }) => void;
}) {
  const c = state.cls;
  const [collegeDeptId, setCollegeDeptId] = useState(c?.collegeDeptId || '');
  const [educationLevel, setEducationLevel] = useState(c?.educationLevel || 'undergrad');
  const [grade, setGrade] = useState(c?.grade || '');
  const [major, setMajor] = useState(c?.major || '');
  const [name, setName] = useState(c?.name || '');
  const [localErr, setLocalErr] = useState('');

  useEffect(() => {
    const h = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    window.addEventListener('keydown', h);
    return () => window.removeEventListener('keydown', h);
  }, [onClose]);

  const collegeOptions = ordered.filter((o) => o.status === 'active' || o.id === collegeDeptId);

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!collegeDeptId) { setLocalErr('请选择学院'); return; }
    if (!grade.trim() || !major.trim() || !name.trim()) { setLocalErr('请填写年级、专业与班名'); return; }
    onSubmit({ collegeDeptId, educationLevel, grade: grade.trim(), major: major.trim(), name: name.trim() });
  };

  return (
    <div className="modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <form className="modal modal-wide" role="dialog" aria-modal="true" aria-labelledby="class-dialog-title" onSubmit={submit}>
        <h3 id="class-dialog-title" className="modal-title">{state.mode === 'edit' ? `编辑班级 · ${c?.name}` : '新增班级'}</h3>
        <label className="modal-field">
          学院 / 归属部门 <span className="req">*</span>
          <select value={collegeDeptId} onChange={(e) => { setCollegeDeptId(e.target.value); setLocalErr(''); }} autoFocus required>
            <option value="">请选择…</option>
            {collegeOptions.map((o) => (
              <option key={o.id} value={o.id}>{'　'.repeat(o.depth)}{o.name}{o.status === 'disabled' ? '（已停用）' : ''}</option>
            ))}
          </select>
          <span className="hint">学生的主归属即所在学院；按学院授权应用时会自动覆盖该院学生。</span>
        </label>
        <label className="modal-field">
          培养层次
          <select value={educationLevel} onChange={(e) => setEducationLevel(e.target.value)}>
            <option value="undergrad">本科</option>
            <option value="postgrad">研究生</option>
          </select>
          <span className="hint">用于区分本科生与研究生学籍；与年级、专业、班名一起构成班级唯一标识。</span>
        </label>
        <div className="modal-two">
          <label className="modal-field">
            年级 <span className="req">*</span>
            <input value={grade} onChange={(e) => { setGrade(e.target.value); setLocalErr(''); }} placeholder="如 2024" required />
          </label>
          <label className="modal-field">
            专业 <span className="req">*</span>
            <input value={major} onChange={(e) => { setMajor(e.target.value); setLocalErr(''); }} placeholder="如 计算机科学与技术" required />
          </label>
        </div>
        <label className="modal-field">
          班名 <span className="req">*</span>
          <input value={name} onChange={(e) => { setName(e.target.value); setLocalErr(''); }} placeholder="如 计算机2401班" required />
          <span className="hint">同一学院 + 层次 + 年级 + 专业下班名不能重复；学生导入时也会按这些字段自动匹配或创建班级。</span>
        </label>
        {(localErr || error) && <p className="modal-error">{localErr || error}</p>}
        <div className="modal-actions">
          <button type="button" className="btn" onClick={onClose}>取消</button>
          <button type="submit" className="btn btn-primary" disabled={busy}>{busy ? '保存中…' : (state.mode === 'edit' ? '保存修改' : '新增班级')}</button>
        </div>
      </form>
    </div>
  );
}

export default function Org() {
  const { me } = useAuth();
  const { toast, confirm } = useUI();
  const isAdmin = me?.isAdmin;
  const [depts, setDepts] = useState<any[]>([]);
  const [classes, setClasses] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');
  const [deptDialog, setDeptDialog] = useState<DeptDialogState | null>(null);
  const [classDialog, setClassDialog] = useState<ClassDialogState | null>(null);
  const [dialogErr, setDialogErr] = useState('');
  const [dialogBusy, setDialogBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const [d, c] = await Promise.all([api('/departments'), api('/class-groups')]);
      setDepts(d.items); setClasses(c.items); setErr('');
    } catch (e: any) { setErr(e.message); } finally { setLoading(false); }
  }, []);
  useEffect(() => { load(); }, [load]);

  const ordered = orderDepts(depts);

  const submitDept = async (payload: { name: string; parentId: string; code: string; sort: number }) => {
    if (!deptDialog) return;
    setDialogBusy(true); setDialogErr('');
    try {
      if (deptDialog.mode === 'create') {
        await api('/departments', { body: payload });
        toast('部门已创建。', 'success');
      } else {
        await api(`/departments/${deptDialog.dept.id}`, { method: 'PATCH', body: payload });
        toast(`「${payload.name}」已保存，关联的用户、应用与授权不受影响。`, 'success');
      }
      setDeptDialog(null); load();
    } catch (e: any) { setDialogErr(e.message || '保存失败'); } finally { setDialogBusy(false); }
  };

  const toggleDeptStatus = async (d: any) => {
    const target = d.status === 'active' ? 'disabled' : 'active';
    if (target === 'disabled') {
      const ok = await confirm({
        title: `停用部门「${d.name}」`,
        message: '停用后该部门不再出现在新建用户、新建应用与班级的选择器中；已有用户仍可登录、已有应用与授权关系保留。若存在启用的下级部门，停用会被拒绝，请先处理下级部门。',
        confirmText: '停用',
      });
      if (!ok) return;
    }
    try {
      await api(`/departments/${d.id}`, { method: 'PATCH', body: { status: target } });
      toast(target === 'disabled' ? `「${d.name}」已停用。` : `「${d.name}」已启用。`, 'success');
      load();
    } catch (e: any) { toast(e.message || '操作失败', 'error'); }
  };

  const deleteDept = async (d: any) => {
    const ok = await confirm({
      title: `删除部门「${d.name}」`,
      message: '仅在没有任何下级部门、用户、应用、班级或可见范围授权引用时可删除；删除不可恢复。若仍被引用，请先迁移数据，或改用「停用」保留历史归属。',
      confirmText: '删除部门',
      danger: true,
    });
    if (!ok) return;
    try {
      await api(`/departments/${d.id}`, { method: 'DELETE' });
      toast(`「${d.name}」已删除。`, 'success');
      load();
    } catch (e: any) { toast(e.message || '删除失败', 'error'); }
  };

  const submitClass = async (payload: { collegeDeptId: string; major: string; grade: string; name: string; educationLevel: string }) => {
    if (!classDialog) return;
    setDialogBusy(true); setDialogErr('');
    try {
      if (classDialog.mode === 'create') {
        await api('/class-groups', { body: payload });
        toast('班级已创建。', 'success');
      } else {
        await api(`/class-groups/${classDialog.cls.id}`, { method: 'PATCH', body: payload });
        toast('班级已更新。', 'success');
      }
      setClassDialog(null); load();
    } catch (e: any) { setDialogErr(e.message || '保存失败'); } finally { setDialogBusy(false); }
  };

  const deleteClass = async (c: any) => {
    const ok = await confirm({
      title: `删除班级「${c.name}」`,
      message: '仅当该班级没有学生归属时可删除；若仍有学生，请先在用户管理中调整学生班级。删除不可恢复。',
      confirmText: '删除班级',
      danger: true,
    });
    if (!ok) return;
    try {
      await api(`/class-groups/${c.id}`, { method: 'DELETE' });
      toast('班级已删除。', 'success');
      load();
    } catch (e: any) { toast(e.message || '删除失败', 'error'); }
  };

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>组织与班级</h1>
          <p className="muted">组织树表达管理归属与授权单位（学校 → 部门/学院 → 系/教研组/中心）；学生按「学院 + 专业 + 年级 + 班级」的学籍粒度单独维护。</p>
        </div>
        {isAdmin && <Link className="btn" to="/help/admin-guide">查看管理员手册</Link>}
      </div>
      {err && <div className="alert alert-error">{err}</div>}

      {isAdmin && (
        <div className="help-note">
          <strong>字段与维护规则：</strong>
          <span><b>编码</b> 可选、全校唯一，用于稳定引用（预留给后续大模型自动建议）；</span>
          <span><b>排序</b> 越小越靠前；</span>
          <span>部门改名或调整上级直接点「编辑」，<b>不要删了重建</b>；</span>
          <span>不再使用但仍有历史数据时用「停用」，无引用时才可「删除」。</span>
        </div>
      )}

      <div className="org-sections">
        <section className="card">
          <div className="section-head">
            <h2>组织架构（{depts.length}）</h2>
            {isAdmin && (
              <button type="button" className="btn btn-sm btn-primary" onClick={() => { setDialogErr(''); setDeptDialog({ mode: 'create' }); }}>＋ 新增部门</button>
            )}
          </div>
          {loading ? <div className="loading">加载中…</div> : (
            <div className="table-wrap">
              <table className="table table-sm">
                <thead>
                  <tr>
                    <th>名称</th><th>编码</th><th>排序</th><th>状态</th>
                    {isAdmin && <th>操作</th>}
                  </tr>
                </thead>
                <tbody>
                  {ordered.map((d) => (
                    <tr key={d.id} className={d.status === 'disabled' ? 'row-disabled' : ''}>
                      <td style={{ paddingLeft: 10 + d.depth * 18 }}>{d.depth > 0 ? '└ ' : ''}{d.name}</td>
                      <td className="mono small">{d.code || <span className="muted">—</span>}</td>
                      <td>{d.sort}</td>
                      <td><span className={`badge badge-${d.status === 'active' ? 'green' : 'gray'}`}>{d.status === 'active' ? '启用' : '停用'}</span></td>
                      {isAdmin && (
                        <td>
                          <div className="cell-actions">
                            <button type="button" className="btn btn-sm" onClick={() => { setDialogErr(''); setDeptDialog({ mode: 'edit', dept: d }); }}>编辑</button>
                            <button type="button" className="btn btn-sm" onClick={() => toggleDeptStatus(d)}>{d.status === 'active' ? '停用' : '启用'}</button>
                            <button type="button" className="btn btn-sm btn-danger-ghost" onClick={() => deleteDept(d)}>删除</button>
                          </div>
                        </td>
                      )}
                    </tr>
                  ))}
                  {ordered.length === 0 && (
                    <tr><td colSpan={isAdmin ? 5 : 4} className="muted">暂无部门，点击「＋ 新增部门」创建第一个节点。</td></tr>
                  )}
                </tbody>
              </table>
            </div>
          )}
        </section>

        <section className="card">
          <div className="section-head">
            <h2>学生班级（{classes.length}）</h2>
            {isAdmin && (
              <button type="button" className="btn btn-sm btn-primary" onClick={() => { setDialogErr(''); setClassDialog({ mode: 'create' }); }}>＋ 新增班级</button>
            )}
          </div>
          {loading ? <div className="loading">加载中…</div> : classes.length === 0 ? (
            <p className="muted">暂无班级。批量导入学生时可自动创建，也可点击「＋ 新增班级」手工添加。</p>
          ) : (
            <div className="table-wrap">
              <table className="table table-sm">
                <thead>
                  <tr>
                    <th>学院</th><th>年级</th><th>专业</th><th>班级</th><th>层次</th>
                    {isAdmin && <th>操作</th>}
                  </tr>
                </thead>
                <tbody>
                  {classes.map((c) => (
                    <tr key={c.id}>
                      <td>{c.collegeName}</td>
                      <td>{c.grade}</td>
                      <td>{c.major}</td>
                      <td>{c.name}</td>
                      <td>{c.educationLevel === 'postgrad' ? '研究生' : '本科'}</td>
                      {isAdmin && (
                        <td>
                          <div className="cell-actions">
                            <button type="button" className="btn btn-sm" onClick={() => { setDialogErr(''); setClassDialog({ mode: 'edit', cls: c }); }}>编辑</button>
                            <button type="button" className="btn btn-sm btn-danger-ghost" onClick={() => deleteClass(c)}>删除</button>
                          </div>
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>

      {deptDialog && (
        <DeptDialog
          key={deptDialog.dept?.id || 'new-dept'}
          state={deptDialog}
          ordered={ordered}
          busy={dialogBusy}
          error={dialogErr}
          onClose={() => setDeptDialog(null)}
          onSubmit={submitDept}
        />
      )}
      {classDialog && (
        <ClassDialog
          key={classDialog.cls?.id || 'new-class'}
          state={classDialog}
          ordered={ordered}
          busy={dialogBusy}
          error={dialogErr}
          onClose={() => setClassDialog(null)}
          onSubmit={submitClass}
        />
      )}
    </div>
  );
}
