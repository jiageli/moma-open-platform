<script lang="ts">
  import { toast } from '../lib/stores';
  let { code = '', title = '', language = '', testid = '' }: { code?: string; title?: string; language?: string; testid?: string } = $props();
  async function copy() {
    try {
      if (navigator.clipboard?.writeText) { await navigator.clipboard.writeText(code); toast('已复制到剪贴板'); }
      else {
        const ta = document.createElement('textarea');
        ta.value = code; document.body.appendChild(ta); ta.select();
        const ok = document.execCommand('copy'); ta.remove();
        if (ok) toast('已复制到剪贴板'); else toast('复制失败，请手动选择文本复制', 'error');
      }
    } catch { toast('复制失败，请检查浏览器剪贴板权限', 'error'); }
  }
</script>

<div class="code-block with-copy" data-testid={testid || undefined} aria-label={title || '代码示例'}>{code}<button class="code-copy" type="button" aria-label="复制代码" onclick={copy}>复制</button></div>
