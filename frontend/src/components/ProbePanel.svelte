<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { isOps } from '../lib/permissions';
  import { errText, fmtDate, fmtNum, fmtCompact } from '../lib/format';
  import AIResultCard from './AIResultCard.svelte';
  import StatusTag from './StatusTag.svelte';
  import EmptyState from './EmptyState.svelte';
  import ErrorState from './ErrorState.svelte';
  import LoadingState from './LoadingState.svelte';

  let {
    canRunOverride = null,
  }: { canRunOverride?: boolean | null } = $props();

  let win = $state('30s');
  let probes = $state<any[]>([]);
  let probesLoading = $state(true);
  let probesError = $state('');
  let probesRequestId = $state('');
  let models = $state<any[]>([]);
  let selectedModel = $state('moma-agri-72b');
  let result = $state<any>(null);
  let probing = $state(false);
  let probeError = $state('');
  let probeRequestId = $state('');

  let canRun = $derived(canRunOverride === null ? isOps($role) : canRunOverride);

  async function loadProbes() {
    probesLoading = true; probesError = ''; probesRequestId = '';
    try {
      const res = await apiJson<any>(`/probes?window=${encodeURIComponent(win)}&pageSize=50`);
      probes = listOf(res.data);
    } catch (e: any) {
      probesError = e?.message || '探测记录加载失败'; probesRequestId = e?.requestId || '';
    } finally { probesLoading = false; }
  }
  async function loadModels() {
    try {
      const res = await apiJson<any>('/models?pageSize=100');
      models = listOf(res.data);
      if (models.length && !models.some((m) => m.id === selectedModel)) selectedModel = models[0].id;
    } catch { models = []; }
  }
  $effect(() => { win; loadProbes(); });
  $effect(() => { loadModels(); });

  async function runProbe() {
    if (!selectedModel) { probeError = '请选择探测模型'; return; }
    probing = true; probeError = ''; probeRequestId = '';
    try {
      const res = await apiJson<any>(`/models/${encodeURIComponent(selectedModel)}/probe`, 'POST', {
        messages: [{ role: 'user', content: 'ping' }], maxTokens: 16, stream: false,
      });
      result = res.data;
      loadProbes();
      if (result?.available === false) toast('模型探测失败，已记录失败原因', 'warning');
      else toast('真实模型探测完成');
    } catch (e: any) {
      probeError = errText(e);
      probeRequestId = e?.requestId || '';
      toast('模型探测请求失败', 'error');
    } finally { probing = false; }
  }

  let selectedModelName = $derived(models.find((m) => m.id === selectedModel)?.name || selectedModel);
</script>

<div class="grid g3">
  <div class="feature-card"><span class="feature-icon">◈</span><h4>三维能力表征</h4><p>从「能力、效能、难易」三个维度探测模型与智能体边界，形成细粒度探测数据，支撑路由动态寻优。</p></div>
  <div class="feature-card"><span class="feature-icon">⏱</span><h4>主动探测 + 被动采集</h4><p>定期发送标准探测请求并结合真实业务调用数据，采集 TTFT、端到端延迟、吞吐量与可用性。</p></div>
  <div class="feature-card"><span class="feature-icon">⇄</span><h4>探测调度与滑动窗口</h4><p>按模型重要性差异化配置探测频率，按 30 秒 / 1 小时 / 1 天窗口聚合，避开业务高峰。</p></div>
</div>

<div class="card">
  <div class="card-head">
    <div>
      <div class="card-title">真实模型探测</div>
      <div class="card-sub">向下游发送最小 chat 探测请求并显示实际模型、延迟、Token、可用性与探测时间；source=active 表示实时探测，不将种子指标当实时值。</div>
    </div>
    <span class="tag blue">真实模型推理</span>
  </div>
  <div class="alert warn" style="margin-bottom:12px">模型列表中的 TTFT/吞吐/可用性为演示数据 · 2026-12（种子指标）；下方「实时探测结果」才来自本次真实探测请求（source=active）。</div>
  <div class="row" style="align-items:flex-end">
    <div class="field" style="margin-bottom:0;min-width:240px">
      <label>探测模型</label>
      <div class="select-wrap"><select class="select" data-testid="probe-model-select" aria-label="选择探测模型" bind:value={selectedModel} disabled={probing}>
        {#each models as m}<option value={m.id}>{m.name}（{m.id}）</option>{/each}
        {#if !models.length}<option value={selectedModel}>{selectedModel}</option>{/if}
      </select></div>
    </div>
    {#if canRun}
      <button class="btn primary" type="button" data-testid="probe-run" onclick={runProbe} disabled={probing || !selectedModel}>
        {#if probing}<span class="spinner"></span>正在真实探测…{:else}执行模型探测{/if}
      </button>
    {:else}
      <button class="btn primary" type="button" disabled title="当前角色仅可查看探测结果，探测操作需运营人员或平台管理员权限">执行模型探测</button>
    {/if}
    <span class="small muted" style="padding-bottom:10px">{canRun ? `将探测：${selectedModelName}` : '当前角色为只读，探测按钮不可操作'}</span>
  </div>
  {#if probeError}
    <div style="margin-top:12px"><ErrorState message={probeError} requestId={probeRequestId} onretry={runProbe} /></div>
  {/if}
  {#if probing}
    <div class="loading-state" style="margin-top:12px" data-testid="loading-state"><span class="spinner"></span>正在发送真实探测请求并等待模型响应…</div>
  {/if}
  {#if result}
    <div style="margin-top:12px">
      <AIResultCard result={result} testid="probe-result" title="实时探测结果 · source=active">
        <div class="grid g3" style="margin-bottom:10px">
          <div class="stat"><div class="k">可用性</div><div class="v" style="font-size:18px">{result.available === false ? '不可用' : '可用'}</div></div>
          <div class="stat"><div class="k">TTFT / 端到端延迟</div><div class="v" style="font-size:18px">{result.ttftMs ?? '-'} / {result.e2eMs ?? result.latencyMs ?? '-'}<small>ms</small></div></div>
          <div class="stat"><div class="k">探测 Token</div><div class="v" style="font-size:18px">{result.totalTokens ?? '-'}<small>Token</small></div></div>
        </div>
        <div class="kv" style="margin-bottom:8px">
          <span class="k">实际模型</span><span class="v bold">{result.model || result.modelRequested || '-'}</span>
          <span class="k">探测时间</span><span class="v">{fmtDate(result.probedAt)}</span>
          <span class="k">来源</span><span class="v"><span class="tag {result.source === 'active' ? 'green' : ''}">{result.source || '-'}</span></span>
          <span class="k">吞吐</span><span class="v">{result.tps ?? '-'} t/s</span>
          {#if result.error}<span class="k">失败原因</span><span class="v" style="color:var(--color-error)">{result.error}</span>{/if}
        </div>
        <div class="small muted">边界：真实探测结果仅在本卡片展示，不覆盖种子模型指标；AI 建议需人工复核。</div>
      </AIResultCard>
    </div>
  {/if}
  {#if !result && !probing && !probeError}
    <div class="hint" style="margin-top:8px">点击「执行模型探测」发起真实探测；失败时展示 available=false、失败原因与探测时间。</div>
  {/if}
</div>

<div class="card">
  <div class="card-head">
    <div>
      <div class="card-title">探测时间窗口与任务调度</div>
      <div class="card-sub">按窗口查看探测记录；优先选择过去 30 秒内未出现重大中断的服务商。</div>
    </div>
    <div class="subtabs" style="margin:0;border:0">
      {#each [['30s', '过去30秒'], ['1h', '过去1小时'], ['1d', '过去1天']] as [v, label]}
        <button class="subtab {win === v ? 'active' : ''}" type="button" onclick={() => (win = v)}>{label}</button>
      {/each}
    </div>
  </div>
  {#if probesLoading}
    <LoadingState text="正在加载探测记录…" />
  {:else if probesError}
    <ErrorState message={probesError} requestId={probesRequestId} onretry={loadProbes} />
  {:else if !probes.length}
    <EmptyState title="当前窗口暂无探测记录" desc="可执行一次真实模型探测，或切换到其他时间窗口查看。" actionLabel="刷新" onaction={loadProbes} />
  {:else}
    <div class="table-wrap">
      <table class="data-table" data-testid="probe-table">
        <thead><tr><th>探测对象</th><th>TTFT</th><th>端到端延迟</th><th>吞吐量</th><th>可用性</th><th>状态</th><th>来源</th><th>探测时间</th><th>操作</th></tr></thead>
        <tbody>
          {#each probes as p}
            <tr>
              <td class="mono">{p.modelId || '-'}</td>
              <td class="cell-num">{p.ttftMs ?? '-'} ms</td>
              <td class="cell-num">{p.e2eMs ?? '-'} ms</td>
              <td class="cell-num">{p.tps ?? '-'} t/s</td>
              <td><div class="row" style="gap:6px"><div class="progress" style="min-width:60px"><i style="width:{Math.min(100, Number(p.availability || 0))}%"></i></div><span class="small">{p.availability ?? '-'}%</span></div></td>
              <td><StatusTag status={p.status} /></td>
              <td><span class="tag {p.source === 'active' ? 'green' : p.source === 'demo' ? 'orange' : ''}">{p.source || '-'}</span></td>
              <td class="small">{fmtDate(p.probedAt)}</td>
              <td class="actions">
                <button class="link-btn" type="button" disabled={!canRun || probing} title={canRun ? '使用该模型发起真实探测' : '当前角色只读'} onclick={() => { selectedModel = p.modelId; runProbe(); }}>探测</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="hint">source=demo 为种子演示指标；source=active 为真实探测记录；source=passive 为真实业务调用采集。</div>
  {/if}
</div>
