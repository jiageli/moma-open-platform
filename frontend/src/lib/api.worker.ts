/// <reference lib="webworker" />
interface WorkerRequest {
  id: number;
  type?: 'request' | 'abort';
  url?: string;
  method?: string;
  headers?: Record<string, string>;
  body?: string;
  responseType?: 'text' | 'arraybuffer';
}

const controllers = new Map<number, AbortController>();
const ctx = self as unknown as DedicatedWorkerGlobalScope;

ctx.onmessage = async (event: MessageEvent<WorkerRequest>) => {
  const msg = event.data;
  if (!msg || typeof msg.id !== 'number') return;
  if (msg.type === 'abort') {
    controllers.get(msg.id)?.abort();
    return;
  }
  const controller = new AbortController();
  controllers.set(msg.id, controller);
  try {
    const res = await fetch(msg.url || '', {
      method: msg.method || 'GET',
      headers: msg.headers || {},
      body: msg.body,
      signal: controller.signal,
    });
    const requestId = res.headers.get('X-Request-Id') || res.headers.get('x-request-id') || '';
    if (msg.responseType === 'arraybuffer') {
      const buffer = await res.arrayBuffer();
      ctx.postMessage(
        { id: msg.id, ok: res.ok, status: res.status, requestId, arrayBuffer: buffer, contentType: res.headers.get('Content-Type') || '' },
        [buffer]
      );
    } else {
      const text = await res.text();
      ctx.postMessage({ id: msg.id, ok: res.ok, status: res.status, requestId, text });
    }
  } catch (err: any) {
    ctx.postMessage({ id: msg.id, error: err?.name === 'AbortError' ? 'AbortError' : 'NETWORK_ERROR' });
  } finally {
    controllers.delete(msg.id);
  }
};
