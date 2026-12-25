<script lang="ts">
  let { scores = { tech: 0, effect: 0, safety: 0, stability: 0 }, labels = ['技术性能', '推理效果', '安全与合规', '服务稳定性'], testid = '' }: {
    scores?: { tech: number; effect: number; safety: number; stability: number }; labels?: string[]; testid?: string;
  } = $props();
  const cx = 160, cy = 132, R = 90;
  let values = $derived([scores.tech, scores.effect, scores.safety, scores.stability].map((v) => Math.max(0, Math.min(100, Number(v) || 0))));
  function pt(i: number, frac: number) {
    const ang = (-90 + i * 90) * Math.PI / 180;
    return [cx + Math.cos(ang) * R * frac, cy + Math.sin(ang) * R * frac];
  }
  let rings = $derived([0.25, 0.5, 0.75, 1].map((f) => [0, 1, 2, 3].map((i) => pt(i, f).join(',')).join(' ')));
  let dataPoly = $derived(values.map((v, i) => pt(i, v / 100).join(',')).join(' '));
  let axes = $derived(labels.map((l, i) => {
    const [x, y] = pt(i, 1.18);
    const [ax, ay] = pt(i, 1);
    return { l, x, y, ax, ay };
  }));
  let dots = $derived(values.map((v, i) => { const [x, y] = pt(i, v / 100); return { x, y, v, l: labels[i] }; }));
</script>

<div class="chart-box" data-testid={testid || undefined}>
  <svg viewBox="0 0 320 270" width="320" height="270" role="img" aria-label="四维能力评估雷达图" style="max-width:100%;height:auto">
    {#each rings as ring}
      <polygon points={ring} fill="none" stroke="#E5E6EB" stroke-width="1" />
    {/each}
    {#each axes as a}
      <line x1={cx} y1={cy} x2={a.ax} y2={a.ay} stroke="#E5E6EB" stroke-width="1" />
      <text x={a.x} y={a.y + 4} text-anchor="middle" font-size="11" fill="#4F5765">{a.l}</text>
    {/each}
    <polygon points={dataPoly} fill="#165DFF" fill-opacity="0.16" stroke="#165DFF" stroke-width="2" />
    {#each dots as d}
      <circle cx={d.x} cy={d.y} r="3.5" fill="#165DFF"><title>{d.l}：{d.v}</title></circle>
    {/each}
    {#each values as v, i}
      <text x={pt(i, 0.58)[0]} y={pt(i, 0.58)[1] + 4} text-anchor="middle" font-size="10" fill="#0940D9" font-weight="600">{v}</text>
    {/each}
  </svg>
</div>
