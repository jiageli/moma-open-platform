<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast, getSessionKey, setSessionKey } from '../lib/stores';
  import { canOperateInfer } from '../lib/permissions';
  import { errText, fmtDate, fmtNum } from '../lib/format';
  import Modal from '../components/Modal.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import CodeBlock from '../components/CodeBlock.svelte';
  import AIResultCard from '../components/AIResultCard.svelte';
  import InputNumber from '../components/InputNumber.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['标准化接口', '多接口兼容', '多模式支持', '实时推理'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));
  let canInfer = $derived(canOperateInfer($role));

  let models = $state<any[]>([]);
  let modelsLoading = $state(true);
  let modelsError = $state('');
  async function loadModels() {
    modelsLoading = true; modelsError = '';
    try { const res = await apiJson<any>('/models?pageSize=100'); models = listOf<any>(res.data); }
    catch (e: any) { modelsError = e?.message || '模型列表加载失败'; }
    finally { modelsLoading = false; }
  }
  $effect(() => { $role; loadModels(); });

  // capabilities for tab1
  let caps = $state<any>(null);
  let capsError = $state('');
  let capsLoading = $state(false);
  async function loadCaps() {
    capsLoading = true; capsError = '';
    try { const res = await apiJson<any>('/api-service/capabilities'); caps = res.data; }
    catch (e: any) { capsError = e?.message || '接口能力加载失败'; }
    finally { capsLoading = false; }
  }
  $effect(() => { if (activeTab === 1) loadCaps(); });

  // batch
  let batches = $state<any[]>([]);
  let batchLoading = $state(false);
  let batchError = $state('');
  let batchRequestId = $state('');
  let batchModal = $state(false);
  let batchSaving = $state(false);
  let batchErrorMsg = $state('');
  let batchForm = $state<any>({ name: '', modelId: 'agri-crop-13b', fileName: 'example.jsonl', fileSize: 2048, fileLines: 10, maxWaitDays: 1, content: '{"messages":[{"role":"user","content":"请简要说明水稻氮肥追施要点"}]}\n' });
  let batchDetail = $state<any>(null);
  let batchDetailLoading = $state(false);
  let batchCancel = $state<{ open: boolean; row: any; loading: boolean }>({ open: false, row: null, loading: false });

  async function loadBatches() {
    batchLoading = true; batchError = ''; batchRequestId = '';
    try { const res = await apiJson<any>('/infer/batch-tasks?pageSize=100'); batches = listOf<any>(res.data); }
    catch (e: any) { batchError = e?.message || '批量任务加载失败'; batchRequestId = e?.requestId || ''; }
    finally { batchLoading = false; }
  }
  $effect(() => { if (activeTab === 2) loadBatches(); });
  $effect(() => { if (models.length && !models.some((m) => m.id === batchForm.modelId)) batchForm.modelId = models[0].id; });

  function openBatch() {
    if (!canInfer) return;
    batchForm = { name: '', modelId: models.some((m) => m.id === 'agri-crop-13b') ? 'agri-crop-13b' : (models[0]?.id || 'agri-crop-13b'), fileName: 'example.jsonl', fileSize: 2048, fileLines: 10, maxWaitDays: 1, content: '{"messages":[{"role":"user","content":"请简要说明水稻氮肥追施要点"}]}\n' };
    batchErrorMsg = ''; batchModal = true;
  }
  async function onFileChange(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    if (!/\.jsonl$/i.test(f.name)) { batchErrorMsg = '仅支持 .jsonl 文件'; return; }
    const text = await f.text();
    const lines = text.split(/\r?\n/).filter((l) => l.trim().length > 0);
    batchForm.fileName = f.name;
    batchForm.fileSize = f.size;
    batchForm.fileLines = lines.length;
    batchForm.content = text;
    batchErrorMsg = '';
    if (f.size > 100 * 1024 * 1024) batchErrorMsg = '文件超过 100MB 上限，禁止提交';
    else if (lines.length > 50000) batchErrorMsg = '文件请求数超过 5 万条上限，禁止提交';
    else {
      for (let i = 0; i < lines.length; i += 1) {
        try { JSON.parse(lines[i]); } catch { batchErrorMsg = `第 ${i + 1} 行不是合法 JSON`; break; }
      }
    }
  }
  async function submitBatch() {
    batchErrorMsg = '';
    if (!batchForm.name.trim()) { batchErrorMsg = '请填写任务名称'; return; }
    if (!batchForm.modelId) { batchErrorMsg = '请选择模型'; return; }
    if (Number(batchForm.fileSize) > 100 * 1024 * 1024) { batchErrorMsg = '文件超过 100MB 上限，禁止提交'; return; }
    if (Number(batchForm.fileLines) > 50000) { batchErrorMsg = '文件请求数超过 5 万条上限，禁止提交'; return; }
    if (!batchForm.content.trim()) { batchErrorMsg = '请上传数据文件或填写示例数据'; return; }
    batchSaving = true;
    try {
      await apiJson<any>('/infer/batch-tasks', 'POST', {
        name: batchForm.name.trim(), modelId: batchForm.modelId, fileName: batchForm.fileName || 'example.jsonl',
        fileSize: Number(batchForm.fileSize), fileLines: Number(batchForm.fileLines),
        content: batchForm.content, maxWaitDays: Number(batchForm.maxWaitDays),
      });
      toast('批量推理任务已创建，正在校验数据文件');
      batchModal = false;
      loadBatches();
    } catch (e: any) { batchErrorMsg = errText(e); }
    finally { batchSaving = false; }
  }
  async function viewBatch(row: any) {
    batchDetail = row; batchDetailLoading = true;
    try {
      const res = await apiJson<any>(`/infer/batch-tasks/${encodeURIComponent(row.id)}`);
      batchDetail = { ...row, ...(res.data || {}) };
    } catch { batchDetail = row; }
    finally { batchDetailLoading = false; }
  }
  async function doCancelBatch() {
    if (!batchCancel.row) return;
    batchCancel = { ...batchCancel, loading: true };
    try {
      await apiJson<any>(`/infer/batch-tasks/${encodeURIComponent(batchCancel.row.id)}/cancel`, 'POST', {});
      toast('批量任务已取消');
      batchCancel = { open: false, row: null, loading: false };
      loadBatches();
    } catch (e: any) { toast(errText(e), 'error'); batchCancel = { ...batchCancel, loading: false }; }
  }

  // realtime chat
  let chatModel = $state('moma-agri-72b');
  let chatInput = $state('请用一句话说明水稻氮肥追施要点。');
  let chatTemp = $state(0.2);
  let chatMax = $state(128);
  let chatLoading = $state(false);
  let chatResult = $state<any>(null);
  let chatReply = $state('');
  let chatError = $state('');
  let chatRequestId = $state('');
  $effect(() => { if (models.length && !models.some((m) => m.id === chatModel)) chatModel = models[0].id; });
  async function ensureInferAuthorization(): Promise<string> {
    let sk = getSessionKey();
    if (!sk || !sk.id || !sk.signingSecret) {
      const keyRes = await apiJson<any>('/api-keys', 'POST', {
        name: `实时推理调试-${Date.now()}`, appName: '实时推理调试',
        scopeModels: ['全部公开模型'], scopeSuppliers: ['全部可信供应商'],
        limitType: 'token', limitValue: 1000000, period: 'day',
      });
      const k = keyRes.data || {};
      if (!k.id || !k.signingSecret) throw new Error('会话调用密钥创建失败');
      sk = { id: k.id, apiKey: k.apiKey, signingSecret: k.signingSecret, name: k.name };
      setSessionKey(sk);
    }
    const tok = await apiJson<any>('/api-auth/tokens', 'POST', {
      keyId: sk.id, signingSecret: sk.signingSecret, ttlSec: 300,
    });
    const auth = tok.data?.authorization;
    if (!auth) throw new Error('动态令牌生成失败');
    return auth;
  }

  async function sendChat() {
    if (!chatInput.trim()) { chatError = '请输入调试请求内容'; return; }
    chatLoading = true; chatError = ''; chatRequestId = ''; chatResult = null; chatReply = '';
    try {
      const authorization = await ensureInferAuthorization();
      const res = await apiJson<any>('/infer/chat', 'POST', {
        model: chatModel, messages: [{ role: 'user', content: chatInput.trim() }],
        temperature: Number(chatTemp), maxTokens: Number(chatMax), stream: false,
        routing: { strategy: '均衡', provider_sort: 'latency', fallback: ['agri-crop-13b'] },
      }, { headers: { Authorization: authorization } });
      const d = res.data || {};
      chatResult = d;
      chatReply = d.choices?.[0]?.message?.content || '';
      if (d.degraded || d.status !== 'ok') { chatError = d.degradedReason || '统一推理调用已降级，未生成有效回复'; chatRequestId = res.requestId || ''; }
      else if (!chatReply) { chatError = '模型返回内容为空'; chatRequestId = res.requestId || ''; }
    } catch (e: any) { chatError = errText(e); chatRequestId = e?.requestId || ''; }
    finally { chatLoading = false; }
  }

  const REQ_SAMPLE = `POST /v1/chat/completions\n{\n  "model": "moma-agri-72b",\n  "messages": [{"role": "user", "content": "Explain nitrogen topdressing"}],\n  "temperature": 0.3,\n  "stream": false,\n  "routing": {"strategy": "balanced", "provider_sort": "latency"}\n}\n\n// Response\n{"id":"chatcmpl-8f3a", "model":"moma-agri-72b",\n "choices":[{"message":{"role":"assistant","content":"..."},"finish_reason":"stop"}],\n "usage":{"promptTokens":28,"completionTokens":96,"totalTokens":124}}`;
</script>

<div class="tabs" data-testid="uni-infer-tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if activeTab === 0}
  <div class="card">
    <div class="steps">
      {#each [['请求接收', '统一接口地址'], ['认证鉴权', '动态令牌'], ['参数校验', '字段路径校验'], ['路由调度', '意图与模型选择'], ['协议转换', '供应商报文适配'], ['模型调用', '故障转移重试'], ['响应标准化', '统一结构'], ['计量记录', 'Token 统计']] as [t, d], i}
        <div class="step-item {i < 5 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
      {/each}
    </div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">⌘</span><h4>统一传参</h4><p>模型选择、供应商选择、采样参数与流式控制标准化；通过预设标识引用偏好预设，一套配置全应用复用。</p></div>
      <div class="feature-card"><span class="feature-icon">◈</span><h4>三层差异屏蔽</h4><p>模型层统一标识体系 · 框架层统一接口形态 · 服务层统一响应结构。</p></div>
      <div class="feature-card"><span class="feature-icon">⛨</span><h4>统一命名与兼容</h4><p>模型标识采用「开发商 + 模型名称」规则；流式与非流式共用同一接口地址，规范向后兼容。</p></div>
    </div>
    <div class="card">
      <div class="card-head"><div class="card-title" style="font-size:15px">统一推理请求 / 响应示例</div><span class="tag">不含真实密钥</span></div>
      <CodeBlock code={REQ_SAMPLE} title="统一推理示例" testid="uni-infer-code" />
      <div class="hint">统一接口地址：/moma/api/v1/infer/chat；实时调试会使用会话内调用密钥自动生成动态令牌（首次点击自动创建演示密钥，密钥只在内存中用于换取短期令牌）；示例只展示结构，不含密钥。</div>
    </div>
  </div>
{:else if activeTab === 1}
  <div class="card">
    <div class="alert">适配开放接口协议、主流对话接口协议等，双向转换：对调用方以原生协议形态暴露，对供应商统一转换为内部标准格式；主流开源工具与智能体开发框架仅需调整接口地址与密钥即可平滑迁移。</div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">⌘</span><h4>基础语言模型接口</h4><p>对话、Anthropic Messages、多轮对话、深度思考、函数调用、查询模型列表。</p></div>
      <div class="feature-card"><span class="feature-icon">◈</span><h4>多模态模型接口</h4><p>图片理解、视频理解、图片生成、视频生成、视频生成任务创建/查询/取消。</p></div>
      <div class="feature-card"><span class="feature-icon">▣</span><h4>聚合与文件接口</h4><p>多模型选择、问题分类、统一调用；文件上传、下载与详情查询。</p></div>
    </div>
    <div class="card">
      <div class="card-head"><div class="card-title" style="font-size:15px">后端接口能力清单</div><button class="btn sm" type="button" onclick={loadCaps} disabled={capsLoading}>{capsLoading ? '刷新中…' : '刷新'}</button></div>
      {#if capsLoading}
        <LoadingState text="正在加载接口能力…" />
      {:else if capsError}
        <ErrorState message={capsError} onretry={loadCaps} />
      {:else if caps}
        {#if (caps.apis || []).length}<div class="grid g3 tight">{#each caps.apis as a}<div class="feature-card"><h4>{a.name}</h4><p>{a.desc}</p></div>{/each}</div>{/if}
        <div class="divider"></div>
        <div class="small bold" style="margin-bottom:6px">六类底层接口服务</div>
        <div class="tag-row">{#each caps.underlying || [] as u}<span class="tag cyan">{u}</span>{/each}</div>
      {:else}
        <EmptyState title="暂无接口能力数据" desc="点击刷新重试。" actionLabel="刷新" onaction={loadCaps} />
      {/if}
    </div>
  </div>
{:else if activeTab === 2}
  <div class="card">
    <div class="grid g2 tight">
      <div class="feature-card"><span class="feature-icon">⚡</span><h4>实时推理模式</h4><p>即时调度并返回结果，支持流式与非流式，适用于农技问答、咨询对话等交互式应用。</p></div>
      <div class="feature-card"><span class="feature-icon">▤</span><h4>批量推理模式</h4><p>离线批量处理，按排队机制调度，不受实时限流约束；支持任务提交、状态查询、结果获取与取消，计量口径与实时推理一致。</p></div>
    </div>
    <div class="card-head">
      <div><div class="card-title">批量推理任务列表</div><div class="card-sub">文件规格：100MB 以内 .jsonl 文件，每行一个 JSON 请求，请求数不超过 5 万条；提交后不可修改</div></div>
      <div class="row"><button class="btn sm" type="button" onclick={loadBatches} disabled={batchLoading}>刷新</button>{#if canInfer}<button class="btn primary" type="button" data-testid="batch-create" onclick={openBatch}>+ 创建批量推理任务</button>{:else}<span class="tag">只读</span>{/if}</div>
    </div>
    {#if batchLoading}
      <LoadingState text="正在加载批量任务…" />
    {:else if batchError}
      <ErrorState message={batchError} requestId={batchRequestId} onretry={loadBatches} />
    {:else if !batches.length}
      <EmptyState title="暂无批量推理任务" desc="创建批量推理任务并上传 .jsonl 文件（≤100MB、≤5 万条），系统将按排队机制执行。" actionLabel={canInfer ? '创建批量推理任务' : '刷新'} onaction={() => { if (canInfer) openBatch(); else loadBatches(); }} />
    {:else}
      <div class="table-wrap" data-testid="batch-task-list">
        <table class="data-table" style="min-width:980px">
          <thead><tr><th>任务名称</th><th>模型</th><th>输入文件</th><th>进度</th><th>状态</th><th>成功 / 失败</th><th>创建时间</th><th>操作</th></tr></thead>
          <tbody>
            {#each batches as b (b.id)}
              <tr>
                <td class="bold">{b.name}<div class="small muted mono">{b.id}</div></td>
                <td class="mono">{b.modelId}</td>
                <td class="small">{b.fileName || '-'}<br /><span class="muted">{fmtNum(b.fileLines)} 条 · {fmtNum(b.fileSize)} B</span></td>
                <td><div class="row" style="gap:6px"><div class="progress {b.status === 'completed' ? 'success' : b.status === 'failed' ? 'error' : ''}" style="min-width:64px"><i style="width:{Math.min(100, Number(b.progress || 0))}%"></i></div><span class="small">{b.progress ?? 0}%</span></div></td>
                <td><StatusTag status={b.status} /></td>
                <td class="small">{fmtNum(b.successCount ?? 0)} / {fmtNum(b.failedCount ?? 0)}</td>
                <td class="small">{fmtDate(b.createdAt)}</td>
                <td class="actions">
                  <button class="link-btn" type="button" onclick={() => viewBatch(b)}>详情</button>
                  {#if canInfer && ['queued', 'running'].includes(b.status)}<button class="link-btn danger" type="button" onclick={() => (batchCancel = { open: true, row: b, loading: false })}>取消</button>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    <div class="alert warn" style="margin-top:12px">文件规格：100MB 以内 .jsonl 文件，每行一个 JSON 请求，请求数不超过 5 万条；超限后端返回 413/422 并拒绝；批量推理按排队机制执行，不受实时限流约束，计量口径与实时推理一致。</div>
  </div>
{:else if activeTab === 3}
  <div class="card">
    <div class="card-head"><div><div class="card-title">实时推理调试</div><div class="card-sub">调用统一推理接口 /infer/chat（非流式真实返回）；展示实际模型、耗时、Token、状态、降级与需人工复核</div></div><span class="tag blue">真实模型推理</span></div>
    {#if !canInfer}
      <div class="alert warn">访客仅可浏览公开模型信息，不能发起实时推理调试。</div>
    {:else}
      <div class="grid g2">
        <div>
          <div class="field"><label>模型</label><div class="select-wrap"><select class="select" aria-label="实时推理模型" bind:value={chatModel} disabled={chatLoading}>
            {#each models as m}<option value={m.id}>{m.name}（{m.id}）</option>{/each}
            {#if !models.length}<option value={chatModel}>{chatModel}</option>{/if}
          </select></div></div>
          <div class="grid g2">
            <div class="field"><label>temperature（0–2）</label><InputNumber bind:value={chatTemp} min={0} max={2} step={0.1} label="temperature" disabled={chatLoading} /></div>
            <div class="field"><label>最大输出 Token</label><InputNumber bind:value={chatMax} min={1} max={4096} step={64} unit="Token" label="最大输出 Token" disabled={chatLoading} /></div>
          </div>
          <div class="field"><label>请求内容</label><textarea class="textarea" rows="4" data-testid="infer-chat-input" aria-label="实时推理输入" bind:value={chatInput} disabled={chatLoading}></textarea></div>
          <button class="btn primary" type="button" data-testid="infer-chat-send" onclick={sendChat} disabled={chatLoading || !chatInput.trim()}>{#if chatLoading}<span class="spinner"></span>生成中…{:else}发送真实推理请求{/if}</button>
        </div>
        <div>
          {#if chatError}<div class="alert err">{chatError}{#if chatRequestId}（requestId: {chatRequestId}）{/if}</div>{/if}
          {#if chatLoading}<LoadingState text="正在调用真实模型生成回复…" />{/if}
          {#if chatReply}
            <div class="card" style="background:var(--color-bg-surface)">
              <div class="small bold" style="margin-bottom:6px">模型回复</div>
              <div style="white-space:pre-wrap" data-testid="infer-chat-reply">{chatReply}</div>
            </div>
          {/if}
          {#if chatResult}
            <div style="margin-top:10px"><AIResultCard result={chatResult} testid="infer-chat-meta" /></div>
          {/if}
          {#if !chatResult && !chatLoading && !chatError}
            <div class="empty-state" data-testid="empty-state"><div class="empty-title">等待真实推理请求</div><div class="empty-desc">点击发送后，将展示模型实际返回内容与元数据。</div></div>
          {/if}
        </div>
      </div>
      <div class="hint">示例文档说明支持流式与非流式共用同一接口；当前页面使用非流式 JSON 真实返回并展示生成中状态，不伪造流式内容。</div>
    {/if}
  </div>
{/if}

<Modal open={batchModal} title="创建批量推理任务" onclose={() => { if (!batchSaving) batchModal = false; }} testid="batch-create-modal">
  <div class="alert">提交后不可修改；从任务创建时间开始计时，超时未全部完成将分别返回结果文件和错误文件。上限：单文件 ≤100MB、≤5 万条合法 JSONL。</div>
  <div class="form-grid">
    <div class="field"><label>任务名称<span class="req">*</span></label><input class="input" data-testid="batch-name-input" aria-label="任务名称" placeholder="如：农田咨询批量推理" bind:value={batchForm.name} disabled={batchSaving} /></div>
    <div class="field"><label>选择模型<span class="req">*</span></label><div class="select-wrap"><select class="select" data-testid="batch-model-select" aria-label="选择模型" bind:value={batchForm.modelId} disabled={batchSaving}>
      {#if modelsLoading}<option value="agri-crop-13b">agri-crop-13b</option>{/if}
      {#each models as m}<option value={m.id}>{m.id}</option>{/each}
      {#if !models.length && !modelsLoading}<option value="agri-crop-13b">agri-crop-13b</option>{/if}
      {#if !modelsLoading && models.length && !models.some((m) => m.id === 'agri-crop-13b')}<option value="agri-crop-13b">agri-crop-13b</option>{/if}
    </select></div></div>
    <div class="field"><label>最长等待时间</label><div class="select-wrap"><select class="select" aria-label="最长等待时间" bind:value={batchForm.maxWaitDays}><option value={1}>1 天</option><option value={3}>3 天</option><option value={7}>7 天</option><option value={14}>14 天</option></select></div></div>
    <div class="field"><label>上传数据文件（.jsonl）</label><input class="input" type="file" accept=".jsonl,.txt,application/json" aria-label="上传数据文件" onchange={onFileChange} disabled={batchSaving} /></div>
  </div>
  <div class="field"><label>数据内容（可直接使用示例 JSONL，或由上传文件填充）</label><textarea class="textarea mono" rows="5" aria-label="数据内容" bind:value={batchForm.content} disabled={batchSaving}></textarea>
    <div class="hint">当前文件：{batchForm.fileName} · {fmtNum(batchForm.fileSize)} B · {fmtNum(batchForm.fileLines)} 条</div>
  </div>
  {#if batchErrorMsg}<div class="alert err">{batchErrorMsg}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (batchModal = false)} disabled={batchSaving}>取消</button>
    <button class="btn primary" type="button" data-testid="batch-submit" onclick={submitBatch} disabled={batchSaving}>{#if batchSaving}<span class="spinner"></span>{/if}提交任务</button>
  {/snippet}
</Modal>

<Modal open={!!batchDetail} title={batchDetail ? `批量任务详情 · ${batchDetail.name}` : '批量任务详情'} onclose={() => (batchDetail = null)}>
  {#if batchDetail}
    {#if batchDetailLoading}<LoadingState text="正在加载任务详情…" />{/if}
    <div class="kv" style="margin-bottom:10px">
      <span class="k">任务 ID</span><span class="v mono">{batchDetail.id}</span>
      <span class="k">模型</span><span class="v mono">{batchDetail.modelId}</span>
      <span class="k">文件</span><span class="v">{batchDetail.fileName || '-'} · {fmtNum(batchDetail.fileLines)} 条 · {fmtNum(batchDetail.fileSize)} B</span>
      <span class="k">状态</span><span class="v"><StatusTag status={batchDetail.status} /></span>
      <span class="k">进度</span><span class="v">{batchDetail.progress ?? 0}%</span>
      <span class="k">成功 / 失败</span><span class="v">{fmtNum(batchDetail.successCount ?? 0)} / {fmtNum(batchDetail.failedCount ?? 0)}</span>
      <span class="k">错误文件</span><span class="v">{batchDetail.errorFile || '-'}</span>
      <span class="k">创建 / 完成</span><span class="v">{fmtDate(batchDetail.createdAt)} / {batchDetail.finishedAt ? fmtDate(batchDetail.finishedAt) : '-'}</span>
    </div>
    <div class="progress" style="margin-bottom:10px"><i style="width:{Math.min(100, Number(batchDetail.progress || 0))}%"></i></div>
    <div class="alert">批量任务结果由后端状态与执行记录真实返回；页面不伪造执行结果或失败行号。若返回失败行号将在错误文件中体现。</div>
  {/if}
  {#snippet footer()}<button class="btn primary" type="button" onclick={() => (batchDetail = null)}>关闭</button>{/snippet}
</Modal>

<ConfirmDialog open={batchCancel.open} title="取消批量推理任务" danger confirmText={batchCancel.loading ? '取消中…' : '确认取消'} loading={batchCancel.loading}
  message={`确认取消批量任务「${batchCancel.row?.name || ''}」？仅排队中或执行中的任务可取消。`}
  onconfirm={doCancelBatch} oncancel={() => { if (!batchCancel.loading) batchCancel = { open: false, row: null, loading: false }; }} />
