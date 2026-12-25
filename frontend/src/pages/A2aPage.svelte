<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { canOperateA2a } from '../lib/permissions';
  import { errText, fmtDate, fmtNum, statusText } from '../lib/format';
  import Modal from '../components/Modal.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import CodeBlock from '../components/CodeBlock.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['协议体系总览', '能力发现与智能体接入', '任务管理与协作通信', '协同架构与互操作'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));
  let canA2a = $derived(canOperateA2a($role));

  let agents = $state<any[]>([]);
  let tasks = $state<any[]>([]);
  let loading = $state(true);
  let error = $state('');
  let errorRequestId = $state('');

  async function loadAll() {
    loading = true; error = ''; errorRequestId = '';
    try {
      const [aRes, tRes] = await Promise.all([apiJson<any>('/a2a/agents?pageSize=100'), apiJson<any>('/a2a/tasks?pageSize=100')]);
      agents = listOf<any>(aRes.data); tasks = listOf<any>(tRes.data);
    } catch (e: any) { error = e?.message || 'A2A 数据加载失败'; errorRequestId = e?.requestId || ''; }
    finally { loading = false; }
  }
  $effect(() => { $role; loadAll(); });

  async function loadAgents() {
    try { const res = await apiJson<any>('/a2a/agents?pageSize=100'); agents = listOf<any>(res.data); } catch (e: any) { toast(errText(e), 'error'); }
  }
  async function loadTasks() {
    try { const res = await apiJson<any>('/a2a/tasks?pageSize=100'); tasks = listOf<any>(res.data); } catch (e: any) { toast(errText(e), 'error'); }
  }

  // add agent
  let addOpen = $state(false);
  let addSaving = $state(false);
  let addError = $state('');
  let addForm = $state({ name: '', url: '', auth: '', protocolVersion: '1.0.0' });
  function openAdd() {
    if (!canA2a) return;
    addForm = { name: '', url: '', auth: '', protocolVersion: '1.0.0' }; addError = ''; addOpen = true;
  }
  async function submitAgent() {
    addError = '';
    if (!addForm.url.trim()) { addError = '请填写智能体地址'; return; }
    if (!/^https?:\/\//.test(addForm.url.trim())) { addError = '智能体地址需为 http(s) URL，例如 https://agri.example.com/a2a/agent'; return; }
    addSaving = true;
    try {
      let derivedName = addForm.name.trim();
      if (!derivedName) {
        try {
          const u = new URL(addForm.url.trim());
          const last = u.pathname.split('/').filter(Boolean).pop();
          derivedName = last ? decodeURIComponent(last) : u.hostname;
        } catch { derivedName = 'A2A 智能体'; }
      }
      const body: any = { name: derivedName, url: addForm.url.trim() };
      if (addForm.auth.trim()) body.auth = addForm.auth.trim();
      if (addForm.protocolVersion) body.protocolVersion = addForm.protocolVersion;
      const res = await apiJson<any>('/a2a/agents', 'POST', body);
      const a = res.data;
      toast(a?.status === '不可用' ? `AgentCard 获取失败，已标记不可用${a?.version ? '' : ''}` : 'AgentCard 获取成功，智能体已纳入统一调度', a?.status === '不可用' ? 'warning' : 'success');
      addOpen = false;
      await loadAgents();
    } catch (e: any) { addError = errText(e); }
    finally { addSaving = false; }
  }
  async function refreshAgent(a: any) {
    try {
      const res = await apiJson<any>(`/a2a/agents/${encodeURIComponent(a.id)}/refresh`, 'POST', {});
      toast(res.data?.status === '不可用' ? `刷新失败：${res.data?.lastError || 'AgentCard 不可用'}` : '已重新获取 AgentCard', res.data?.status === '不可用' ? 'warning' : 'success');
      loadAgents();
    } catch (e: any) { toast(errText(e), 'error'); }
  }
  let cardAgent = $state<any>(null);
  function viewCard(a: any) {
    const capability = a.capability && Object.keys(a.capability).length ? a.capability : {
      name: a.name, url: a.url, version: a.version || '1.0.0',
      defaultInputModes: ['text/plain', 'application/json'], defaultOutputModes: ['text/plain', 'application/json'],
      skills: (a.skills || []).map((s: string) => ({ id: s, name: s })),
      capabilities: { streaming: true, pushNotifications: true },
    };
    cardAgent = { ...a, cardJson: JSON.stringify(capability, null, 2) };
  }

  // tasks
  let taskOpen = $state(false);
  let taskSaving = $state(false);
  let taskError = $state('');
  let taskForm = $state({ toAgent: '', messageType: '结构化数据', content: '虫口密度 18 头/百丛，作物生育期：分蘖期，未来 3 天温度 26~31℃，请生成精准施药方案。' });
  function openTask() {
    if (!canA2a) return;
    taskForm = { toAgent: agents[0]?.name || '', messageType: '结构化数据', content: '虫口密度 18 头/百丛，作物生育期：分蘖期，未来 3 天温度 26~31℃，请生成精准施药方案。' };
    taskError = ''; taskOpen = true;
  }
  async function submitTask() {
    if (!taskForm.toAgent) { taskError = '请选择目标智能体'; return; }
    if (!taskForm.content.trim()) { taskError = '请填写任务消息内容'; return; }
    taskSaving = true; taskError = '';
    try {
      const target = agents.find((a) => a.name === taskForm.toAgent);
      const body: any = { toAgent: taskForm.toAgent, messageType: taskForm.messageType, content: taskForm.content.trim() };
      if (target?.id) body.toAgentId = target.id;
      await apiJson<any>('/a2a/tasks', 'POST', body);
      toast('A2A 协同任务已创建，状态：已接收');
      taskOpen = false;
      loadTasks();
    } catch (e: any) { taskError = errText(e); }
    finally { taskSaving = false; }
  }
  let taskDetail = $state<any>(null);
  let taskDetailLoading = $state(false);
  async function viewTask(t: any) {
    taskDetail = t; taskDetailLoading = true;
    try {
      const res = await apiJson<any>(`/a2a/tasks/${encodeURIComponent(t.id)}`);
      taskDetail = { ...t, ...(res.data || {}) };
    } catch { taskDetail = t; }
    finally { taskDetailLoading = false; }
  }
  let cancelTarget = $state<{ open: boolean; task: any; loading: boolean; error: string }>({ open: false, task: null, loading: false, error: '' });
  async function doCancelTask() {
    if (!cancelTarget.task) return;
    cancelTarget = { ...cancelTarget, loading: true, error: '' };
    try {
      const res = await apiJson<any>(`/a2a/tasks/${encodeURIComponent(cancelTarget.task.id)}/cancel`, 'POST', {});
      toast('任务已取消');
      cancelTarget = { open: false, task: null, loading: false, error: '' };
      loadTasks();
    } catch (e: any) { cancelTarget = { ...cancelTarget, loading: false, error: errText(e) }; }
  }

  // interop
  const SCENARIOS = ['A2A 任务调用 MCP 工具', 'MCP 兼容形式调用 A2A Server 无状态能力', '统一封装 → 模型服务 + 工具 + 智能体'];
  let interopScenario = $state(SCENARIOS[0]);
  let interopLoading = $state(false);
  let interopResult = $state<any>(null);
  let interopError = $state('');
  async function runInterop() {
    interopLoading = true; interopError = ''; interopResult = null;
    try {
      const res = await apiJson<any>('/a2a/interop-test', 'POST', { scenario: interopScenario });
      interopResult = res.data;
    } catch (e: any) { interopError = errText(e); }
    finally { interopLoading = false; }
  }

  let capabilityCount = $derived(agents.reduce((n, a) => n + (a.skills || []).length, 0));
</script>

<div class="tabs" data-testid="a2a-tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if loading}
  <LoadingState text="正在加载 A2A 数据…" />
{:else if error}
  <ErrorState message={error} requestId={errorRequestId} onretry={loadAll} />
{:else if activeTab === 0}
  <div class="card">
    <div class="grid g4">
      <div class="stat"><div class="k">A2A 协同智能体</div><div class="v">{agents.length}</div><div class="d">可用 {agents.filter((a) => a.status === '可用').length} 个</div></div>
      <div class="stat"><div class="k">声明技能</div><div class="v">{capabilityCount}</div><div class="d">来自 AgentCard 能力声明</div></div>
      <div class="stat"><div class="k">协同任务</div><div class="v">{tasks.length}</div><div class="d">来自任务管理接口</div></div>
      <div class="stat"><div class="k">统一通信协议</div><div class="v" style="font-size:18px">HTTP / JSON-RPC</div><div class="d">SSE · 任务级协同</div></div>
    </div>
    <div class="alert">A2A 协议在应用层实现任务级协同：能力发现（AgentCard）、任务管理（Task）、协作通信（Message）与安全兼容机制；外部智能体地址仅作演示注册，不发起真实外网调用。</div>
    <div class="grid g3 tight">
      <button class="feature-card" type="button" onclick={() => (activeTab = 1)}><span class="feature-icon">✦</span><h4>MCP 协议</h4><p>规范模型/智能体与工具、接口、数据源、OCR/ASR/TTS 等小模型的无状态原子能力调用。</p></button>
      <button class="feature-card" type="button" onclick={() => (activeTab = 1)}><span class="feature-icon">❖</span><h4>A2A 协议</h4><p>应用层任务级协同，提供能力发现、任务管理、协作通信与安全兼容机制。</p></button>
      <button class="feature-card" type="button" onclick={() => (activeTab = 3)}><span class="feature-icon">⇄</span><h4>MCP/A2A 协议协同机制</h4><p>统一封装、协议版本管理、跨协议互操作，形成全局优化—局部执行—数据反馈增强回路。</p></button>
    </div>
    <div class="card" style="background:var(--color-bg-surface)">
      <div class="card-title" style="font-size:15px;margin-bottom:10px">MCP / A2A 统一通信底座</div>
      <div class="grid g3 tight" style="margin-bottom:0">
        <div class="org-node"><div class="bold">A2A Client</div><div class="small muted">客户端智能体 · 发起任务</div></div>
        <div class="org-node" style="border-color:var(--color-primary-300)"><div class="bold">A2A Server（远端智能体）</div><div class="small muted">AgentCard 能力发现 · 任务状态管理</div></div>
        <div class="org-node"><div class="bold">MCP 兼容原子能力资源</div><div class="small muted">工具 / API · 数据源 · 小模型 · 无状态能力暴露</div></div>
      </div>
      <div class="hint" style="margin-top:8px">统一通信底座：HTTP · JSON-RPC · SSE · 统一封装与计量。跨协议互操作仅演示链路与注册信息，结果明确标注演示边界。</div>
    </div>
  </div>
{:else if activeTab === 1}
  <div class="card">
    <div class="alert">通过智能体地址方式添加智能体，依据 A2A 协议获取公开能力描述文件（AgentCard JSON），包含名称、描述、能力声明、默认输入输出模式、技能列表、服务地址与版本；协议版本不匹配不允许接入。</div>
    <div class="card-head">
      <div><div class="card-title">Agent 卡片 · 能力发现（Capability Discovery）</div><div class="card-sub">通过智能体地址获取公开能力描述文件 · 演示注册信息，不发起真实外网调用</div></div>
      {#if canA2a}<button class="btn primary" type="button" data-testid="a2a-add-agent" onclick={openAdd}>+ 通过地址添加智能体</button>{:else}<span class="tag">只读</span>{/if}
    </div>
    {#if !agents.length}
      <EmptyState title="暂无 A2A 智能体" desc="通过地址添加智能体，平台将获取 AgentCard 并完成版本校验与能力登记。" actionLabel={canA2a ? '通过地址添加智能体' : '刷新'} onaction={() => { if (canA2a) openAdd(); else loadAgents(); }} />
    {:else}
      <div class="table-wrap" data-testid="a2a-agent-card">
        <table class="data-table" style="min-width:980px">
          <thead><tr><th>智能体名称</th><th>服务地址</th><th>版本</th><th>能力声明 / 技能列表</th><th>支持消息类型</th><th>状态</th><th>最近发现</th><th>操作</th></tr></thead>
          <tbody>
            {#each agents as a (a.id)}
              <tr>
                <td class="bold">{a.name}<div class="small muted mono">{a.id}</div></td>
                <td class="mono" style="word-break:break-all">{a.url}</td>
                <td>{a.version || '-'}</td>
                <td>{#if (a.skills || []).length}<div class="tag-row">{#each a.skills as s}<span class="tag purple">{s}</span>{/each}</div>{:else}<span class="small muted">未声明技能</span>{/if}</td>
                <td>{((a.messageTypes || a.modal || []) || []).join ? (a.messageTypes || a.modal || []).join(' / ') : (a.messageTypes || a.modal || '-')}</td>
                <td><StatusTag status={a.status} /></td>
                <td class="small">{a.lastDiscoveredAt ? fmtDate(a.lastDiscoveredAt) : '-'}</td>
                <td class="actions">
                  <button class="link-btn" type="button" onclick={() => viewCard(a)}>查看 AgentCard</button>
                  {#if canA2a}<button class="link-btn" type="button" onclick={() => refreshAgent(a)}>刷新能力</button>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
{:else if activeTab === 2}
  <div class="card">
    <div class="card-head"><div><div class="card-title">任务管理（Task Management）</div><div class="card-sub">创建 / 执行 / 状态更新 / 完成；任务状态：已接收 → 执行中 → 已完成 / 失败 / 已取消；超时支持查询与结果补取</div></div>
      {#if canA2a}<button class="btn primary" type="button" data-testid="a2a-task-run" onclick={openTask}>+ 发起协同任务</button>{:else}<span class="tag">只读</span>{/if}
    </div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>任务状态与消息类型</h4><p>已接收（submitted）→ 执行中（working）→ 已完成（completed）/ 失败（failed/canceled）；文本、文件、结构化数据。</p></div>
      <div class="feature-card"><span class="feature-icon">▤</span><h4>消耗统计</h4><p>输入消耗量、输出消耗量、总量，以及发起方/目标智能体、类型与调用次数。</p></div>
      <div class="feature-card"><span class="feature-icon">⛨</span><h4>协议承载与异常</h4><p>HTTP · SSE · JSON-RPC；能力描述获取失败标记不可用并支持重新获取；任务超时支持查询与补取。</p></div>
    </div>
    {#if !tasks.length}
      <EmptyState title="暂无协同任务" desc="发起一个 A2A 协同任务，查看状态时间线与 Token 消耗统计。" actionLabel={canA2a ? '发起协同任务' : '刷新'} onaction={() => { if (canA2a) openTask(); else loadTasks(); }} />
    {:else}
      <div class="table-wrap" data-testid="a2a-task-list">
        <table class="data-table" style="min-width:980px">
          <thead><tr><th>任务 ID</th><th>发起方</th><th>目标智能体</th><th>消息类型</th><th>状态</th><th>消耗统计</th><th>创建时间</th><th>操作</th></tr></thead>
          <tbody>
            {#each tasks as t (t.id)}
              <tr>
                <td class="mono">{t.id}</td>
                <td>{t.fromAgent || '-'}</td>
                <td class="bold">{t.toAgent || '-'}</td>
                <td>{t.messageType || '-'}</td>
                <td><StatusTag status={t.status} label={statusText(t.status)} /></td>
                <td class="small">输入 {fmtNum(t.inputTokens ?? 0)} / 输出 {fmtNum(t.outputTokens ?? 0)}<br /><span class="muted">总量 {fmtNum(t.totalTokens ?? 0)} Token</span></td>
                <td class="small">{fmtDate(t.createdAt)}</td>
                <td class="actions">
                  <button class="link-btn" type="button" onclick={() => viewTask(t)}>详情</button>
                  {#if canA2a && ['submitted', 'working', '已接收', '执行中'].includes(t.status)}<button class="link-btn danger" type="button" onclick={() => (cancelTarget = { open: true, task: t, loading: false, error: '' })}>取消</button>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
{:else if activeTab === 3}
  <div class="card">
    <div class="card-head"><div><div class="card-title">MCP/A2A 协同架构与互操作</div><div class="card-sub">统一通信底座之上，MCP 规范原子能力调用、A2A 规范智能体协同，统一封装为标准能力单元</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">◈</span><h4>统一封装</h4><p>不同协议接入的能力资源统一封装为标准能力单元：统一能力描述、统一调用方式、统一计量口径。</p></div>
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>协议间互操作</h4><p>A2A Server 可将无状态能力以 MCP 兼容形式对外暴露；A2A Client 请求复杂任务，Server 内部通过 MCP 调用工具/小模型。</p></div>
      <div class="feature-card"><span class="feature-icon">⛨</span><h4>协议版本管理</h4><p>登记支持版本范围，接入时校验版本匹配；适配层演进保持向后兼容，存量资源在兼容期内继续可用。</p></div>
    </div>
    <div class="card" data-testid="proto-synergy-test">
      <div class="card-head"><div><div class="card-title" style="font-size:15px">跨协议互操作测试</div><div class="card-sub">A2A 任务 → A2A Server 内部调用 MCP 工具 / 小模型；结果明确演示边界，不假称真实外部调用</div></div></div>
      <div class="row" style="align-items:flex-end">
        <div class="field grow" style="margin-bottom:0"><label>测试场景</label><div class="select-wrap"><select class="select" aria-label="测试场景" bind:value={interopScenario}>
          {#each SCENARIOS as s}<option>{s}</option>{/each}
        </select></div></div>
        <button class="btn primary" type="button" onclick={runInterop} disabled={interopLoading}>{#if interopLoading}<span class="spinner"></span>{/if}执行跨协议调用</button>
      </div>
      {#if interopError}<div class="alert err" style="margin-top:10px">{interopError}</div>{/if}
      {#if interopResult}
        <div class="alert" style="margin-top:10px">
          <div>
            <div><b>调用链路：</b>{interopResult.chain || '-'}</div>
            <div><b>状态：</b>{interopResult.status === 'completed' ? '已完成' : interopResult.status || '-'} · <b>耗时：</b>{interopResult.latencyMs ?? '-'} ms · <span class="tag orange">demoData: {String(interopResult.demoData)}</span></div>
            <div class="small" style="margin-top:4px">本次为跨协议互操作演示（注册信息与封装链路），未发起真实外部 MCP/A2A 调用；响应语义与统一计量口径演示。</div>
          </div>
        </div>
        <CodeBlock code={JSON.stringify(interopResult.result || {}, null, 2)} title="互操作结果" />
      {:else if !interopLoading}
        <div class="hint" style="margin-top:8px">选择场景并执行跨协议调用，查看 JSON-RPC 结果、链路与演示边界标识。</div>
      {/if}
    </div>
    <div class="alert" style="margin-top:12px">协同价值：大模型提供全局优化能力，智能体专注本地化、实时性任务；MCP 与 A2A 协同形成「全局优化—局部执行—数据反馈」增强回路。</div>
  </div>
{/if}

<Modal open={addOpen} title="通过地址添加 A2A 智能体" onclose={() => { if (!addSaving) addOpen = false; }}>
  <div class="field"><label>智能体名称（可选，留空按地址自动生成）</label><input class="input" data-testid="a2a-agent-name" aria-label="智能体名称" placeholder="如：土壤监测智能体" bind:value={addForm.name} disabled={addSaving} /></div>
  <div class="field"><label>智能体地址<span class="req">*</span></label><input class="input" data-testid="a2a-agent-url" aria-label="智能体地址" placeholder="https://agri.example.com/a2a/soil-monitor" bind:value={addForm.url} disabled={addSaving} /></div>
  <div class="field"><label>认证配置（请求头，可选）</label><input class="input" type="password" aria-label="认证配置" placeholder="仅本次提交，不展示明文" bind:value={addForm.auth} disabled={addSaving} /></div>
  <div class="field"><label>协议版本</label><div class="select-wrap"><select class="select" aria-label="协议版本" bind:value={addForm.protocolVersion} disabled={addSaving}><option>1.0.0</option><option>1.2.0</option><option>0.9.0</option></select></div></div>
  <div class="alert">平台将依据 A2A 协议获取公开能力描述文件（AgentCard）并完成协议版本校验与能力登记；协议版本不匹配将拒绝接入。外部地址仅作演示注册，不发起真实外网调用。</div>
  {#if addError}<div class="alert err">{addError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (addOpen = false)} disabled={addSaving}>取消</button>
    <button class="btn primary" type="button" data-testid="a2a-agent-submit" onclick={submitAgent} disabled={addSaving}>{#if addSaving}<span class="spinner"></span>{/if}发现并接入</button>
  {/snippet}
</Modal>

<Modal open={!!cardAgent} title={cardAgent ? `AgentCard.json · ${cardAgent.name}` : 'AgentCard'} onclose={() => (cardAgent = null)} size="lg">
  {#if cardAgent}
    <div class="kv" style="margin-bottom:10px"><span class="k">智能体</span><span class="v bold">{cardAgent.name}</span><span class="k">服务地址</span><span class="v mono" style="word-break:break-all">{cardAgent.url}</span><span class="k">版本 / 状态</span><span class="v">{cardAgent.version || '-'} · <StatusTag status={cardAgent.status} /></span></div>
    <CodeBlock code={cardAgent.cardJson} title="AgentCard JSON" />
    <div class="hint">AgentCard 来自后端登记信息或能力声明；外部端点仅演示，不发起真实外网调用。</div>
  {/if}
  {#snippet footer()}<button class="btn primary" type="button" onclick={() => (cardAgent = null)}>关闭</button>{/snippet}
</Modal>

<Modal open={taskOpen} title="发起 A2A 协同任务" onclose={() => { if (!taskSaving) taskOpen = false; }}>
  <div class="form-grid">
    <div class="field"><label>目标智能体</label><div class="select-wrap"><select class="select" aria-label="目标智能体" bind:value={taskForm.toAgent} disabled={taskSaving}>
      {#if !agents.length}<option value="">暂无可用智能体</option>{/if}
      {#each agents as a}<option value={a.name}>{a.name}</option>{/each}
    </select></div></div>
    <div class="field"><label>消息类型</label><div class="select-wrap"><select class="select" aria-label="消息类型" bind:value={taskForm.messageType} disabled={taskSaving}><option>结构化数据</option><option>文本</option><option>文件</option></select></div></div>
  </div>
  <div class="field"><label>任务消息内容<span class="req">*</span></label><textarea class="textarea" rows="4" aria-label="任务消息内容" bind:value={taskForm.content} disabled={taskSaving}></textarea></div>
  <div class="alert">提交后生成 A2A 任务记录，状态为已接收；实际协同仅登记与状态流转演示，不调用真实外部智能体。</div>
  {#if taskError}<div class="alert err">{taskError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (taskOpen = false)} disabled={taskSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitTask} disabled={taskSaving || !agents.length}>{#if taskSaving}<span class="spinner"></span>{/if}提交任务</button>
  {/snippet}
</Modal>

<Modal open={!!taskDetail} title={taskDetail ? `任务详情 · ${taskDetail.id}` : '任务详情'} onclose={() => (taskDetail = null)}>
  {#if taskDetail}
    {#if taskDetailLoading}<LoadingState text="正在加载任务详情…" />{/if}
    <div class="kv" style="margin-bottom:10px">
      <span class="k">任务 ID</span><span class="v mono">{taskDetail.id}</span>
      <span class="k">发起方 → 目标</span><span class="v">{taskDetail.fromAgent || '-'} → {taskDetail.toAgent || '-'}</span>
      <span class="k">消息类型</span><span class="v">{taskDetail.messageType || '-'}</span>
      <span class="k">状态</span><span class="v"><StatusTag status={taskDetail.status} label={statusText(taskDetail.status)} /></span>
      <span class="k">Token 消耗</span><span class="v">输入 {fmtNum(taskDetail.inputTokens ?? 0)} / 输出 {fmtNum(taskDetail.outputTokens ?? 0)} / 总量 {fmtNum(taskDetail.totalTokens ?? 0)}</span>
      <span class="k">创建 / 更新</span><span class="v">{fmtDate(taskDetail.createdAt)} / {fmtDate(taskDetail.updatedAt)}</span>
      {#if taskDetail.error}<span class="k">错误原因</span><span class="v" style="color:var(--color-error)">{taskDetail.error}</span>{/if}
    </div>
    <div class="steps">
      {#each [['submitted', '已接收'], ['working', '执行中'], ['completed', '已完成']] as [key, label], i}
        <div class="step-item {['working', 'completed', 'failed'].includes(taskDetail.status) && i <= 1 || taskDetail.status === 'completed' && i === 2 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{label}</div></div>
      {/each}
    </div>
    <div class="card" style="background:var(--color-bg-surface);margin-top:10px"><div class="small bold" style="margin-bottom:4px">任务消息内容</div><div style="white-space:pre-wrap">{taskDetail.content || '-'}</div></div>
  {/if}
  {#snippet footer()}<button class="btn primary" type="button" onclick={() => (taskDetail = null)}>关闭</button>{/snippet}
</Modal>

<ConfirmDialog open={cancelTarget.open} title="取消 A2A 任务" danger confirmText={cancelTarget.loading ? '取消中…' : '确认取消'} loading={cancelTarget.loading}
  message={`确认取消任务「${cancelTarget.task?.id || ''}」？仅已接收或执行中的任务可取消，已完成/失败任务不可跳变。`}
  onconfirm={doCancelTask} oncancel={() => { if (!cancelTarget.loading) cancelTarget = { open: false, task: null, loading: false, error: '' }; }}>
  {#if cancelTarget.error}<div class="alert err" style="margin-top:8px">{cancelTarget.error}</div>{/if}
</ConfirmDialog>
