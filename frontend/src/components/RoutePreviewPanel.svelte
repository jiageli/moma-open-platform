<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { errText, fmtDate } from '../lib/format';
  import AIResultCard from './AIResultCard.svelte';
  import ErrorState from './ErrorState.svelte';

  let {
    inputTestId = 'intent-input', runTestId = 'intent-run', resultTestId = 'intent-result',
    title = '意图识别与路由预演', defaultInput = '水稻叶片出现黄斑，如何判断病害并施肥？',
  }: {
    inputTestId?: string; runTestId?: string; resultTestId?: string; title?: string; defaultInput?: string;
  } = $props();

  let input = $state(defaultInput);
  let pref = $state<any>(null);
  let result = $state<any>(null);
  let loading = $state(false);
  let error = $state('');
  let errorRequestId = $state('');
  let history = $state<any[]>([]);
  let historyLoading = $state(false);

  let confPct = $derived(result ? Math.round(Number(result.confidence || 0) * 100) : 0);
  let l1Label = $derived(result ? ({ agent: '智能体', model: '模型', tool: '工具' }[result.l1Type] || result.l1Type) : '-');

  async function loadPref() {
    try { const res = await apiJson<any>('/routing/preferences'); pref = res.data; } catch { pref = null; }
  }
  async function loadHistory() {
    historyLoading = true;
    try {
      const res = await apiJson<any>('/ai/runs?kind=intent_route&pageSize=6');
      history = listOf(res.data);
    } catch { history = []; }
    finally { historyLoading = false; }
  }

  $effect(() => { loadPref(); loadHistory(); });

  async function run() {
    if (!input.trim()) { error = '请输入自然语言请求内容'; errorRequestId = ''; return; }
    loading = true; error = ''; errorRequestId = '';
    try {
      const body: any = { input: input.trim() };
      if (pref?.id) body.preferenceId = pref.id;
      const res = await apiJson<any>('/routing/preview', 'POST', body);
      result = res.data;
      loadHistory();
    } catch (e: any) {
      error = e?.message || '路由预演失败';
      errorRequestId = e?.requestId || '';
    } finally { loading = false; }
  }

  function fillHistory(h: any) {
    input = h?.inputExcerpt || input;
    if (h?.recommendedModel) {
      result = {
        intent: h.intent, confidence: h.confidence, l1Type: h.l1Type, recommendedModel: h.recommendedModel,
        candidates: h.candidates || [], ruleCandidates: h.candidates || [], reason: h.reason,
        status: h.status, degraded: h.degraded, degradedReason: h.degradedReason, needsReview: h.needsReview,
        boundary: h.boundary, model: h.modelReturned, latencyMs: h.latencyMs,
        usage: { totalTokens: h.totalTokens, promptTokens: h.promptTokens, completionTokens: h.completionTokens },
        aiRunId: h.id,
      };
    }
  }
</script>

<div class="card" data-testid="route-preview">
  <div class="card-head">
    <div>
      <div class="card-title">{title}</div>
      <div class="card-sub">规则先给出候选能力/模型，真实 AI 补充意图分类、置信度与路由依据；AI 仅提供建议，不自动保存配置，不执行外部智能体或工具调用。</div>
    </div>
    <span class="tag blue">真实模型推理</span>
  </div>
  <div class="card" style="background:var(--color-bg-surface);margin-bottom:12px;padding:12px">
    <div class="small bold" style="margin-bottom:6px">当前路由配置（来自已保存偏好）</div>
    {#if pref}
      <div class="row small" style="gap:8px 16px">
        <span>策略：<b>{pref.strategy || '均衡'}</b></span>
        <span>备用模型：<b>{pref.fallbackModel || '-'}</b></span>
        <span>供应商排序：<b>{pref.providerSort || '-'}</b></span>
        <span>ZDR：<b>{pref.zdrOnly ? '仅 ZDR' : '不限制'}</b></span>
        <span>缓存：<b>{pref.cacheEnabled ? '开启' : '关闭'}</b></span>
        <span>白名单模式：<b>{pref.whitelistMode || 'none'}</b></span>
      </div>
    {:else}
      <div class="small muted">未读取到路由偏好，将按后端默认策略进行规则候选与预演。</div>
    {/if}
  </div>
  <div class="row" style="align-items:stretch">
    <textarea class="textarea grow" rows="2" data-testid={inputTestId} placeholder="输入自然语言请求，例如：水稻叶片出现黄斑，如何判断病害并施肥？"
              aria-label="路由预演输入" bind:value={input} disabled={loading}></textarea>
    <button class="btn primary" type="button" data-testid={runTestId} onclick={run} disabled={loading || !input.trim()}>
      {#if loading}<span class="spinner" aria-hidden="true"></span>执行中…{:else}执行路由预演{/if}
    </button>
  </div>
  {#if error}
    <div style="margin-top:12px"><ErrorState message={error} requestId={errorRequestId} onretry={run} /></div>
  {/if}
  {#if loading}
    <div class="loading-state" style="margin-top:12px" data-testid="loading-state"><span class="spinner"></span>正在调用真实模型进行意图识别与路由预演…</div>
  {/if}
  {#if result}
    <div style="margin-top:12px">
      <AIResultCard result={result} testid={resultTestId}>
        <div class="grid g2" style="margin-bottom:10px">
          <div class="card" style="background:var(--color-bg-surface);padding:12px">
            <div class="small muted">意图 / 置信度</div>
            <div style="font-weight:600;font-size:15px;margin-top:2px">{result.intentName || result.intent || '-'} · {confPct}%</div>
            <div class="small muted" style="margin-top:2px">意图标识：{result.intent || '-'}</div>
          </div>
          <div class="card" style="background:var(--color-bg-surface);padding:12px">
            <div class="small muted">一级路由（能力类型）</div>
            <div style="font-weight:600;font-size:15px;margin-top:2px">{l1Label} · {result.targetCapability || '-'}</div>
            <div class="small muted" style="margin-top:2px">备选能力：{result.backupCapability || '-'}</div>
          </div>
        </div>
        <div class="alert" style="margin-bottom:10px">
          <div>
            <div><b>推荐模型：</b>{result.recommendedModel || '-'}</div>
            <div style="margin-top:4px"><b>决策依据：</b>{result.reason || '-'}</div>
            {#if result.degraded}
              <div style="margin-top:4px"><b>降级说明：</b>{result.degradedReason || 'AI 分类未完成，已保留规则候选结果'}</div>
            {/if}
            <div style="margin-top:4px" class="small">AI 建议需人工复核；未执行任何外部智能体/工具调用，未自动修改路由配置。</div>
          </div>
        </div>
        <div class="grid g2" style="margin-bottom:0">
          <div>
            <div class="small bold" style="margin-bottom:6px">候选模型评分（AI）</div>
            {#if (result.candidates || []).length}
              <div class="table-wrap"><table class="data-table compact" style="min-width:420px">
                <thead><tr><th>模型</th><th>评分</th><th>评分依据</th></tr></thead>
                <tbody>{#each result.candidates || [] as c}<tr><td class="mono">{c.modelId || c.model || '-'}</td><td class="cell-num">{c.score ?? '-'}</td><td>{c.reason || '-'}</td></tr>{/each}</tbody>
              </table></div>
            {:else}<div class="small muted">暂无 AI 候选评分</div>{/if}
          </div>
          <div>
            <div class="small bold" style="margin-bottom:6px">规则候选（始终返回）</div>
            {#if (result.ruleCandidates || []).length}
              <div class="table-wrap"><table class="data-table compact" style="min-width:360px">
                <thead><tr><th>模型</th><th>规则分</th><th>依据</th></tr></thead>
                <tbody>{#each result.ruleCandidates || [] as c}<tr><td class="mono">{c.modelId || c.model || '-'}</td><td class="cell-num">{c.score ?? '-'}</td><td>{c.reason || '-'}</td></tr>{/each}</tbody>
              </table></div>
            {:else}<div class="small muted">暂无规则候选</div>{/if}
          </div>
        </div>
        {#if result.aiRunId}<div class="hint">结果已写入 AI 运行记录（aiRunId: {result.aiRunId}），可在下方历史中查看。</div>{/if}
      </AIResultCard>
    </div>
  {/if}
  {#if !result && !loading && !error}
    <div class="hint" style="margin-top:8px">输入农业种植场景请求，查看意图分类、置信度、一级路由（智能体/模型/工具）与二级候选模型评分。</div>
  {/if}
  <div class="divider"></div>
  <div class="card-head" style="margin-bottom:8px">
    <div class="card-title" style="font-size:14px">路由预演历史（AI 运行记录）</div>
    <button class="btn sm" type="button" onclick={loadHistory} disabled={historyLoading}>{historyLoading ? '刷新中…' : '刷新历史'}</button>
  </div>
  {#if history.length}
    <div class="table-wrap"><table class="data-table compact" style="min-width:640px">
      <thead><tr><th>时间</th><th>意图</th><th>置信度</th><th>推荐模型</th><th>状态</th><th>操作</th></tr></thead>
      <tbody>
        {#each history as h}
          <tr>
            <td class="small">{fmtDate(h.createdAt)}</td>
            <td>{h.intent || '-'}</td>
            <td class="cell-num">{h.confidence !== undefined ? Math.round(Number(h.confidence) * 100) + '%' : '-'}</td>
            <td class="mono">{h.recommendedModel || '-'}</td>
            <td>{h.degraded ? '降级' : h.status || '-'}</td>
            <td class="actions"><button class="link-btn" type="button" onclick={() => fillHistory(h)}>查看</button></td>
          </tr>
        {/each}
      </tbody>
    </table></div>
  {:else}
    <div class="small muted">暂无路由预演历史；执行一次预演后会自动写入并展示。</div>
  {/if}
</div>
