<script lang="ts">
  let { data = [], unit = '', color = '#165DFF', testid = '' }: {
    data?: { label?: string; value?: number; k?: string; v?: number; supplier?: string; credits?: number; model?: string; calls?: number }[];
    unit?: string; color?: string; testid?: string;
  } = $props();
  let rows = $derived((data || []).map((d) => ({ label: String(d.label ?? d.k ?? d.supplier ?? d.model ?? '-'), value: Number(d.value ?? d.v ?? d.credits ?? d.calls ?? 0) })));
  let maxV = $derived(Math.max(1, ...rows.map((r) => r.value)));
</script>

<div data-testid={testid || undefined}>
  {#if !rows.length}
    <div class="small muted">暂无排行数据</div>
  {:else}
    {#each rows as r}
      <div class="bar-row">
        <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap" title={r.label}>{r.label}</span>
        <div class="bar-track"><div class="bar-fill" style="width:{(r.value / maxV) * 100}%;background:{color}"></div></div>
        <span class="mono" style="text-align:right">{r.value}{unit}</span>
      </div>
    {/each}
  {/if}
</div>
