<script lang="ts">
  let { title = '暂无数据', desc = '当前条件下没有可展示的记录。', actionLabel = '', onaction = undefined, icon = '▤' }: {
    title?: string; desc?: string; actionLabel?: string; onaction?: () => void; icon?: string;
  } = $props();
</script>

<div class="empty-state" data-testid="empty-state">
  <div class="empty-ic" aria-hidden="true">{icon}</div>
  <div class="empty-title">{title}</div>
  <div class="empty-desc">{desc}</div>
  {#if actionLabel && onaction}
    <button class="btn sm primary" type="button" onclick={onaction}>{actionLabel}</button>
  {/if}
</div>
