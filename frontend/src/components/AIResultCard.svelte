<script lang="ts">
  import type { Snippet } from 'svelte';
  let { result = null, testid = '', title = '', children }: { result?: any; testid?: string; title?: string; children?: Snippet } = $props();

  let usage = $derived(result?.usage || {});
  let model = $derived(result?.model || result?.modelReturned || result?.actualModel || result?.modelRequested || '-');
  let latency = $derived(result?.latencyMs ?? result?.ttftMs ?? '-');
  let totalTokens = $derived(result?.totalTokens ?? usage?.totalTokens ?? usage?.total_tokens ?? result?.tokens ?? '-');
  let promptTokens = $derived(result?.promptTokens ?? usage?.promptTokens ?? usage?.prompt_tokens ?? '-');
  let completionTokens = $derived(result?.completionTokens ?? usage?.completionTokens ?? usage?.completion_tokens ?? '-');
  let status = $derived(result?.status || (result?.degraded ? 'degraded' : result?.available === false ? 'error' : 'ok'));
  let degraded = $derived(Boolean(result?.degraded));
  let needsReview = $derived(result?.needsReview === undefined ? true : Boolean(result.needsReview));
  let boundary = $derived(result?.boundary?.label || '演示数据 · 2026-12 · 真实模型推理 · 需人工复核');
  let statusLabel = $derived(status === 'ok' ? '成功' : status === 'degraded' ? '降级' : status === 'error' ? '失败' : status);
</script>

<div class="ai-card" data-testid={testid || undefined}>
  {#if title}<div class="card-title" style="margin-bottom:8px">{title}</div>{/if}
  {#if children}{@render children()}{/if}
  <div class="ai-meta">
    <span>实际模型 <b>{model}</b></span>
    <span>耗时 <b>{latency}{latency === '-' ? '' : 'ms'}</b></span>
    <span>Token <b>{totalTokens}</b>{#if promptTokens !== '-'}（输入 {promptTokens} / 输出 {completionTokens}）{/if}</span>
    <span>状态 <b>{statusLabel}</b></span>
    <span>降级 <b>{degraded ? '是' : '否'}</b></span>
    {#if degraded && result?.degradedReason}<span>降级原因 <b>{result.degradedReason}</b></span>{/if}
    <span>需人工复核 <b>{needsReview ? '是' : '否'}</b></span>
    <span>边界 <b>{boundary}</b></span>
  </div>
</div>
