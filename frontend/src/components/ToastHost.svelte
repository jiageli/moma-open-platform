<script lang="ts">
  import { toasts } from '../lib/stores';
</script>

<div class="toast-host" aria-live="polite" aria-atomic="true">
  {#each $toasts as t (t.id)}
    <div class="toast-item {t.type}" data-testid="toast" role="status">{t.message}</div>
  {/each}
</div>
