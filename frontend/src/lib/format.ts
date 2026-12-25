export function fmtDate(v: any): string {
  if (!v) return '-';
  const s = String(v);
  if (/^\d{4}-\d{2}-\d{2}/.test(s)) return s.replace('T', ' ').replace(/\..*$/, '').slice(0, 19);
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return s;
  return d.toLocaleString('zh-CN', { hour12: false }).replace(/\//g, '-');
}
export function fmtNum(v: any): string {
  if (v === null || v === undefined || v === '') return '-';
  const n = Number(v);
  if (!Number.isFinite(n)) return String(v);
  return n.toLocaleString('en-US');
}
export function fmtCompact(v: any): string {
  const n = Number(v || 0);
  if (Math.abs(n) >= 1e8) return (n / 1e8).toFixed(2) + '亿';
  if (Math.abs(n) >= 1e4) return (n / 1e4).toFixed(1) + '万';
  return fmtNum(n);
}
export function pct(v: any): string {
  const n = Number(v);
  if (!Number.isFinite(n)) return '-';
  return (n > 1 ? n : n * 100).toFixed(1) + '%';
}
export function errText(e: any): string {
  if (!e) return '操作失败';
  let msg = e.message || String(e);
  if (Array.isArray(e.fields) && e.fields.length) {
    const detail = e.fields.map((f: any) => f?.message || f?.field || '').filter(Boolean).join('；');
    if (detail && !msg.includes(detail)) msg += `：${detail}`;
  }
  const rid = e.requestId ? `（requestId: ${e.requestId}）` : '';
  return msg + rid;
}
export function statusClass(s: string): string {
  const v = String(s || '');
  if (['公开上线', '启用', '可用', '已完成', 'completed', '通过', '已通过', '部署成功', '正常', '有效', '已保存', 'ok', '已处置', '已发布'].includes(v)) return 'success';
  if (['灰度', '执行中', '部署中', 'working', 'running', '处理中', '主供应商', '备用供应商', '将部署'].includes(v)) return 'primary';
  if (['即将下线', '待审批', '待处理', '待部署', 'queued', '待校验', '握手中', 'warning'].includes(v)) return 'warning';
  if (['下线', '停用', '不可用', '失败', '驳回', '已驳回', 'failed', '部署失败', '不可用/失败'].includes(v)) return 'error';
  return 'neutral';
}
export function statusText(s: string): string {
  const map: Record<string, string> = {
    submitted: '已接收', working: '执行中', completed: '已完成', failed: '失败', canceled: '已取消',
    queued: '排队中', running: '执行中', ok: '成功', degraded: '降级', error: '失败',
  };
  return map[String(s)] || String(s || '-');
}
