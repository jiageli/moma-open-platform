<script lang="ts">
  let { text = '正在加载…' }: { text?: string } = $props();
</script>

<div class="loading-state" data-testid="loading-state" role="status">
  <span class="spinner" aria-hidden="true"></span><span>{text}</span>
</div>
