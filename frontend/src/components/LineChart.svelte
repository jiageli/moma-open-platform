<script lang="ts">
  let { data = [], height = 190, color = '#165DFF', unit = '', testid = '' }: {
    data?: { label?: string; value?: number; k?: string; v?: number; day?: string; tokens?: number }[];
    height?: number; color?: string; unit?: string; testid?: string;
  } = $props();

  let points = $derived((data || []).map((d, i) => ({ label: String(d.label ?? d.k ?? d.day ?? i + 1), value: Number(d.value ?? d.v ?? d.tokens ?? 0) })));
  let maxV = $derived(Math.max(1, ...points.map((p) => p.value)) * 1.1);
  let minV = $derived(Math.min(0, ...points.map((p) => p.value)));
  let W = 620; let H = 190; let PL = 46; let PR = 18; let PT = 18; let PB = 34;
  let coords = $derived(points.map((p, i) => {
    const x = points.length <= 1 ? PL + (W - PL - PR) / 2 : PL + (i * (W - PL - PR)) / (points.length - 1);
    const y = PT + (1 - (p.value - minV) / (maxV - minV || 1)) * (H - PT - PB);
    return { ...p, x, y };
  }));
  let poly = $derived(coords.map((p) => `${p.x},${p.y}`).join(' '));
  let area = $derived(coords.length ? `${PL},${H - PB} ${poly} ${coords[coords.length - 1].x},${H - PB}` : '');
  let ticks = $derived([0, 0.5, 1].map((r) => ({ y: PT + r * (H - PT - PB), v: Math.round(maxV - r * (maxV - minV)) })));
</script>

<div class="chart-box" data-testid={testid || undefined}>
  {#if !points.length}
    <div class="small muted" style="padding:16px 0">暂无趋势数据</div>
  {:else}
    <svg viewBox="0 0 {W} {H}" role="img" aria-label="趋势折线图" style="width:100%;height:{height}px;max-height:{height}px">
      {#each ticks as t}
        <line x1={PL} x2={W - PR} y1={t.y} y2={t.y} stroke="#E5E6EB" stroke-width="1" />
        <text x={PL - 8} y={t.y + 4} text-anchor="end" font-size="10" fill="#5A6270">{t.v}{unit}</text>
      {/each}
      {#if area}<polygon points={area} fill={color} opacity="0.08" />{/if}
      <polyline points={poly} fill="none" stroke={color} stroke-width="2.2" stroke-linejoin="round" stroke-linecap="round" />
      {#each coords as p, i}
        <circle cx={p.x} cy={p.y} r="3" fill="#fff" stroke={color} stroke-width="2"><title>{p.label}：{p.value}{unit}</title></circle>
        {#if i === 0 || i === coords.length - 1 || coords.length <= 8 || i % Math.ceil(coords.length / 8) === 0}
          <text x={p.x} y={H - 12} text-anchor="middle" font-size="10" fill="#5A6270">{p.label}</text>
        {/if}
      {/each}
    </svg>
  {/if}
</div>
