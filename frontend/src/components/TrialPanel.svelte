<script lang="ts">
  import { apiJson } from '../lib/api';
  import { toast } from '../lib/stores';
  import AIResultCard from './AIResultCard.svelte';
  import InputNumber from './InputNumber.svelte';

  interface Msg { role: 'user' | 'assistant'; content: string; meta?: string; }
  interface Session { id: number; title: string; messages: Msg[]; }

  let {
    modelId = '', modelName = '', models = [], canUse = true, testid = 'model-trial',
  }: {
    modelId?: string; modelName?: string; models?: any[]; canUse?: boolean; testid?: string;
  } = $props();

  let currentModelId = $state(modelId);
  let messages = $state<Msg[]>([]);
  let input = $state('');
  let loading = $state(false);
  let temperature = $state(0.3);
  let maxTokens = $state(512);
  let lastResult = $state<any>(null);
  let errorMessage = $state('');
  let errorRequestId = $state('');
  let pendingSince = $state(0);
  let elapsed = $state(0);
  let sessions = $state<Session[]>([{ id: 1, title: '新会话 · 在线试用', messages: [] }]);
  let activeSession = $state(1);
  let controller: AbortController | null = null;
  let timer: any = null;
  let sessionSeq = 1;

  $effect(() => {
    if (modelId && modelId !== currentModelId) currentModelId = modelId;
  });
  $effect(() => {
    return () => { if (timer) clearInterval(timer); if (controller) controller.abort(); };
  });

  let selectedName = $derived(models.find((m) => m.id === currentModelId)?.name || modelName || currentModelId);
  let canSend = $derived(canUse && !loading && input.trim().length > 0 && Boolean(currentModelId));
  let activeMessages = $derived(sessions.find((s) => s.id === activeSession)?.messages || messages);

  function syncSession() {
    const s = sessions.find((x) => x.id === activeSession);
    if (s) s.messages = [...messages];
  }

  function startTimer() {
    pendingSince = Date.now();
    elapsed = 0;
    if (timer) clearInterval(timer);
    timer = setInterval(() => { elapsed = Date.now() - pendingSince; }, 200);
  }
  function stopTimer() {
    if (timer) { clearInterval(timer); timer = null; }
  }

  async function send() {
    const text = input.trim();
    if (!text || loading || !canUse) return;
    if (!currentModelId) { toast('请先选择模型', 'warning'); return; }
    errorMessage = ''; errorRequestId = '';
    messages = [...messages, { role: 'user', content: text }];
    syncSession();
    input = '';
    loading = true;
    startTimer();
    const history = messages.map((m) => ({ role: m.role, content: m.content }));
    controller = new AbortController();
    try {
      const res = await apiJson<any>(`/models/${encodeURIComponent(currentModelId)}/trial`, 'POST', {
        messages: history, temperature: Number(temperature), maxTokens: Number(maxTokens), stream: false,
      }, { signal: controller.signal });
      const d = res.data || {};
      lastResult = d;
      if (d.degraded || d.status !== 'ok') {
        errorMessage = d.degradedReason || '模型服务当前不可用，已诚实降级，未生成回复。';
        errorRequestId = res.requestId || '';
        toast('模型调用已降级，请查看原因', 'warning');
      } else if (d.reply) {
        messages = [...messages, { role: 'assistant', content: String(d.reply) }];
        syncSession();
      } else {
        errorMessage = '模型未返回有效回复内容';
        errorRequestId = res.requestId || '';
      }
    } catch (e: any) {
      if (e?.name === 'AbortError') {
        errorMessage = '已停止本次生成。';
      } else {
        errorMessage = e?.message || '模型调用失败';
        errorRequestId = e?.requestId || '';
        toast('模型试用请求失败', 'error');
      }
    } finally {
      loading = false;
      stopTimer();
      controller = null;
    }
  }

  function stop() {
    if (controller) controller.abort();
  }

  function retry() {
    let idx = -1;
    for (let i = messages.length - 1; i >= 0; i -= 1) { if (messages[i].role === 'user') { idx = i; break; } }
    if (idx < 0) { toast('暂无可重试的消息', 'warning'); return; }
    const text = messages[idx].content;
    messages = messages.slice(0, idx);
    syncSession();
    input = text;
    send();
  }

  function clearChat() {
    messages = []; lastResult = null; errorMessage = ''; errorRequestId = ''; syncSession();
  }

  function newSession() {
    sessionSeq += 1;
    sessions = [...sessions, { id: sessionSeq, title: `新会话 · ${new Date().toLocaleTimeString('zh-CN', { hour12: false })}`, messages: [] }];
    activeSession = sessionSeq;
    messages = []; lastResult = null; errorMessage = ''; errorRequestId = '';
  }

  function switchSession(id: number) {
    syncSession();
    activeSession = id;
    messages = [...(sessions.find((s) => s.id === id)?.messages || [])];
    lastResult = null; errorMessage = ''; errorRequestId = '';
  }

  function onKey(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') { e.preventDefault(); send(); }
  }
</script>

{#if !canUse}
  <div class="alert warn">当前角色仅可浏览公开模型信息，不能发起在线试用。</div>
{:else}
  <div data-testid={testid}>
    <div class="alert">
      在线试用将真实调用后端 AI 服务并展示实际模型、耗时、Token、状态、降级与需人工复核信息。演示模型映射至真实 DeepSeek-V4.1-Flash 服务，不调用真实第三方模型端点，不展示密钥或思考过程。
    </div>
    <div class="trial-layout">
      <div class="trial-chat">
        <div class="trial-top">
          <span class="tag blue">真实模型推理</span>
          {#if models.length}
            <select class="select sm" style="width:auto;min-width:150px" aria-label="选择试用模型" bind:value={currentModelId} disabled={loading}>
              {#each models as m}
                <option value={m.id}>{m.name}（{m.id}）</option>
              {/each}
            </select>
          {:else}
            <span class="small muted">{selectedName}（{currentModelId}）</span>
          {/if}
          {#if loading}<span class="small muted">正在生成… {elapsed > 0 ? (elapsed / 1000).toFixed(1) + 's' : ''}</span>{/if}
          <span class="grow"></span>
          <button class="btn sm" type="button" onclick={newSession} disabled={loading}>新会话</button>
          <button class="btn sm" type="button" onclick={clearChat} disabled={loading || (!messages.length && !lastResult)}>清空</button>
        </div>
        <div class="trial-messages" aria-live="polite">
          {#if !activeMessages.length && !loading && !lastResult}
            <div class="msg-row">
              <span class="msg-avatar" aria-hidden="true">AI</span>
              <div class="msg-bubble">请选择模型并输入问题开始真实在线试用。支持多轮消息、temperature 与最大输出 Token 参数。示例：水稻叶片发黄时如何判断是否需要追肥？</div>
            </div>
          {/if}
          {#each activeMessages as m}
            <div class="msg-row {m.role === 'user' ? 'user' : ''}">
              <span class="msg-avatar" aria-hidden="true">{m.role === 'user' ? '我' : 'AI'}</span>
              <div class="msg-bubble" data-testid={m.role === 'assistant' ? 'trial-message' : undefined}>{m.content}</div>
            </div>
          {/each}
          {#if loading}
            <div class="msg-row">
              <span class="msg-avatar" aria-hidden="true">AI</span>
              <div class="msg-bubble pending"><span class="spinner" aria-hidden="true"></span> 正在请求真实模型并生成回复…</div>
            </div>
          {/if}
        </div>
        {#if errorMessage}
          <div class="alert err" style="margin:10px 12px 0">
            <span>{errorMessage}{#if errorRequestId}（requestId: {errorRequestId}）{/if}</span>
            {#if messages.some((m) => m.role === 'user')}
              <button class="btn sm" type="button" onclick={retry} disabled={loading}>重试</button>
            {/if}
          </div>
        {/if}
        <div class="trial-input-row">
          <textarea class="textarea grow" data-testid="trial-input" rows="2" placeholder="输入问题，Ctrl+Enter 发送…"
                    aria-label="在线试用输入框" bind:value={input} onkeydown={onKey} disabled={loading}></textarea>
          {#if loading}
            <button class="btn" type="button" onclick={stop} aria-label="停止生成">停止</button>
          {:else}
            <button class="btn primary" type="button" data-testid="trial-send" onclick={send} disabled={!canSend}>发送</button>
          {/if}
        </div>
      </div>
      <div class="trial-side">
        {#if sessions.length > 1}
          <div class="card" style="padding:12px">
            <div class="small bold" style="margin-bottom:6px">会话历史</div>
            <div class="history-list">
              {#each sessions as s}
                <button class="history-item {s.id === activeSession ? 'active' : ''}" type="button" onclick={() => switchSession(s.id)}>{s.title}</button>
              {/each}
            </div>
          </div>
        {/if}
        <div class="card" style="padding:12px">
          <div class="small bold" style="margin-bottom:8px">推理参数</div>
          <div class="field">
            <label>temperature（0–2）</label>
            <InputNumber bind:value={temperature} min={0} max={2} step={0.1} label="temperature" size="sm" disabled={loading} />
          </div>
          <div class="field">
            <label>最大输出 Token（1–4096）</label>
            <InputNumber bind:value={maxTokens} min={1} max={4096} step={64} unit="Token" label="最大输出 Token" size="sm" disabled={loading} />
          </div>
          <div class="small muted">模型：{currentModelId || '-'}</div>
          <div class="small muted">模式：非流式 JSON，真实返回后展示</div>
        </div>
        {#if lastResult}
          <AIResultCard result={lastResult} testid="trial-meta" />
        {/if}
      </div>
    </div>
  </div>
{/if}
