<script lang="ts">
  import type { Snippet } from 'svelte';
  let {
    open = false, title = '', onclose = () => {}, size = '', testid = 'modal',
    children, footer,
  }: {
    open?: boolean; title?: string; onclose?: () => void; size?: string; testid?: string;
    children?: Snippet; footer?: Snippet;
  } = $props();

  let panel: HTMLDivElement | undefined = $state();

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
  <div class="overlay" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) onclose(); }}>
    <div class="modal-panel {size}" role="dialog" aria-modal="true" aria-label={title} tabindex="-1"
         bind:this={panel} data-testid={testid} onclick={(e) => e.stopPropagation()}>
      <div class="modal-head">
        <h3>{title}</h3>
        <button class="close-btn" type="button" aria-label="关闭弹窗" onclick={onclose}>×</button>
      </div>
      <div class="modal-body">
        {#if children}{@render children()}{/if}
      </div>
      {#if footer}
        <div class="modal-foot">{@render footer()}</div>
      {/if}
    </div>
  </div>
{/if}
