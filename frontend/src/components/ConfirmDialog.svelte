<script lang="ts">
  let {
    open = false, title = '确认操作', message = '', confirmText = '确认', cancelText = '取消',
    danger = false, loading = false, onconfirm = () => {}, oncancel = () => {}, children,
  }: {
    open?: boolean; title?: string; message?: string; confirmText?: string; cancelText?: string;
    danger?: boolean; loading?: boolean; onconfirm?: () => void; oncancel?: () => void; children?: any;
  } = $props();

  $effect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') oncancel(); };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  });
</script>

{#if open}
  <div class="overlay" role="presentation" onclick={(e) => { if (e.target === e.currentTarget && !loading) oncancel(); }}>
    <div class="modal-panel sm" role="alertdialog" aria-modal="true" aria-label={title} data-testid="confirm-dialog" onclick={(e) => e.stopPropagation()}>
      <div class="modal-head">
        <h3>{title}</h3>
        <button class="close-btn" type="button" aria-label="关闭确认弹窗" onclick={oncancel} disabled={loading}>×</button>
      </div>
      <div class="modal-body">
        {#if message}<p>{message}</p>{/if}
        {#if children}{@render children()}{/if}
      </div>
      <div class="modal-foot">
        <button class="btn" type="button" onclick={oncancel} disabled={loading}>{cancelText}</button>
        <button class="btn {danger ? 'danger' : 'primary'}" type="button" onclick={onconfirm} disabled={loading}>
          {#if loading}<span class="spinner" aria-hidden="true"></span>{/if}{confirmText}
        </button>
      </div>
    </div>
  </div>
{/if}
