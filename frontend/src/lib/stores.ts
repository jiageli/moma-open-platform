import { writable, get } from 'svelte/store';

export type RoleCode = 'platform_admin' | 'ops' | 'developer' | 'guest';

export const ROLE_OPTIONS: { code: RoleCode; label: string; level: number; desc: string }[] = [
  { code: 'platform_admin', label: '平台管理员', level: 4, desc: '平台级配置、账号风控封禁、并发等级调整、大额充值审核' },
  { code: 'ops', label: '运营人员', level: 3, desc: '资源运营、供应商纳管、质量处置、全局路由权重与黑名单' },
  { code: 'developer', label: '应用开发者', level: 2, desc: '调用模型服务、管理自身应用与密钥、查看使用统计' },
  { code: 'guest', label: '访客', level: 1, desc: '仅浏览公开的模型服务信息' },
];

function initialRole(): RoleCode {
  try {
    const saved = sessionStorage.getItem('moma-role');
    if (saved === 'platform_admin' || saved === 'ops' || saved === 'developer' || saved === 'guest') return saved;
  } catch {}
  return 'platform_admin';
}
export const role = writable<RoleCode>(initialRole());
try {
  role.subscribe((v) => { try { sessionStorage.setItem('moma-role', v); } catch {} });
} catch {}
export const route = writable<{ path: string; query: string }>({ path: '/', query: '' });
export const mobileNavOpen = writable(false);
export const metaInfo = writable<any>(null);

export interface ToastItem { id: number; message: string; type: 'success' | 'error' | 'warning' | 'info'; }
export const toasts = writable<ToastItem[]>([]);
let toastSeq = 0;

export function toast(message: string, type: 'success' | 'error' | 'warning' | 'info' = 'success') {
  const id = ++toastSeq;
  toasts.update((arr) => [...arr, { id, message, type }].slice(-4));
  setTimeout(() => {
    toasts.update((arr) => arr.filter((t) => t.id !== id));
  }, 3000);
}

export interface SessionKey { id: string; apiKey: string; signingSecret: string; name?: string; }
export const sessionKey = writable<SessionKey | null>(null);
export function setSessionKey(v: SessionKey | null) { sessionKey.set(v); }
export function getSessionKey() { return get(sessionKey); }

export function roleLabel(code: RoleCode): string {
  return ROLE_OPTIONS.find((r) => r.code === code)?.label || code;
}
