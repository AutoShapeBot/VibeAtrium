import React, { useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { useAuth } from '../auth';

export default function Login() {
  const { login, site } = useAuth();
  const nav = useNavigate();
  const loc = useLocation() as any;
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr('');
    setBusy(true);
    try {
      await login(username.trim(), password);
      const next = new URLSearchParams(loc.search).get('next');
      const from = loc.state?.from;
      const safe = (v: any) => v && typeof v === 'string' && v.startsWith('/') && !v.startsWith('//');
      const target = safe(next) ? next : safe(from) ? from : '/';
      if (target.startsWith('/oauth2/')) {
        window.location.assign(target);
      } else {
        nav(target, { replace: true });
      }
    } catch (e: any) {
      setErr(e.message || '登录失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="login-page">
      <div className="login-card">
        <div className="login-brand">
          <span className="brand-mark lg">VA</span>
          <div>
            <h1>{site.siteName || 'VibeAtrium'}</h1>
            <p>一个大厅、一张通行证，装下校内所有自建应用</p>
          </div>
        </div>
        <form onSubmit={submit} className="form">
          <label>
            登录账号
            <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" placeholder="用户名 / 工号" required autoFocus />
          </label>
          <label>
            密码
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" placeholder="请输入密码" required />
          </label>
          {err && <div className="alert alert-error">{err}</div>}
          <button className="btn btn-primary btn-block" disabled={busy}>{busy ? '登录中…' : '登录'}</button>
        </form>
        <p className="login-hint">登录即表示同意平台按内部管理规定记录访问日志。</p>
      </div>
    </div>
  );
}
