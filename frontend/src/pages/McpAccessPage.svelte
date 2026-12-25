<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { canOperateMcp, isOps } from '../lib/permissions';
  import { errText, fmtDate } from '../lib/format';
  import Modal from '../components/Modal.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import LineChart from '../components/LineChart.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['工具接入管理', '协议化资源接入', '基础资源配置与管理', '协议角色与会话调用'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));
  let canMcp = $derived(canOperateMcp($role));
  let fixedOwner = $derived(isOps($role) ? '当前用户' : '应用开发者');

  // tools
  let tools = $state<any[]>([]);
  let toolsLoading = $state(true);
  let toolsError = $state('');
  let toolsRequestId = $state('');
  let toolsQuery = $state('');
  let toolsStatus = $state('');
  let addOpen = $state(false);
  let addSaving = $state(false);
  let addError = $state('');
  let addForm = $state({ name: '', url: '', authType: '请求头 Token', token: 'demo-placeholder-token', owner: '当前用户' });
  let skillsTool = $state<any>(null);
  let busyId = $state('');

  async function loadTools() {
    toolsLoading = true; toolsError = ''; toolsRequestId = '';
    try { const res = await apiJson<any>('/mcp/tools?pageSize=100'); tools = listOf<any>(res.data); }
    catch (e: any) { toolsError = e?.message || 'MCP 工具加载失败'; toolsRequestId = e?.requestId || ''; }
    finally { toolsLoading = false; }
  }
  $effect(() => { $role; loadTools(); });

  let filteredTools = $derived(tools.filter((t) => {
    const q = toolsQuery.trim().toLowerCase();
    if (q && !`${t.name} ${t.url} ${(t.skills || []).join(' ')}`.toLowerCase().includes(q)) return false;
    if (toolsStatus && t.status !== toolsStatus) return false;
    return true;
  }));

  function openAdd() {
    if (!canMcp) return;
    addForm = { name: '', url: '', authType: '请求头 Token', token: 'demo-placeholder-token', owner: fixedOwner };
    addError = '';
    addOpen = true;
  }
  async function submitTool() {
    addError = '';
    if (!addForm.name.trim()) { addError = '请填写工具名称'; return; }
    if (!addForm.url.trim()) { addError = '请填写已部署服务地址'; return; }
    if (!/^mcp:\/\//.test(addForm.url.trim())) { addError = 'MCP 服务地址需以 mcp:// 开头，例如 mcp://agri.soil/sse'; return; }
    addSaving = true;
    try {
      const res = await apiJson<any>('/mcp/tools', 'POST', {
        name: addForm.name.trim(), url: addForm.url.trim(), authType: addForm.authType,
        token: addForm.authType === '无认证' ? '' : addForm.token, owner: isOps($role) ? (addForm.owner || '当前用户') : fixedOwner,
      });
      const t = res.data;
      if (t?.status === '不可用' || t?.lastError) toast(`工具已登记，握手失败：${t.lastError || '端点不可用'}（可稍后重试）`, 'warning');
      else toast(t?.status === '握手中' ? '工具已添加，正在握手中' : 'MCP 工具握手成功，已发现原子技能');
      addOpen = false;
      await loadTools();
    } catch (e: any) { addError = errText(e); }
    finally { addSaving = false; }
  }
  async function refreshTool(t: any) {
    busyId = t.id;
    try {
      const res = await apiJson<any>(`/mcp/tools/${encodeURIComponent(t.id)}/refresh`, 'POST', {});
      const status = res.data?.status;
      toast(status === '可用' ? '刷新成功：工具可用' : `刷新完成：${status || '已更新'}${res.data?.lastError ? '，' + res.data.lastError : ''}`, status === '可用' ? 'success' : 'warning');
      await loadTools();
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { busyId = ''; }
  }
  async function toggleTool(t: any) {
    busyId = t.id;
    try {
      const res = await apiJson<any>(`/mcp/tools/${encodeURIComponent(t.id)}/toggle`, 'POST', {});
      toast(`工具状态已更新为 ${res.data?.status || (t.status === '可用' ? '不可用' : '可用')}`);
      await loadTools();
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { busyId = ''; }
  }
  async function viewSkills(t: any) {
    try {
      const res = await apiJson<any>(`/mcp/tools/${encodeURIComponent(t.id)}`);
      skillsTool = res.data || t;
    } catch { skillsTool = t; }
  }

  // resources
  let resources = $state<any[]>([]);
  let resourcesLoading = $state(false);
  let resourcesError = $state('');
  let resOpen = $state(false);
  let resSaving = $state(false);
  let resError = $state('');
  let resForm = $state({ name: '', kind: 'tool', protocol: 'MCP', address: '', version: 'v1.0' });
  async function loadResources() {
    resourcesLoading = true; resourcesError = '';
    try { const res = await apiJson<any>('/mcp/resources?pageSize=100'); resources = listOf<any>(res.data); }
    catch (e: any) { resourcesError = e?.message || '协议化资源加载失败'; }
    finally { resourcesLoading = false; }
  }
  $effect(() => { if (activeTab === 1) loadResources(); });
  function openRes() {
    if (!canMcp) return;
    resForm = { name: '', kind: 'tool', protocol: 'MCP', address: '', version: 'v1.0' }; resError = ''; resOpen = true;
  }
  async function submitResource() {
    if (!resForm.name.trim()) { resError = '请填写资源名称'; return; }
    if (!resForm.address.trim()) { resError = '请填写资源地址'; return; }
    resSaving = true; resError = '';
    try {
      await apiJson<any>('/mcp/resources', 'POST', {
        name: resForm.name.trim(), kind: resForm.kind, address: resForm.address.trim(),
        protocol: resForm.protocol, endpoint: resForm.address.trim(), auth: '演示注册信息', version: resForm.version,
      });
      toast('协议化资源已添加并纳入统一资源管理');
      resOpen = false;
      loadResources();
    } catch (e: any) { resError = errText(e); }
    finally { resSaving = false; }
  }

  // base resources
  let deployments = $state<any[]>([]);
  let scaleBusy = $state(false);
  let scaleResult = $state<any>(null);
  async function loadDeployments() {
    try { const res = await apiJson<any>('/mcp/deployments?pageSize=20'); deployments = listOf<any>(res.data); } catch { deployments = []; }
  }
  $effect(() => { if (activeTab === 2) loadDeployments(); });
  let serviceId = $derived(deployments[0]?.serviceId || 'svc-miaoqing');
  async function requestScale() {
    scaleBusy = true; scaleResult = null;
    try {
      const res = await apiJson<any>(`/mcp/services/${encodeURIComponent(serviceId)}/scale`, 'POST', { type: 'horizontal', instances: 60, autoScale: true });
      scaleResult = res.data;
      toast('弹性扩容申请已提交');
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { scaleBusy = false; }
  }
  const resTrend = [{ label: '08:00', value: 42 }, { label: '10:00', value: 58 }, { label: '12:00', value: 71 }, { label: '14:00', value: 68 }, { label: '16:00', value: 62 }, { label: '18:00', value: 55 }];

  // session logs derived from tools
  let sessionLogs = $derived(tools.map((t) => ({
    time: t.lastHandshakeAt ? fmtDate(t.lastHandshakeAt) : '-',
    tool: t.name, url: t.url, status: t.status, calls: t.calls ?? 0,
    error: t.lastError || '',
  })));
</script>

<div class="tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if activeTab === 0}
  <div class="card" data-testid="mcp-tools">
    <div class="card-head">
      <div><div class="card-title">MCP 工具接入管理</div><div class="card-sub">工具仅对创建者可见 · 协议握手与能力发现自动化 · 外部端点仅登记演示，不发起真实外网调用</div></div>
      {#if canMcp}
        <button class="btn primary" type="button" data-testid="mcp-add-tool" onclick={openAdd}>+ 新增 MCP 工具</button>
      {:else}
        <span class="tag">只读</span>
      {/if}
    </div>
    <div class="alert">遵循 MCP 规范：添加后平台自动发起协议握手与能力发现，以技能列表形式展示原子能力；失败时展示失败原因并支持刷新重试或下线再上线。演示端点不发起真实外网调用。</div>
    <div class="toolbar">
      <div class="filters">
        <input class="input sm wide" type="search" placeholder="搜索工具名称 / 地址 / 技能" aria-label="搜索 MCP 工具" bind:value={toolsQuery} />
        <div class="select-wrap"><select class="select sm" aria-label="工具状态筛选" bind:value={toolsStatus}><option value="">全部状态</option><option>可用</option><option>不可用</option><option>握手中</option></select></div>
        <button class="btn sm" type="button" onclick={loadTools} disabled={toolsLoading}>刷新</button>
      </div>
      <span class="small muted">共 {filteredTools.length} / {tools.length} 个工具</span>
    </div>
    {#if toolsLoading}
      <LoadingState text="正在加载 MCP 工具…" />
    {:else if toolsError}
      <ErrorState message={toolsError} requestId={toolsRequestId} onretry={loadTools} />
    {:else if !filteredTools.length}
      <EmptyState title={tools.length ? '没有匹配的工具' : '暂无 MCP 工具'} desc={tools.length ? '调整搜索或状态筛选。' : '添加 MCP 工具并发起握手与能力发现，或前往协议化资源接入登记模型/智能体/工具资源。'} actionLabel={canMcp ? '新增 MCP 工具' : '刷新'} onaction={() => { if (canMcp) openAdd(); else loadTools(); }} />
    {:else}
      <div class="table-wrap">
        <table class="data-table" style="min-width:960px">
          <thead><tr><th>工具名称</th><th>服务地址</th><th>认证方式</th><th>技能列表（能力发现结果）</th><th>状态</th><th>调用次数</th><th>最近握手</th><th>操作</th></tr></thead>
          <tbody>
            {#each filteredTools as t (t.id)}
              <tr>
                <td class="bold">{t.name}</td>
                <td class="mono" style="word-break:break-all">{t.url}</td>
                <td>{t.authType || '-'}</td>
                <td>{#if (t.skills || []).length}<div class="tag-row">{#each t.skills as s}<span class="tag cyan">{s}</span>{/each}</div>{:else}<span class="small muted">{t.lastError || '未发现技能'}</span>{/if}</td>
                <td><StatusTag status={t.status} /></td>
                <td class="cell-num">{t.calls ?? 0}</td>
                <td class="small">{t.lastHandshakeAt ? fmtDate(t.lastHandshakeAt) : '-'}</td>
                <td class="actions">
                  {#if canMcp}
                    <button class="link-btn" type="button" onclick={() => refreshTool(t)} disabled={busyId === t.id}>{busyId === t.id ? '处理中…' : '刷新状态'}</button>
                    <button class="link-btn" type="button" onclick={() => toggleTool(t)} disabled={busyId === t.id}>{t.status === '可用' ? '下线' : '上线'}</button>
                  {/if}
                  <button class="link-btn" type="button" onclick={() => viewSkills(t)}>技能详情</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if tools.some((t) => t.lastError)}<div class="alert warn" style="margin-top:10px">握手/调用异常：{tools.filter((t) => t.lastError).map((t) => `${t.name}：${t.lastError}`).join('；')}</div>{/if}
    {/if}
  </div>
{:else if activeTab === 1}
  <div class="card">
    <div class="alert">支持自定义添加模型、智能体、工具三类人工智能资源：模型遵循开放接口协议规范，智能体遵循 A2A / 部件规范协议，工具遵循 MCP 规范。添加后统一纳入人工智能资源管理，通过路由配置纳入统一调度；外部地址仅作演示注册信息。</div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">▣</span><h4>模型资源接入</h4><p>符合开放接口协议规范的模型接入，配置端点与调用参数。</p></div>
      <div class="feature-card"><span class="feature-icon">❖</span><h4>智能体资源接入</h4><p>符合 A2A 与部件规范协议的智能体接入，通过地址获取 AgentCard。</p></div>
      <div class="feature-card"><span class="feature-icon">✦</span><h4>工具资源接入</h4><p>符合 MCP 规范的工具接入，支持请求头认证与技能发现。</p></div>
    </div>
  </div>
  <div class="card">
    <div class="card-head">
      <div><div class="card-title">协议化资源清单</div><div class="card-sub">模型 / 智能体 / 工具统一资源台账 · 演示注册信息</div></div>
      {#if canMcp}<button class="btn primary" type="button" onclick={openRes}>+ 添加协议化资源</button>{:else}<span class="tag">只读</span>{/if}
    </div>
    {#if resourcesLoading}
      <LoadingState text="正在加载协议化资源…" />
    {:else if resourcesError}
      <ErrorState message={resourcesError} onretry={loadResources} />
    {:else if !resources.length}
      <EmptyState title="暂无协议化资源" desc="添加模型、智能体或工具资源，统一纳入资源管理与调度。" actionLabel={canMcp ? '添加协议化资源' : '刷新'} onaction={() => { if (canMcp) openRes(); else loadResources(); }} />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:760px">
        <thead><tr><th>资源名称</th><th>资源类型</th><th>协议</th><th>地址</th><th>版本</th><th>状态</th><th>创建时间</th></tr></thead>
        <tbody>{#each resources as r}<tr><td class="bold">{r.name}</td><td>{{ model: '模型', agent: '智能体', tool: '工具' }[r.kind] || r.kind}</td><td><span class="tag purple">{r.protocol || '-'}</span></td><td class="mono" style="word-break:break-all">{r.address || r.endpoint || '-'}</td><td>{r.version || '-'}</td><td><StatusTag status={r.status || '可用'} /></td><td class="small">{fmtDate(r.createdAt)}</td></tr>{/each}</tbody>
      </table></div>
    {/if}
  </div>
{:else if activeTab === 2}
  <div class="card">
    <div class="card-head"><div><div class="card-title">基础资源配置与管理</div><div class="card-sub">动态调配计算、存储、网络资源，为农业智能体提供底层支撑 · 指标为演示数据 · 2026-12</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
    <div class="grid g3 tight">
      <div class="stat"><div class="k">计算节点</div><div class="v">32<small>核 · 已分配 68%</small></div><div class="d">按需分配、自动扩缩容</div></div>
      <div class="stat"><div class="k">存储容量</div><div class="v">48<small>TB · 已用 61%</small></div><div class="d">冷热分级存储</div></div>
      <div class="stat"><div class="k">网络带宽</div><div class="v">10<small>Gbps · 峰值 43%</small></div><div class="d">偏远地块实时通信保障</div></div>
    </div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">▣</span><h4>计算资源管理</h4><p>按需分配计算节点，负载上升自动增加供给，负载回落释放闲置资源。</p></div>
      <div class="feature-card"><span class="feature-icon">▤</span><h4>存储资源管理</h4><p>灵活扩容存储容量，冷热数据分级存储管理。</p></div>
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>网络资源管理</h4><p>优化带宽分配，保障偏远地块智能体与云端决策系统实时通信。</p></div>
    </div>
    <div class="card">
      <div class="card-head"><div class="card-title" style="font-size:15px">资源水位趋势（计算 / 存储 / 网络）</div><span class="tag orange">演示数据</span></div>
      <LineChart data={resTrend} unit="%" />
    </div>
    <div class="alert warn">资源分配以智能体运行需求为依据，优先保障关键场景智能体；扩容须经资源池容量校验；资源不足时提示可用余量并引导扩容，调度冲突按优先级仲裁并记录。</div>
    {#if scaleResult}<div class="alert ok">扩容结果：{scaleResult.status || scaleResult.message || '已提交'} {#if scaleResult.instances}· 实例数 {scaleResult.instances}{/if}</div>{/if}
    <button class="btn primary" type="button" onclick={requestScale} disabled={scaleBusy || !isOps($role)} title={!isOps($role) ? '当前角色无基础资源扩容权限' : '提交扩容请求'}>
      {#if scaleBusy}<span class="spinner"></span>{/if}申请弹性扩容
    </button>
    {#if !isOps($role)}<div class="hint">当前角色仅可查看基础资源信息，扩容申请需运营人员或平台管理员权限。</div>{/if}
  </div>
{:else if activeTab === 3}
  <div class="card">
    <div class="steps">
      {#each [['协议握手', '建立连接'], ['能力发现', '获取工具清单'], ['会话保持', '上下文与超时管理'], ['参数校验', '安全边界控制'], ['调用执行', '单次请求响应'], ['日志记录', '审计与计量']] as [t, d], i}
        <div class="step-item {i < 4 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
      {/each}
    </div>
    <div class="grid g2">
      <div class="card" style="margin-top:0">
        <div class="card-title" style="font-size:15px">安全边界与异常处理</div>
        <div class="kv" style="margin-top:10px">
          <span class="k">协议角色</span><span class="v">智能体/应用为调用发起方，平台为协议宿主与客户端承载方，工具服务端为能力提供方</span>
          <span class="k">安全边界</span><span class="v">工具仅在声明能力范围内执行；输入参数校验防越权；凭据加密存储与加密通道传输；调用日志纳入统一审计</span>
          <span class="k">握手失败</span><span class="v">记录失败原因并提示检查服务地址与认证配置，支持刷新重试</span>
          <span class="k">能力发现异常</span><span class="v">标记工具为不可用并支持手动刷新</span>
          <span class="k">工具调用失败</span><span class="v">返回结构化错误信息（失败环节与原因），供智能体调整策略</span>
        </div>
      </div>
      <div class="card" style="margin-top:0">
        <div class="card-head"><div class="card-title" style="font-size:15px">协议会话与调用日志</div><button class="btn sm" type="button" onclick={loadTools} disabled={toolsLoading}>刷新</button></div>
        {#if toolsLoading}
          <LoadingState text="正在加载调用日志…" />
        {:else if toolsError}
          <ErrorState message={toolsError} requestId={toolsRequestId} onretry={loadTools} />
        {:else if !sessionLogs.length}
          <EmptyState title="暂无工具会话日志" desc="添加 MCP 工具并完成握手后，将在会话日志中展示最近握手与调用状态。" />
        {:else}
          <div class="table-wrap"><table class="data-table compact" style="min-width:560px">
            <thead><tr><th>最近握手时间</th><th>工具</th><th>状态</th><th>调用次数</th><th>异常原因</th></tr></thead>
            <tbody>{#each sessionLogs as l}<tr><td class="small">{l.time}</td><td>{l.tool}</td><td><StatusTag status={l.status} /></td><td class="cell-num">{l.calls}</td><td class="small">{l.error || '-'}</td></tr>{/each}</tbody>
          </table></div>
        {/if}
      </div>
    </div>
  </div>
{/if}

<Modal open={addOpen} title="新增 MCP 工具 · 协议握手与能力发现" onclose={() => { if (!addSaving) addOpen = false; }}>
  <div class="form-grid">
    <div class="field"><label>工具名称<span class="req">*</span></label><input class="input" data-testid="mcp-tool-name" aria-label="工具名称" placeholder="如：病虫害图像识别工具" bind:value={addForm.name} disabled={addSaving} /></div>
    <div class="field"><label>已部署服务地址<span class="req">*</span></label><input class="input" data-testid="mcp-tool-url" aria-label="服务地址" placeholder="mcp://agri.pest-vision/sse" bind:value={addForm.url} disabled={addSaving} /></div>
    <div class="field"><label>认证方式</label><div class="select-wrap"><select class="select" aria-label="认证方式" bind:value={addForm.authType} disabled={addSaving}><option>请求头 Token</option><option>无认证</option></select></div></div>
    <div class="field"><label>请求头认证信息（仅本次提交，不展示明文）</label><input class="input" type="password" aria-label="认证信息" placeholder="请求头 Token 值" bind:value={addForm.token} disabled={addSaving || addForm.authType === '无认证'} /></div>
    <div class="field"><label>归属</label><input class="input" aria-label="归属" bind:value={addForm.owner} disabled={addSaving || !isOps($role)} /></div>
  </div>
  <div class="alert">添加后平台自动发起协议握手与能力发现；外部端点仅作演示登记，不发起真实外网调用。握手失败会展示原因并支持刷新重试。</div>
  {#if addError}<div class="alert err">{addError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (addOpen = false)} disabled={addSaving}>取消</button>
    <button class="btn primary" type="button" data-testid="mcp-tool-submit" onclick={submitTool} disabled={addSaving}>{#if addSaving}<span class="spinner"></span>{/if}添加并发起能力发现</button>
  {/snippet}
</Modal>

<Modal open={!!skillsTool} title={skillsTool ? `技能列表 · ${skillsTool.name}` : '技能列表'} onclose={() => (skillsTool = null)}>
  {#if skillsTool}
    <div class="kv" style="margin-bottom:10px"><span class="k">工具 ID</span><span class="v mono">{skillsTool.id}</span><span class="k">服务地址</span><span class="v mono">{skillsTool.url}</span><span class="k">状态</span><span class="v"><StatusTag status={skillsTool.status} /></span><span class="k">最近错误</span><span class="v">{skillsTool.lastError || '无'}</span></div>
    <div class="card-title" style="font-size:14px;margin-bottom:6px">能力发现结果</div>
    {#if (skillsTool.skills || []).length}
      <div class="table-wrap"><table class="data-table compact"><thead><tr><th>技能</th><th>输入 Schema</th><th>输出 Schema</th></tr></thead><tbody>{#each skillsTool.skills as s}<tr><td class="bold">{s}</td><td class="mono">object</td><td class="mono">object</td></tr>{/each}</tbody></table></div>
    {:else}
      <EmptyState title="未发现技能" desc={skillsTool.lastError || '请刷新状态或检查服务地址与认证配置。'} />
    {/if}
  {/if}
  {#snippet footer()}<button class="btn primary" type="button" onclick={() => (skillsTool = null)}>关闭</button>{/snippet}
</Modal>

<Modal open={resOpen} title="添加协议化资源" onclose={() => { if (!resSaving) resOpen = false; }} size="sm">
  <div class="field"><label>资源名称<span class="req">*</span></label><input class="input" aria-label="资源名称" bind:value={resForm.name} disabled={resSaving} /></div>
  <div class="field"><label>资源类型</label><div class="select-wrap"><select class="select" aria-label="资源类型" bind:value={resForm.kind} disabled={resSaving}><option value="tool">工具（MCP）</option><option value="model">模型（开放接口协议）</option><option value="agent">智能体（A2A）</option></select></div></div>
  <div class="field"><label>协议</label><div class="select-wrap"><select class="select" aria-label="协议" bind:value={resForm.protocol} disabled={resSaving}><option>MCP</option><option>A2A</option><option>OpenAI 兼容</option></select></div></div>
  <div class="field"><label>资源地址<span class="req">*</span></label><input class="input" aria-label="资源地址" placeholder="mcp://agri.example/sse 或 https://..." bind:value={resForm.address} disabled={resSaving} /></div>
  <div class="field"><label>版本</label><input class="input" aria-label="版本" bind:value={resForm.version} disabled={resSaving} /></div>
  <div class="alert">地址仅作演示注册信息，不发起真实外网调用。</div>
  {#if resError}<div class="alert err">{resError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (resOpen = false)} disabled={resSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitResource} disabled={resSaving}>{#if resSaving}<span class="spinner"></span>{/if}添加资源</button>
  {/snippet}
</Modal>
