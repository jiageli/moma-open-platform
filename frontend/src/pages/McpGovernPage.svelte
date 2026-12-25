<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { canOperateMcp, isOps } from '../lib/permissions';
  import { errText, fmtDate } from '../lib/format';
  import Modal from '../components/Modal.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import LineChart from '../components/LineChart.svelte';
  import BarRows from '../components/BarRows.svelte';
  import CodeBlock from '../components/CodeBlock.svelte';
  import InputNumber from '../components/InputNumber.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['能力总览', '监控 · 日志 · 告警', '认证 · 授权 · 凭据', '路由 · 均衡 · 缓存', '转换规则与在线验证'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));
  let canMcp = $derived(canOperateMcp($role));
  let canManageRoute = $derived(isOps($role));

  // shared data
  let tools = $state<any[]>([]);
  let alerts = $state<any[]>([]);
  let credentials = $state<any[]>([]);
  let conversions = $state<any[]>([]);
  let overviewLoading = $state(true);
  let overviewError = $state('');

  async function loadOverviewData() {
    overviewLoading = true; overviewError = '';
    try {
      const [tRes, aRes, cRes] = await Promise.all([
        apiJson<any>('/mcp/tools?pageSize=100'), apiJson<any>('/mcp/alerts?pageSize=100'), apiJson<any>('/mcp/credentials?pageSize=100'),
      ]);
      tools = listOf<any>(tRes.data); alerts = listOf<any>(aRes.data); credentials = listOf<any>(cRes.data);
    } catch (e: any) { overviewError = e?.message || 'MCP 治理数据加载失败'; }
    finally { overviewLoading = false; }
  }
  $effect(() => { $role; loadOverviewData(); });

  // monitor
  let logQuery = $state('');
  let logLevel = $state('');
  let resolveModal = $state<{ open: boolean; alert: any; resolution: string; loading: boolean; error: string }>({ open: false, alert: null, resolution: '', loading: false, error: '' });
  let traceAlert = $state<any>(null);
  async function loadAlerts() {
    try { const res = await apiJson<any>('/mcp/alerts?pageSize=100'); alerts = listOf<any>(res.data); } catch (e: any) { toast(errText(e), 'error'); }
  }
  let logRows = $derived(alerts.map((a) => ({
    id: a.id, time: fmtDate(a.createdAt), level: a.level, type: a.type, target: a.target,
    content: `${a.threshold || ''} → ${a.actual || ''}`, status: a.status, resolution: a.resolution || '', handler: a.handler || '',
  })).filter((r) => {
    const q = logQuery.trim().toLowerCase();
    if (q && !`${r.target} ${r.type} ${r.content} ${r.status} ${r.resolution}`.toLowerCase().includes(q)) return false;
    if (logLevel && r.level !== logLevel) return false;
    return true;
  }));
  function openResolve(a: any) { resolveModal = { open: true, alert: a, resolution: '', loading: false, error: '' }; }
  async function submitResolve() {
    if (!resolveModal.alert) return;
    if (!resolveModal.resolution.trim()) { resolveModal = { ...resolveModal, error: '请填写处置结果' }; return; }
    resolveModal = { ...resolveModal, loading: true, error: '' };
    try {
      await apiJson<any>(`/mcp/alerts/${encodeURIComponent(resolveModal.alert.id)}/resolve`, 'POST', { resolution: resolveModal.resolution.trim() });
      toast('告警处置结果已回写');
      resolveModal = { open: false, alert: null, resolution: '', loading: false, error: '' };
      loadAlerts();
    } catch (e: any) { resolveModal = { ...resolveModal, loading: false, error: errText(e) }; }
  }
  const monTrend = [{ label: '10:00', value: 44 }, { label: '11:00', value: 52 }, { label: '12:00', value: 63 }, { label: '13:00', value: 81 }, { label: '14:00', value: 74 }, { label: '15:00', value: 58 }];

  // auth
  let issueOpen = $state(false);
  let issueSaving = $state(false);
  let issueError = $state('');
  let issueForm = $state({ agentName: '', readScope: '', executeScope: '' });
  let issued = $state<any>(null);
  let revokeConfirm = $state<{ open: boolean; cred: any; loading: boolean }>({ open: false, cred: null, loading: false });
  let busyCred = $state('');
  async function loadCredentials() {
    try { const res = await apiJson<any>('/mcp/credentials?pageSize=100'); credentials = listOf<any>(res.data); } catch (e: any) { toast(errText(e), 'error'); }
  }
  function openIssue() {
    if (!canMcp) return;
    issueForm = { agentName: '', readScope: '', executeScope: '' }; issueError = ''; issueOpen = true;
  }
  async function submitIssue() {
    if (!issueForm.agentName.trim()) { issueError = '请填写智能体名称'; return; }
    issueSaving = true; issueError = '';
    try {
      const res = await apiJson<any>('/mcp/credentials', 'POST', {
        agentName: issueForm.agentName.trim(),
        readScope: String(issueForm.readScope || '').split(/[,，]/).map((s) => s.trim()).filter(Boolean),
        executeScope: String(issueForm.executeScope || '').split(/[,，]/).map((s) => s.trim()).filter(Boolean),
      });
      issued = res.data;
      toast('凭据已颁发，请立即保存（仅完整展示一次）');
      issueOpen = false;
      loadCredentials();
    } catch (e: any) { issueError = errText(e); }
    finally { issueSaving = false; }
  }
  async function rotateCred(c: any) {
    busyCred = c.id;
    try {
      const res = await apiJson<any>(`/mcp/credentials/${encodeURIComponent(c.id)}/rotate`, 'POST', {});
      issued = res.data;
      toast('凭据已轮换，旧凭据立即失效');
      loadCredentials();
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { busyCred = ''; }
  }
  async function doRevoke() {
    if (!revokeConfirm.cred) return;
    revokeConfirm = { ...revokeConfirm, loading: true };
    try {
      await apiJson<any>(`/mcp/credentials/${encodeURIComponent(revokeConfirm.cred.id)}/revoke`, 'POST', {});
      toast('凭据已吊销，接入请求将被拒绝');
      revokeConfirm = { open: false, cred: null, loading: false };
      loadCredentials();
    } catch (e: any) { toast(errText(e), 'error'); revokeConfirm = { ...revokeConfirm, loading: false }; }
  }

  // lb
  let lb = $state<any>({ strategy: 'weighted', cacheEnabled: true, cacheTtlSec: 300, nodes: [] });
  let lbLoading = $state(true);
  let lbError = $state('');
  let lbSaving = $state(false);
  let lbSaveError = $state('');
  let lbSaved = $state(false);
  async function loadLb() {
    lbLoading = true; lbError = ''; lbSaveError = ''; lbSaved = false;
    try {
      const res = await apiJson<any>('/mcp/route-policy');
      const d = res.data || {};
      lb = { strategy: d.strategy || 'weighted', cacheEnabled: d.cacheEnabled !== false, cacheTtlSec: Number(d.cacheTtlSec || 300), nodes: Array.isArray(d.nodes) ? d.nodes.map((n: any) => ({ ...n, load: Number(n.load || 0), weight: Number(n.weight || 0) })) : [] };
    } catch (e: any) { lbError = e?.message || '路由策略加载失败'; }
    finally { lbLoading = false; }
  }
  $effect(() => { if (activeTab === 3) loadLb(); });
  async function saveLb() {
    lbSaveError = ''; lbSaved = false;
    if (lb.cacheEnabled && !(Number(lb.cacheTtlSec) > 0)) { lbSaveError = '启用请求缓存时必须设定大于 0 的失效周期（秒）'; return; }
    lbSaving = true;
    try {
      const res = await apiJson<any>('/mcp/route-policy', 'PUT', lb);
      if (res.data) lb = { ...lb, ...res.data };
      lbSaved = true;
      toast('MCP 路由/均衡/缓存策略已保存');
    } catch (e: any) { lbSaveError = errText(e); }
    finally { lbSaving = false; }
  }

  // conversions
  let convLoading = $state(true);
  let convError = $state('');
  let convModal = $state(false);
  let convSaving = $state(false);
  let convFormError = $state('');
  let convForm = $state({ name: '', sourceFormat: 'XML', targetFormat: 'CSV', scenario: '', mode: '同步', config: '{}' });
  let testForm = $state({ ruleId: '', sourceFormat: 'XML', targetFormat: 'CSV', sample: '<features><plot>A-12</plot><pest>aphid</pest><density>18</density></features>' });
  let testResult = $state<any>(null);
  let testError = $state('');
  let testLoading = $state(false);
  async function loadConversions() {
    convLoading = true; convError = '';
    try { const res = await apiJson<any>('/mcp/conversions?pageSize=100'); conversions = listOf<any>(res.data); }
    catch (e: any) { convError = e?.message || '转换规则加载失败'; }
    finally { convLoading = false; }
  }
  $effect(() => { if (activeTab === 4) loadConversions(); });
  function openConv() {
    if (!canMcp) return;
    convForm = { name: '', sourceFormat: 'XML', targetFormat: 'CSV', scenario: '', mode: '同步', config: '{}' }; convFormError = ''; convModal = true;
  }
  async function submitConv() {
    if (!convForm.name.trim()) { convFormError = '请填写规则名称'; return; }
    let config: any = {};
    try { config = convForm.config.trim() ? JSON.parse(convForm.config) : {}; } catch { convFormError = '扩展配置需为合法 JSON'; return; }
    convSaving = true; convFormError = '';
    try {
      await apiJson<any>('/mcp/conversions', 'POST', {
        name: convForm.name.trim(), sourceFormat: convForm.sourceFormat, targetFormat: convForm.targetFormat,
        scenario: convForm.scenario.trim(), mode: convForm.mode, config,
      });
      toast('转换规则已新建并校验生效');
      convModal = false;
      loadConversions();
    } catch (e: any) { convFormError = errText(e); }
    finally { convSaving = false; }
  }
  async function testConversion() {
    if (!testForm.sample.trim()) { testError = '请填写源数据样例'; return; }
    testLoading = true; testError = ''; testResult = null;
    try {
      const body: any = { sourceFormat: testForm.sourceFormat, targetFormat: testForm.targetFormat, sample: testForm.sample };
      if (testForm.ruleId) body.ruleId = testForm.ruleId;
      const res = await apiJson<any>('/mcp/conversions/test', 'POST', body);
      testResult = res.data;
    } catch (e: any) { testError = errText(e); }
    finally { testLoading = false; }
  }
  const FORMATS = ['XML', 'Binary', 'JSON', 'CSV', '专有格式', 'MQTT Payload'];
</script>

<div class="tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if activeTab === 0}
  <div class="card">
    <div class="card-head"><div><div class="card-title">MCP 运行治理能力总览</div><div class="card-sub">安全认证、高效调度、数据适配，保障多智能体在可信环境中高效交互</div></div><span class="tag blue">演示数据 · 2026-12</span></div>
    {#if overviewLoading}
      <LoadingState text="正在加载治理总览…" />
    {:else if overviewError}
      <ErrorState message={overviewError} onretry={loadOverviewData} />
    {:else}
      <div class="grid g4">
        <div class="stat"><div class="k">MCP 工具</div><div class="v">{tools.length}<small>个</small></div><div class="d">可用 {tools.filter((t) => t.status === '可用').length} 个</div></div>
        <div class="stat"><div class="k">运行告警</div><div class="v">{alerts.length}<small>条</small></div><div class="d">待处理 {alerts.filter((a) => a.status === '待处理').length} 条</div></div>
        <div class="stat"><div class="k">智能体凭据</div><div class="v">{credentials.length}<small>个</small></div><div class="d">有效 {credentials.filter((c) => c.status === '有效').length} 个</div></div>
        <div class="stat"><div class="k">统一通信底座</div><div class="v" style="font-size:18px">HTTP / JSON-RPC</div><div class="d">SSE · 统一封装与计量</div></div>
      </div>
      <div class="grid g3 tight">
        <button class="feature-card" type="button" onclick={() => (activeTab = 2)}><span class="feature-icon">⛨</span><h4>安全认证</h4><p>基于 MoMA API 密钥与供应商黑白名单机制，为智能体协同交互构建安全屏障。</p></button>
        <button class="feature-card" type="button" onclick={() => (activeTab = 3)}><span class="feature-icon">⇄</span><h4>高效调度</h4><p>基于智能路由与多级路由机制，将智能体请求精准分发至对应能力节点，避免系统过载。</p></button>
        <button class="feature-card" type="button" onclick={() => (activeTab = 4)}><span class="feature-icon">◈</span><h4>数据适配</h4><p>多源异构数据格式转换与协议适配，支撑土壤监测、灌溉控制等智能体形成协同决策闭环。</p></button>
      </div>
      <div class="alert" style="margin-bottom:0">外部 MCP/A2A 端点仅作演示注册，不发起真实外网调用；真实模型推理仅通过平台内模型在线试用、意图路由与模型探测触发。</div>
    {/if}
  </div>
{:else if activeTab === 1}
  <div class="card">
    <div class="card-head"><div><div class="card-title">监控 · 日志 · 告警</div><div class="card-sub">实时性能监控、日志检索与分级告警处置闭环 · 指标为演示数据 · 2026-12</div></div><div class="row"><button class="btn sm" type="button" onclick={loadAlerts}>刷新</button></div></div>
    <div class="grid g4">
      <div class="stat"><div class="k">智能体实例</div><div class="v">50</div><div class="d">演示数据</div></div>
      <div class="stat"><div class="k">平均响应时延</div><div class="v">142<small>ms</small></div><div class="d">演示数据</div></div>
      <div class="stat"><div class="k">今日告警</div><div class="v">{alerts.length}</div><div class="d">来自告警接口实时数据</div></div>
      <div class="stat"><div class="k">日志采集成功率</div><div class="v">99.99<small>%</small></div><div class="d">演示数据</div></div>
    </div>
    <div class="card" style="margin-top:0"><div class="card-head"><div class="card-title" style="font-size:15px">资源占用率与响应时延</div><span class="tag orange">演示数据</span></div><LineChart data={monTrend} unit="%" /></div>
  </div>
  <div class="card">
    <div class="card-head">
      <div><div class="card-title">运行日志 / 调用日志 / 异常日志检索</div><div class="card-sub">按级别与关键词检索告警与异常日志，支持链路追溯与处置回写</div></div>
      <div class="filters">
        <input class="input sm wide" type="search" placeholder="搜索目标/类型/内容/状态" aria-label="搜索日志" bind:value={logQuery} />
        <div class="select-wrap"><select class="select sm" aria-label="日志级别筛选" bind:value={logLevel}><option value="">全部级别</option><option>一级</option><option>二级</option></select></div>
      </div>
    </div>
    {#if overviewLoading}
      <LoadingState text="正在加载告警日志…" />
    {:else if overviewError}
      <ErrorState message={overviewError} onretry={loadOverviewData} />
    {:else if !logRows.length}
      <EmptyState title={alerts.length ? '没有匹配的日志' : '暂无告警日志'} desc={alerts.length ? '调整搜索关键词或级别筛选。' : '当性能、资源或日志异常触发告警时，将在此展示并支持处置回写。'} actionLabel="刷新" onaction={loadAlerts} />
    {:else}
      <div class="table-wrap" data-testid="mcp-monitor-log">
        <table class="data-table" style="min-width:900px">
          <thead><tr><th>时间</th><th>级别</th><th>类型</th><th>目标</th><th>日志内容</th><th>状态</th><th>处置结果</th><th>操作</th></tr></thead>
          <tbody>
            {#each logRows as r}
              <tr>
                <td class="small">{r.time}</td>
                <td><span class="tag {r.level === '一级' ? 'red' : 'orange'}">{r.level}</span></td>
                <td>{r.type}</td>
                <td class="bold">{r.target}</td>
                <td>{r.content}</td>
                <td><StatusTag status={r.status} /></td>
                <td class="small">{r.resolution || '-'}</td>
                <td class="actions">
                  <button class="link-btn" type="button" onclick={() => (traceAlert = alerts.find((a) => a.id === r.id))}>追溯链路</button>
                  {#if canMcp && r.status !== '已处置'}<button class="link-btn" type="button" onclick={() => openResolve(alerts.find((a) => a.id === r.id))}>处置</button>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    <div class="divider"></div>
    <div class="card-title" style="font-size:15px;margin-bottom:8px">监控告警设置（分级管理与通知闭环）</div>
    <div class="switch-row"><div><div class="st">性能告警 · 响应时延 &gt; 1000ms</div><div class="sd">二级告警 · 站内消息 + 短信通知技术员（演示数据只读）</div></div><button class="switch on" type="button" role="switch" aria-checked="true" aria-label="性能告警" disabled></button></div>
    <div class="switch-row"><div><div class="st">资源告警 · CPU 占用 &gt; 85% 持续 3 分钟</div><div class="sd">一级告警 · 电话 + 短信通知运维（演示数据只读）</div></div><button class="switch on" type="button" role="switch" aria-checked="true" aria-label="资源告警" disabled></button></div>
    <div class="switch-row"><div><div class="st">日志异常告警 · ERROR 连续出现</div><div class="sd">二级告警 · 推送至运维群（演示数据只读）</div></div><button class="switch on" type="button" role="switch" aria-checked="true" aria-label="日志异常告警" disabled></button></div>
    <div class="switch-row"><div><div class="st">告警处置结果回写</div><div class="sd">处置结果通过 API 实时落库形成可追溯链路（上方「处置」操作可回写）</div></div><span class="tag green">已启用</span></div>
    <div class="hint">告警分级通知策略由平台统一配置，演示环境只读展示；处置结果回写为真实 API 操作。</div>
  </div>
{:else if activeTab === 2}
  <div class="card">
    <div class="steps">
      {#each [['身份声明', '请求头加密凭据'], ['身份验证', '校验合法性'], ['最小授权', '按智能体/能力/数据范围'], ['操作追踪', 'API 密钥留痕'], ['凭据轮换', '创建/更新/吊销']] as [t, d], i}
        <div class="step-item {i < 4 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
      {/each}
    </div>
    <div class="card-head">
      <div><div class="card-title">智能体身份与授权矩阵</div><div class="card-sub">凭据颁发/轮换后仅完整展示一次；吊销需二次确认；未认证与越权访问将被拦截并记录</div></div>
      {#if canMcp}<button class="btn primary" type="button" onclick={openIssue}>+ 颁发智能体凭据</button>{:else}<span class="tag">只读</span>{/if}
    </div>
    {#if overviewLoading}
      <LoadingState text="正在加载凭据矩阵…" />
    {:else if overviewError}
      <ErrorState message={overviewError} onretry={loadOverviewData} />
    {:else if !credentials.length}
      <EmptyState title="暂无智能体凭据" desc="为智能体颁发最小权限凭据，限定数据读取与执行指令范围。" actionLabel={canMcp ? '颁发智能体凭据' : '刷新'} onaction={() => { if (canMcp) openIssue(); else loadOverviewData(); }} />
    {:else}
      <div class="table-wrap" data-testid="mcp-auth-table">
        <table class="data-table" style="min-width:860px">
          <thead><tr><th>智能体</th><th>凭据 ID</th><th>数据读取权限</th><th>执行指令权限</th><th>状态</th><th>最近轮换</th><th>操作</th></tr></thead>
          <tbody>
            {#each credentials as c (c.id)}
              <tr>
                <td class="bold">{c.agentName}</td>
                <td class="mono">{c.credPrefix || c.id}</td>
                <td>{(c.readScope || []).join('、') || '无'}</td>
                <td>{(c.executeScope || []).join('、') || '无'}</td>
                <td><StatusTag status={c.status} /></td>
                <td class="small">{fmtDate(c.rotatedAt)}</td>
                <td class="actions">
                  {#if canMcp && c.status === '有效'}
                    <button class="link-btn" type="button" onclick={() => rotateCred(c)} disabled={busyCred === c.id}>{busyCred === c.id ? '轮换中…' : '轮换'}</button>
                    <button class="link-btn danger" type="button" onclick={() => (revokeConfirm = { open: true, cred: c, loading: false })}>吊销</button>
                  {:else}
                    <span class="small muted">{c.status === '已吊销' ? '已吊销' : '只读'}</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    <div class="alert err" style="margin-top:12px">未通过身份验证的智能体不允许接入；越权访问实时拦截并触发告警；凭据泄露时快速吊销涉事凭据并通知相关方，认证与操作审计记录完整留存。</div>
  </div>
{:else if activeTab === 3}
  <div class="card">
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>解析路由</h4><p>基于请求类型、目标能力与优先级精准分发至对应决策节点，关键决策请求优先。</p></div>
      <div class="feature-card"><span class="feature-icon">⚖</span><h4>负载均衡</h4><p>支持轮询、最小连接数、加权分配策略动态切换，分散高并发墒情查询请求。</p></div>
      <div class="feature-card"><span class="feature-icon">▣</span><h4>请求缓存</h4><p>常用数据缓存存储，支持预热、失效与刷新及一致性校验；缓存数据须设定失效周期。</p></div>
    </div>
    <div class="card" data-testid="mcp-lb-config">
      <div class="card-head"><div><div class="card-title" style="font-size:15px">负载策略配置</div><div class="card-sub">策略切换与缓存 TTL 实时保存至后端</div></div><button class="btn sm" type="button" onclick={loadLb} disabled={lbLoading}>刷新</button></div>
      {#if lbLoading}
        <LoadingState text="正在加载路由策略…" />
      {:else if lbError}
        <ErrorState message={lbError} onretry={loadLb} />
      {:else}
        <div class="grid g2">
          <div>
            <div class="field"><label>负载均衡策略</label><div class="select-wrap"><select class="select" aria-label="负载均衡策略" bind:value={lb.strategy} disabled={!canManageRoute}>
              <option value="weighted">加权分配（推荐：按节点算力与实时负载）</option>
              <option value="round_robin">轮询</option>
              <option value="least_conn">最小连接数</option>
            </select></div></div>
            <div class="field"><label>缓存失效周期（秒）</label><InputNumber bind:value={lb.cacheTtlSec} min={1} max={86400} step={30} unit="秒" label="缓存失效周期" disabled={!canManageRoute || !lb.cacheEnabled} /></div>
            <div class="switch-row"><div><div class="st">启用请求缓存</div><div class="sd">缓存数据须设定失效周期，过期数据不得用于决策</div></div><button class="switch {lb.cacheEnabled ? 'on' : ''}" type="button" role="switch" aria-checked={lb.cacheEnabled} aria-label="启用请求缓存" disabled={!canManageRoute} onclick={() => { lb.cacheEnabled = !lb.cacheEnabled; lbSaved = false; }}></button></div>
            {#if lbSaveError}<div class="alert err" style="margin-top:10px">{lbSaveError}</div>{/if}
            {#if lbSaved}<div class="alert ok" style="margin-top:10px">路由/均衡/缓存策略已保存。</div>{/if}
            {#if canManageRoute}<button class="btn primary" type="button" onclick={saveLb} disabled={lbSaving}>{#if lbSaving}<span class="spinner"></span>{/if}保存策略</button>{:else}<span class="readonly-note">当前角色无策略保存权限</span>{/if}
          </div>
          <div>
            <div class="small bold" style="margin-bottom:6px">各处理单元负载分布（演示数据）</div>
            <BarRows data={(lb.nodes || []).map((n: any) => ({ label: n.id, value: Number(n.load || 0) }))} unit="%" />
            <div class="small bold" style="margin:12px 0 6px">节点权重配置</div>
            {#if (lb.nodes || []).length}
              <div class="table-wrap"><table class="data-table compact" style="min-width:320px">
                <thead><tr><th>节点</th><th>负载 %</th><th>权重</th></tr></thead>
                <tbody>{#each lb.nodes as n, i}<tr><td class="mono">{n.id}</td><td class="cell-num">{n.load}</td><td class="cell-num">{n.weight}</td></tr>{/each}</tbody>
              </table></div>
            {:else}<div class="small muted">暂无节点负载数据</div>{/if}
            <div class="hint">节点加载与权重由后端路由策略下发；当前页面展示后端返回值且支持保存策略。</div>
          </div>
        </div>
      {/if}
    </div>
    <div class="alert warn">异常处理：路由失败自动重试并切换备用路由；节点过载自动触发流量转移与节点扩容；缓存击穿启用限流与降级机制。</div>
  </div>
{:else if activeTab === 4}
  <div class="card">
    <div class="card-head"><div><div class="card-title">数据格式转换规则</div><div class="card-sub">内置 + 自定义扩展，版本化管理；规则须经校验后生效</div></div>{#if canMcp}<button class="btn primary" type="button" onclick={openConv}>+ 新建转换规则</button>{:else}<span class="tag">只读</span>{/if}</div>
    {#if convLoading}
      <LoadingState text="正在加载转换规则…" />
    {:else if convError}
      <ErrorState message={convError} onretry={loadConversions} />
    {:else if !conversions.length}
      <EmptyState title="暂无转换规则" desc="新建数据格式转换规则后，可在下方进行在线转换验证。" actionLabel={canMcp ? '新建转换规则' : '刷新'} onaction={() => { if (canMcp) openConv(); else loadConversions(); }} />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:820px">
        <thead><tr><th>规则名称</th><th>源格式</th><th>目标格式</th><th>应用场景</th><th>执行方式</th><th>状态</th><th>版本</th></tr></thead>
        <tbody>{#each conversions as c}<tr><td class="bold">{c.name}</td><td>{c.sourceFormat}</td><td>{c.targetFormat}</td><td>{c.scenario || '-'}</td><td>{c.mode || '-'}</td><td><StatusTag status={c.status} /></td><td>{c.version || '-'}</td></tr>{/each}</tbody>
      </table></div>
    {/if}
  </div>
  <div class="card" data-testid="mcp-adapt-test">
    <div class="card-head"><div><div class="card-title">在线转换验证</div><div class="card-sub">支持二进制传感器数据→JSON、XML 图像特征→CSV、专有气象格式→标准 JSON；丢失字段显式标记</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
    <div class="grid g2">
      <div>
        <div class="field"><label>转换规则（可选）</label><div class="select-wrap"><select class="select" aria-label="转换规则" bind:value={testForm.ruleId}>
          <option value="">按源/目标格式自动匹配</option>
          {#each conversions as c}<option value={c.id}>{c.name}（{c.sourceFormat} → {c.targetFormat}）</option>{/each}
        </select></div></div>
        <div class="field"><label>源格式</label><div class="select-wrap"><select class="select" aria-label="源格式" bind:value={testForm.sourceFormat}>{#each FORMATS as f}<option>{f}</option>{/each}</select></div></div>
        <div class="field"><label>源数据样例</label><textarea class="textarea mono" rows="6" aria-label="源数据样例" bind:value={testForm.sample}></textarea></div>
      </div>
      <div>
        <div class="field"><label>目标格式</label><div class="select-wrap"><select class="select" aria-label="目标格式" bind:value={testForm.targetFormat}>{#each FORMATS as f}<option>{f}</option>{/each}</select></div></div>
        <div class="field"><label>转换结果（字段完整性已校验）</label>
          {#if testLoading}<LoadingState text="正在执行转换验证…" />
          {:else if testError}<ErrorState message={testError} onretry={testConversion} />
          {:else if testResult}
            <CodeBlock code={testResult.converted || ''} title="转换结果" />
            <div class="row small" style="margin-top:8px;gap:6px 12px">
              <span>完整性：{#if testResult.fieldIntegrity}<span class="tag green">完整</span>{:else}<span class="tag red">存在丢失字段</span>{/if}</span>
              <span>耗时：{testResult.latencyMs ?? '-'} ms</span>
              <span>版本：{testResult.ruleVersion || '-'}</span>
            </div>
            {#if (testResult.missingFields || []).length}
              <div class="alert warn" style="margin-top:8px">丢失字段（显式提示）：{#each testResult.missingFields as f}<span class="tag orange" style="margin-right:4px">{f}</span>{/each}</div>
            {/if}
          {:else}
            <div class="empty-state" style="padding:28px 12px"><div class="empty-title">尚未执行转换</div><div class="empty-desc">点击「执行转换」验证字段完整性与结果。</div></div>
          {/if}
        </div>
      </div>
    </div>
    <button class="btn primary" type="button" onclick={testConversion} disabled={testLoading || !testForm.sample.trim()}>{#if testLoading}<span class="spinner"></span>{/if}执行转换</button>
    <div class="alert err" style="margin-top:12px">转换须保持数据完整性与一致性，丢失字段显式标记；规则须经校验后生效；支持同步/异步调度与结果缓存复用；涉及敏感数据遵循数据安全与隐私保护要求。</div>
  </div>
{/if}

<Modal open={resolveModal.open} title="告警处置回写" onclose={() => { if (!resolveModal.loading) resolveModal = { ...resolveModal, open: false }; }} size="sm">
  {#if resolveModal.alert}
    <div class="kv" style="margin-bottom:10px"><span class="k">告警目标</span><span class="v bold">{resolveModal.alert.target}</span><span class="k">级别 / 类型</span><span class="v">{resolveModal.alert.level} · {resolveModal.alert.type}</span><span class="k">阈值 / 实际</span><span class="v">{resolveModal.alert.threshold} → {resolveModal.alert.actual}</span></div>
  {/if}
  <div class="field"><label>处置结果<span class="req">*</span></label><textarea class="textarea" rows="3" aria-label="处置结果" placeholder="填写处置措施与结果" bind:value={resolveModal.resolution}></textarea></div>
  {#if resolveModal.error}<div class="alert err">{resolveModal.error}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (resolveModal = { ...resolveModal, open: false })} disabled={resolveModal.loading}>取消</button>
    <button class="btn primary" type="button" onclick={submitResolve} disabled={resolveModal.loading}>{#if resolveModal.loading}<span class="spinner"></span>{/if}提交处置结果</button>
  {/snippet}
</Modal>

<Modal open={!!traceAlert} title={traceAlert ? `链路追踪 · ${traceAlert.target}` : '链路追踪'} onclose={() => (traceAlert = null)}>
  {#if traceAlert}
    <div class="kv" style="margin-bottom:10px">
      <span class="k">告警 ID</span><span class="v mono">{traceAlert.id}</span>
      <span class="k">级别 / 类型</span><span class="v">{traceAlert.level} · {traceAlert.type}</span>
      <span class="k">阈值</span><span class="v">{traceAlert.threshold || '-'}</span>
      <span class="k">实际值</span><span class="v">{traceAlert.actual || '-'}</span>
      <span class="k">通知渠道</span><span class="v">{(traceAlert.notifyChannels || []).join('、') || '-'}</span>
      <span class="k">处理人</span><span class="v">{traceAlert.handler || '-'}</span>
      <span class="k">处置结果</span><span class="v">{traceAlert.resolution || '待处置'}</span>
    </div>
    <div class="alert">链路环节：接入网关鉴权 → 路由调度 → 工具/智能体执行 → 响应返回 → 度量上报。当前告警来自后端告警接口，未伪造外部调用。</div>
  {/if}
  {#snippet footer()}<button class="btn primary" type="button" onclick={() => (traceAlert = null)}>关闭</button>{/snippet}
</Modal>

<Modal open={issueOpen} title="颁发智能体凭据" onclose={() => { if (!issueSaving) issueOpen = false; }} size="sm">
  <div class="field"><label>智能体名称<span class="req">*</span></label><input class="input" aria-label="智能体名称" placeholder="如：虫情识别智能体" bind:value={issueForm.agentName} disabled={issueSaving} /></div>
  <div class="field"><label>数据读取权限（逗号分隔）</label><input class="input" aria-label="数据读取权限" placeholder="如：气象数据, 土壤墒情数据" bind:value={issueForm.readScope} disabled={issueSaving} /></div>
  <div class="field"><label>执行指令权限（逗号分隔）</label><input class="input" aria-label="执行指令权限" placeholder="如：预警下发, 阀门执行指令" bind:value={issueForm.executeScope} disabled={issueSaving} /></div>
  <div class="alert">凭据仅在颁发/轮换后完整展示一次，请妥善保存；最小授权原则。</div>
  {#if issueError}<div class="alert err">{issueError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (issueOpen = false)} disabled={issueSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitIssue} disabled={issueSaving}>{#if issueSaving}<span class="spinner"></span>{/if}颁发凭据</button>
  {/snippet}
</Modal>

<Modal open={!!issued} title="智能体凭据 · 仅完整展示一次" onclose={() => (issued = null)} testid="mcp-credential-once">
  {#if issued}
    <div class="alert warn">该凭据仅本次完整展示，关闭后无法再次查看完整内容；旧凭据在轮换后立即失效。</div>
    <div class="field"><label>智能体</label><div class="code-block">{issued.agentName || '-'}</div></div>
    <div class="field"><label>凭据 ID</label><div class="code-block">{issued.id || '-'}</div></div>
    <div class="field"><label>凭据值</label><div class="code-block" style="word-break:break-all;white-space:pre-wrap">{issued.credential || '-'}</div></div>
    {#if issued.warning}<div class="alert warn">{issued.warning}</div>{/if}
  {/if}
  {#snippet footer()}<button class="btn primary" type="button" onclick={() => (issued = null)}>我已保存，关闭</button>{/snippet}
</Modal>

<ConfirmDialog open={revokeConfirm.open} title="吊销智能体凭据" danger confirmText={revokeConfirm.loading ? '吊销中…' : '确认吊销'} loading={revokeConfirm.loading}
  message={`确认吊销「${revokeConfirm.cred?.agentName || ''}」的凭据？吊销后该智能体的接入请求将被拒绝，是否继续？`}
  onconfirm={doRevoke} oncancel={() => { if (!revokeConfirm.loading) revokeConfirm = { open: false, cred: null, loading: false }; }} />

<Modal open={convModal} title="新建转换规则" onclose={() => { if (!convSaving) convModal = false; }}>
  <div class="form-grid">
    <div class="field"><label>规则名称<span class="req">*</span></label><input class="input" aria-label="规则名称" bind:value={convForm.name} disabled={convSaving} /></div>
    <div class="field"><label>应用场景</label><input class="input" aria-label="应用场景" placeholder="如：土壤数据 → 作物生长模型" bind:value={convForm.scenario} disabled={convSaving} /></div>
    <div class="field"><label>源格式</label><div class="select-wrap"><select class="select" aria-label="源格式" bind:value={convForm.sourceFormat}>{#each FORMATS as f}<option>{f}</option>{/each}</select></div></div>
    <div class="field"><label>目标格式</label><div class="select-wrap"><select class="select" aria-label="目标格式" bind:value={convForm.targetFormat}>{#each FORMATS as f}<option>{f}</option>{/each}</select></div></div>
    <div class="field"><label>执行方式</label><div class="select-wrap"><select class="select" aria-label="执行方式" bind:value={convForm.mode}><option>同步</option><option>异步</option><option>同步 / 异步</option></select></div></div>
    <div class="field"><label>扩展配置（JSON，可选）</label><input class="input mono" aria-label="扩展配置" bind:value={convForm.config} disabled={convSaving} /></div>
  </div>
  {#if convFormError}<div class="alert err">{convFormError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (convModal = false)} disabled={convSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitConv} disabled={convSaving}>{#if convSaving}<span class="spinner"></span>{/if}保存规则</button>
  {/snippet}
</Modal>
