import { get } from 'svelte/store';
import { role } from './stores';

export const API_BASE = '/moma/api/v1';

export class ApiError extends Error {
  status: number;
  code: string;
  requestId: string;
  fields: any[];
  details: any;
  timestamp: string;
  constructor(message: string, opts: Partial<{ status: number; code: string; requestId: string; fields: any[]; details: any; timestamp: string }> = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = opts.status || 0;
    this.code = opts.code || 'INTERNAL';
    this.requestId = opts.requestId || '';
    this.fields = opts.fields || [];
    this.details = opts.details;
    this.timestamp = opts.timestamp || '';
  }
}

export interface Envelope<T = any> {
  requestId: string;
  boundary: any;
  data: T;
}

interface WorkerReply {
  id: number;
  ok?: boolean;
  status?: number;
  requestId?: string;
  text?: string;
  arrayBuffer?: ArrayBuffer;
  contentType?: string;
  error?: string;
}

interface PendingEntry {
  resolve: (v: WorkerReply) => void;
  reject: (e: any) => void;
}

let worker: Worker | null = null;
let requestSeq = 0;
const pending = new Map<number, PendingEntry>();

function abortError(): Error {
  try { return new DOMException('The operation was aborted.', 'AbortError'); }
  catch { const e = new Error('Aborted'); e.name = 'AbortError'; return e; }
}

function getWorker(): Worker | null {
  if (worker) return worker;
  if (typeof Worker === 'undefined') return null;
  try {
    worker = new Worker(new URL('./api.worker.ts', import.meta.url), { type: 'module' });
    worker.onmessage = (event: MessageEvent<WorkerReply>) => {
      const msg = event.data;
      const entry = pending.get(msg.id);
      if (!entry) return;
      pending.delete(msg.id);
      if (msg.error) {
        if (msg.error === 'AbortError') entry.reject(abortError());
        else entry.reject(new ApiError('网络请求失败，请检查服务连接后重试', { code: 'NETWORK_ERROR', requestId: '' }));
      } else {
        entry.resolve(msg);
      }
    };
    worker.onerror = () => {
      for (const [id, entry] of pending) {
        pending.delete(id);
        entry.reject(new ApiError('网络请求失败，请检查服务连接后重试', { code: 'NETWORK_ERROR' }));
      }
    };
  } catch {
    worker = null;
  }
  return worker;
}

async function workerRequest(
  path: string,
  options: { method?: string; headers?: Record<string, string>; body?: string; responseType?: 'text' | 'arraybuffer'; signal?: AbortSignal } = {}
): Promise<WorkerReply> {
  const w = getWorker();
  const absoluteUrl = `${location.origin}${API_BASE}${path}`;
  const id = ++requestSeq;
  if (!w) {
    try {
      const res = await fetch(absoluteUrl, { method: options.method || 'GET', headers: options.headers, body: options.body, signal: options.signal });
      const requestId = res.headers.get('X-Request-Id') || '';
      if (options.responseType === 'arraybuffer') {
        return { id, ok: res.ok, status: res.status, requestId, arrayBuffer: await res.arrayBuffer(), contentType: res.headers.get('Content-Type') || '' };
      }
      return { id, ok: res.ok, status: res.status, requestId, text: await res.text() };
    } catch (err: any) {
      if (err?.name === 'AbortError') throw abortError();
      throw new ApiError('网络请求失败，请检查服务连接后重试', { code: 'NETWORK_ERROR', requestId: '' });
    }
  }
  return new Promise<WorkerReply>((resolve, reject) => {
    if (options.signal?.aborted) { reject(abortError()); return; }
    pending.set(id, { resolve, reject });
    if (options.signal) {
      options.signal.addEventListener('abort', () => {
        try { w.postMessage({ id, type: 'abort' }); } catch {}
      }, { once: true });
    }
    w.postMessage({
      id, type: 'request', url: absoluteUrl, method: options.method || 'GET',
      headers: options.headers || {}, body: options.body, responseType: options.responseType || 'text',
    });
  });
}

export async function apiFetch<T = any>(
  path: string,
  options: RequestInit & { roleOverride?: string } = {}
): Promise<Envelope<T>> {
  const { roleOverride, headers: extraHeaders, signal, ...rest } = options;
  const currentRole = roleOverride || get(role);
  const headers: Record<string, string> = {
    Accept: 'application/json',
    'X-MoMA-Role': currentRole,
    ...(extraHeaders as Record<string, string> | undefined),
  };
  if (rest.body && !(rest.body instanceof FormData)) {
    headers['Content-Type'] = headers['Content-Type'] || 'application/json';
  }
  const reply = await workerRequest(path, {
    method: (rest.method as string) || 'GET',
    headers,
    body: typeof rest.body === 'string' ? rest.body : undefined,
    responseType: 'text',
    signal: signal || undefined,
  });
  const status = reply.status || 0;
  const text = reply.text || '';
  let json: any = null;
  try { json = text ? JSON.parse(text) : null; } catch { json = null; }
  if (!reply.ok || (json && json.error)) {
    const e = json?.error || {};
    throw new ApiError(e.message || `请求失败（HTTP ${status}）`, {
      status,
      code: e.code || 'INTERNAL',
      requestId: json?.requestId || reply.requestId || '',
      fields: e.fields || [],
      details: e.details,
      timestamp: json?.timestamp || '',
    });
  }
  if (!json || typeof json !== 'object') {
    throw new ApiError('响应格式异常', { status, code: 'BAD_RESPONSE', requestId: reply.requestId || '' });
  }
  return json as Envelope<T>;
}

export async function apiJson<T = any>(path: string, method = 'GET', body?: any, extra: RequestInit = {}): Promise<Envelope<T>> {
  return apiFetch<T>(path, {
    method,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    ...extra,
  });
}

export async function apiDownload(path: string, filename: string): Promise<void> {
  const reply = await workerRequest(path, {
    method: 'GET',
    headers: { 'X-MoMA-Role': get(role), Accept: 'text/csv, application/json' },
    responseType: 'arraybuffer',
  });
  if (!reply.ok) {
    let msg = `导出失败（HTTP ${reply.status}）`;
    let requestId = reply.requestId || '';
    try {
      const text = new TextDecoder().decode(reply.arrayBuffer || new ArrayBuffer(0));
      const j = JSON.parse(text);
      msg = j?.error?.message || msg;
      requestId = j?.requestId || requestId;
    } catch {}
    throw new ApiError(msg + (requestId ? `（requestId: ${requestId}）` : ''), { status: reply.status, requestId });
  }
  const blob = new Blob([reply.arrayBuffer || new ArrayBuffer(0)], { type: reply.contentType || 'text/csv' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url; a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function listOf<T = any>(data: any): T[] {
  if (Array.isArray(data)) return data;
  if (data && Array.isArray(data.items)) return data.items;
  if (data && Array.isArray(data.list)) return data.list;
  return [];
}
