<script lang="ts">
  import type { Snippet } from 'svelte';
  let {
    open = false, title = '', onclose = () => {}, wide = false, testid = 'drawer',
    children, footer,
  }: {
    open?: boolean; title?: string; onclose?: () => void; wide?: boolean; testid?: string;
    children?: Snippet; footer?: Snippet;
  } = $props();

  let panel: HTMLElement | undefined = $state();

  $effect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.preventDefault(); onclose(); } };
    document.addEventListener('keydown', onKey);
    const prev = document.activeElement as HTMLElement | null;
    queueMicrotask(() => panel?.focus());
    return () => {
      document.removeEventListener('keydown', onKey);
      try { prev?.focus?.(); } catch {}
    };
  });
</script>

{#if open}
  <div class="drawer-overlay" role="presentation" onclick={onclose}></div>
  <aside class="drawer-panel {wide ? 'wide' : ''}" role="dialog" aria-modal="true" aria-label={title} tabindex="-1"
         bind:this={panel} data-testid={testid}>
    <div class="drawer-head">
      <h3>{title}</h3>
      <button class="close-btn" type="button" aria-label="关闭抽屉" onclick={onclose}>×</button>
    </div>
    <div class="drawer-body">
      {#if children}{@render children()}{/if}
    </div>
    {#if footer}
      <div class="drawer-foot">{@render footer()}</div>
    {/if}
  </aside>
{/if}
