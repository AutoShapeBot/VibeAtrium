import React, { useCallback, useEffect, useState } from 'react';
import { api } from '../api';
import { useAuth } from '../auth';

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

export default function Org() {
  const { me } = useAuth();
  const isAdmin = me?.isAdmin;
  const [depts, setDepts] = useState<any[]>([]);
  const [classes, setClasses] = useState<any[]>([]);
  const [err, setErr] = useState('');
  const [msg, setMsg] = useState('');
  const [df, setDf] = useState({ name: '', parentId: '', code: '', sort: 0 });
  const [cf, setCf] = useState({ collegeDeptId: '', major: '', grade: '', name: '', educationLevel: 'undergrad' });

  const load = useCallback(() => {
    api('/departments').then((r) => setDepts(r.items)).catch((e) => setErr(e.message));
    api('/class-groups').then((r) => setClasses(r.items)).catch((e) => setErr(e.message));
  }, []);
  useEffect(() => { load(); }, [load]);

  const addDept = async (e: React.FormEvent) => {
    e.preventDefault(); setErr(''); setMsg('');
    try {
      await api('/departments', { body: { name: df.name, parentId: df.parentId || null, code: df.code, sort: Number(df.sort) || 0 } });
      setDf({ name: '', parentId: '', code: '', sort: 0 }); setMsg('部门已创建。'); load();
    } catch (e: any) { setErr(e.message); }
  };

  const addClass = async (e: React.FormEvent) => {
    e.preventDefault(); setErr(''); setMsg('');
    try {
      await api('/class-groups', { body: cf });
      setCf({ ...cf, major: '', grade: '', name: '' }); setMsg('班级已创建。'); load();
    } catch (e: any) { setErr(e.message); }
  };

  const ordered = orderDepts(depts);
  const colleges = depts.filter((d) => d.parentId);

  return (
    <div>
      <div className="page-head"><div><h1>组织与班级</h1><p className="muted">组织树只表达管理归属与授权单位（学校 → 部门/学院 → 系/教研组/中心）；学生按「学院 + 专业 + 年级 + 班级」的学籍粒度单独维护。</p></div></div>
      {err && <div className="alert alert-error">{err}</div>}
      {msg && <div className="alert alert-ok">{msg}</div>}

      <div className="split">
        <section className="card">
          <h2>组织架构（{depts.length}）</h2>
          <div className="table-wrap">
            <table className="table table-sm">
              <thead><tr><th>名称</th><th>编码</th><th>状态</th></tr></thead>
              <tbody>
                {ordered.map((d) => (
                  <tr key={d.id}>
                    <td style={{ paddingLeft: 8 + d.depth * 18 }}>{d.depth > 0 ? '└ ' : ''}{d.name}</td>
                    <td className="mono small">{d.code || '—'}</td>
                    <td><span className={`badge badge-${d.status === 'active' ? 'green' : 'gray'}`}>{d.status === 'active' ? '启用' : '停用'}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {isAdmin && (
            <form className="form" onSubmit={addDept}>
              <h3>新增部门 / 学院</h3>
              <div className="form-grid">
                <label>名称 <span className="req">*</span><input value={df.name} onChange={(e) => setDf({ ...df, name: e.target.value })} required placeholder="如：计算机学院 / 教务处" /></label>
                <label>上级
                  <select value={df.parentId} onChange={(e) => setDf({ ...df, parentId: e.target.value })}>
                    <option value="">（顶级）</option>
                    {ordered.map((d) => <option key={d.id} value={d.id}>{'　'.repeat(d.depth)}{d.name}</option>)}
                  </select>
                </label>
                <label>编码<input value={df.code} onChange={(e) => setDf({ ...df, code: e.target.value })} placeholder="可选，唯一" /></label>
                <label>排序<input type="number" value={df.sort} onChange={(e) => setDf({ ...df, sort: Number(e.target.value) })} /></label>
              </div>
              <div className="form-actions"><button className="btn btn-primary" type="submit">新增部门</button></div>
            </form>
          )}
        </section>

        <section className="card">
          <h2>学生班级（{classes.length}）</h2>
          {classes.length === 0 ? <p className="muted">暂无班级。批量导入学生时可自动创建，也可在下方手工新增。</p> : (
            <div className="table-wrap">
              <table className="table table-sm">
                <thead><tr><th>学院</th><th>年级</th><th>专业</th><th>班级</th><th>层次</th></tr></thead>
                <tbody>
                  {classes.map((c) => (
                    <tr key={c.id}><td>{c.collegeName}</td><td>{c.grade}</td><td>{c.major}</td><td>{c.name}</td><td>{c.educationLevel === 'postgrad' ? '研究生' : '本科'}</td></tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {isAdmin && (
            <form className="form" onSubmit={addClass}>
              <h3>新增班级</h3>
              <div className="form-grid">
                <label>学院 <span className="req">*</span>
                  <select value={cf.collegeDeptId} onChange={(e) => setCf({ ...cf, collegeDeptId: e.target.value })} required>
                    <option value="">请选择…</option>
                    {colleges.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
                  </select>
                </label>
                <label>培养层次
                  <select value={cf.educationLevel} onChange={(e) => setCf({ ...cf, educationLevel: e.target.value })}>
                    <option value="undergrad">本科</option><option value="postgrad">研究生</option>
                  </select>
                </label>
                <label>年级 <span className="req">*</span><input value={cf.grade} onChange={(e) => setCf({ ...cf, grade: e.target.value })} required placeholder="如 2024" /></label>
                <label>专业 <span className="req">*</span><input value={cf.major} onChange={(e) => setCf({ ...cf, major: e.target.value })} required placeholder="如 计算机科学与技术" /></label>
                <label>班名 <span className="req">*</span><input value={cf.name} onChange={(e) => setCf({ ...cf, name: e.target.value })} required placeholder="如 计算机2401班" /></label>
              </div>
              <div className="form-actions"><button className="btn btn-primary" type="submit">新增班级</button></div>
            </form>
          )}
        </section>
      </div>
    </div>
  );
}
