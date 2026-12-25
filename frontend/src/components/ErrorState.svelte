<script lang="ts">
  let { message = '加载失败', requestId = '', onretry = undefined }: {
    message?: string; requestId?: string; onretry?: () => void;
  } = $props();
</script>

<div class="error-state" data-testid="error-state" role="alert">
  <div class="error-title">请求失败</div>
  <div>{message}</div>
  {#if requestId}<div class="error-meta">requestId: {requestId}</div>{/if}
  {#if onretry}
    <button class="btn sm" type="button" data-testid="retry" onclick={onretry}>重试</button>
  {/if}
</div>
