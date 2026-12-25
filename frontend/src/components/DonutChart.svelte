<script lang="ts">
  let { data = [], unit = '', testid = '' }: {
    data?: { label?: string; value?: number; model?: string; calls?: number; k?: string; v?: number }[];
    unit?: string; testid?: string;
  } = $props();
  const colors = ['#165DFF', '#00B42A', '#FF7D00', '#7B61FF', '#00A6C0', '#F53F3F'];
  let rows = $derived((data || []).map((d) => ({ label: String(d.label ?? d.model ?? d.k ?? '-'), value: Number(d.value ?? d.calls ?? d.v ?? 0) })));
  let total = $derived(rows.reduce((a, b) => a + b.value, 0) || 1);
  let segments = $derived.by(() => {
    let acc = 0;
    return rows.map((r, i) => {
      const frac = r.value / total;
      const start = acc; acc += frac;
      return { ...r, frac, start, color: colors[i % colors.length] };
    });
  });
  const R = 54; const C = 2 * Math.PI * R;
</script>

<div class="chart-box" data-testid={testid || undefined}>
  {#if !rows.length}
    <div class="small muted">暂无分布数据</div>
  {:else}
    <div style="display:flex;gap:18px;align-items:center;flex-wrap:wrap">
      <svg viewBox="0 0 150 150" width="150" height="150" role="img" aria-label="占比环形图">
        <circle cx="75" cy="75" r={R} fill="none" stroke="#F1F3F6" stroke-width="18" />
        {#each segments as s}
          <circle cx="75" cy="75" r={R} fill="none" stroke={s.color} stroke-width="18"
            stroke-dasharray="{(s.frac * C).toFixed(2)} {C.toFixed(2)}"
            stroke-dashoffset="{(-s.start * C).toFixed(2)}"
            transform="rotate(-90 75 75)"><title>{s.label}：{s.value}{unit}</title></circle>
        {/each}
        <text x="75" y="71" text-anchor="middle" font-size="11" fill="#5A6270">合计</text>
        <text x="75" y="89" text-anchor="middle" font-size="14" font-weight="600" fill="#000">{total.toLocaleString()}</text>
      </svg>
      <div class="legend" style="flex-direction:column;gap:6px;margin-top:0">
        {#each segments as s}
          <div><i style="background:{s.color}"></i>{s.label} · {s.value}{unit}（{(s.frac * 100).toFixed(1)}%）</div>
        {/each}
      </div>
    </div>
  {/if}
</div>
