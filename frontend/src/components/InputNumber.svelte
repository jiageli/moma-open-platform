<script lang="ts">
  let {
    value = $bindable(0), min = 0, max = 999999999, step = 1, unit = '', testid = '',
    label = '', disabled = false, size = '', placeholder = '',
  }: {
    value?: number | null; min?: number; max?: number; step?: number; unit?: string; testid?: string;
    label?: string; disabled?: boolean; size?: string; placeholder?: string;
  } = $props();

  function clamp(n: number): number {
    if (!Number.isFinite(n)) n = min;
    return Math.min(max, Math.max(min, n));
  }
  function set(n: number) {
    if (disabled) return;
    value = clamp(n);
  }
  function onInput(e: Event) {
    const raw = (e.currentTarget as HTMLInputElement).value;
    if (raw === '') { value = min; return; }
    const n = Number(raw);
    if (Number.isFinite(n)) value = clamp(n);
  }
  function onKey(e: KeyboardEvent) {
    if (e.key === 'ArrowUp') { e.preventDefault(); set(Number(value || min) + step); }
    if (e.key === 'ArrowDown') { e.preventDefault(); set(Number(value || min) - step); }
  }
  let current = $derived(Number(value ?? min));
</script>

<div class="input-number {size}">
  <button class="num-btn" type="button" aria-label="减少{label || '数值'}" disabled={disabled || current <= min} onclick={() => set(current - step)}>−</button>
  <input
    class="num-input" type="number" inputmode="decimal" {placeholder} {disabled}
    data-testid={testid || undefined} aria-label={label || undefined}
    min={min} max={max} step={step} value={current}
    oninput={onInput} onkeydown={onKey}
  />
  {#if unit}<span class="num-unit">{unit}</span>{/if}
  <button class="num-btn" type="button" aria-label="增加{label || '数值'}" disabled={disabled || current >= max} onclick={() => set(current + step)}>＋</button>
</div>
