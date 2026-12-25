<script lang="ts">
  import { statusClass, statusText } from '../lib/format';
  let { status, label }: { status: string; label?: string } = $props();
</script>

<span class="status-tag {statusClass(status)}"><i class="s-dot" aria-hidden="true"></i>{label ?? statusText(status)}</span>
