import { get } from 'svelte/store';
import { route } from './stores';
import { normalizePath } from './routes';

export function navigate(path: string) {
  const p = normalizePath(path);
  const current = get(route);
  if (current.path === p) {
    window.scrollTo({ top: 0, behavior: 'auto' });
    return;
  }
  const url = '/moma' + (p === '/' ? '/' : p);
  history.pushState({ path: p }, '', url);
  route.set({ path: p, query: location.search || '' });
  window.scrollTo({ top: 0, behavior: 'auto' });
}

export function initRouter() {
  const sync = () => {
    route.set({ path: normalizePath(location.pathname), query: location.search || '' });
  };
  sync();
  window.addEventListener('popstate', sync);
  return () => window.removeEventListener('popstate', sync);
}
