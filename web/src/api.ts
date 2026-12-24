import { notify } from './ui';

export function getCookie(name: string): string {
  const m = document.cookie.match(new RegExp('(?:^|; )' + name + '=([^;]*)'));
  return m ? decodeURIComponent(m[1]) : '';
}

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(message: string, status: number, code: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

type Opts = { method?: string; body?: any; form?: FormData };

export async function api<T = any>(path: string, opts: Opts = {}): Promise<T> {
  const headers: Record<string, string> = { 'X-CSRF-Token': getCookie('va_csrf') };
  let body: BodyInit | undefined;
  if (opts.form) {
    body = opts.form;
  } else if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    body = JSON.stringify(opts.body);
  }
  const res = await fetch('/api/v1' + path, {
    method: opts.method || (opts.body !== undefined || opts.form ? 'POST' : 'GET'),
    headers,
    body,
    credentials: 'same-origin',
  });
  const text = await res.text();
  let json: any = {};
  try { json = text ? JSON.parse(text) : {}; } catch { /* ignore */ }
  if (!res.ok) {
    throw new ApiError(json?.error?.message || `请求失败 (${res.status})`, res.status, json?.error?.code || 'error');
  }
  return json.data as T;
}

export async function downloadFile(path: string) {
  const res = await fetch('/api/v1' + path, { credentials: 'same-origin' });
  if (!res.ok) {
    let msg = '下载失败';
    try { const j = await res.json(); msg = j?.error?.message || msg; } catch { /* ignore */ }
    notify(msg, 'error');
    return;
  }
  const blob = await res.blob();
  const cd = res.headers.get('Content-Disposition') || '';
  let name = 'download';
  const star = cd.match(/filename\*=UTF-8''([^;]+)/i);
  const plain = cd.match(/filename="?([^";]+)"?/i);
  if (star) name = decodeURIComponent(star[1]);
  else if (plain) name = plain[1];
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

export const STATUS_LABEL: Record<string, string> = {
  draft: '草稿', pending: '待审核', rejected: '已驳回', published: '已发布',
  maintenance: '维护中', offline: '已下线', expired: '已过期', archived: '已归档',
};

export const AUTH_MODE_LABEL: Record<string, string> = { sso: '统一登录 (SSO)', listed: '仅登记（临时入口）' };

export const IDENTITY_LABEL: Record<string, string> = { staff: '教职工', undergrad: '本科生', postgrad: '研究生' };

export const ROLE_LABEL: Record<string, string> = { user: '普通用户', platform_admin: '平台管理员', auditor: '审计员' };

export function fmtTime(v?: string | null): string {
  if (!v) return '—';
  const d = new Date(v);
  if (isNaN(d.getTime())) return v;
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}
